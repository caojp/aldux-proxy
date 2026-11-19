package tunnel

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// writeTimeout 是单次 WebSocket 写入的截止时间。
//
// 弱网/移动网络下，TCP 发送缓冲区可能几十秒没有进展。没有写截止时间时，
// WriteMessage 会一直阻塞并持有写锁，连 pong 都会被卡住，
// 对端只能把整条 mux 会话判死（节点日志里的 "i/o timeout" + "broken pipe"）。
// 单帧 60s 写不出去说明链路已经不可用，让它失败并由上层重连更干净。
const writeTimeout = 60 * time.Second

type TunnelConfig struct {
	ListenAddr     string
	CertFile       string
	KeyFile        string
	Path           string
	TLSConfig      *tls.Config
	AllowedOrigins []string
}

type Tunnel struct {
	config    *TunnelConfig
	handler   func(*WebSocketConn)
	server    *http.Server
	tlsConfig *tls.Config
	listener  net.Listener
	stopChan  chan struct{}
	stopOnce  sync.Once
	wg        sync.WaitGroup

	// 统计计数用原子操作维护：这几个方法在每条连接、每次读写上都会被调用，
	// 用互斥锁保护单个整数的加减是不必要的开销。
	connectionCount atomic.Int32
	totalBytesRead  atomic.Int64
	totalBytesWrite atomic.Int64

	upgrader websocket.Upgrader
}

func NewTunnel(config *TunnelConfig) *Tunnel {
	t := &Tunnel{
		config:   config,
		stopChan: make(chan struct{}),
	}

	// 初始化WebSocket upgrader
	t.upgrader = websocket.Upgrader{
		ReadBufferSize:  4096,
		WriteBufferSize: 4096,
		CheckOrigin:     t.checkOrigin,
	}

	return t
}

// checkOrigin 检查Origin头
func (t *Tunnel) checkOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")

	// 如果没有配置允许的Origin列表，允许所有Origin
	if len(t.config.AllowedOrigins) == 0 {
		return true
	}

	// 如果没有Origin头，可能是直接访问，允许
	if origin == "" {
		return true
	}

	// 检查Origin是否在白名单中
	for _, allowed := range t.config.AllowedOrigins {
		if strings.EqualFold(allowed, "*") {
			return true
		}
		if strings.EqualFold(allowed, origin) {
			return true
		}
	}

	return false
}

func (t *Tunnel) SetHandler(handler func(*WebSocketConn)) {
	t.handler = handler
}

func (t *Tunnel) Start() error {
	if t.handler == nil {
		return fmt.Errorf("handler not set")
	}

	mux := http.NewServeMux()
	mux.HandleFunc(t.config.Path, t.handleWebSocket)
	mux.HandleFunc("/health", t.handleHealth)
	mux.HandleFunc("/stats", t.handleStats)

	addr := t.config.ListenAddr
	if strings.HasPrefix(addr, ":") {
		addr = "0.0.0.0" + addr
	}

	var err error
	if t.tlsConfig == nil {
		t.tlsConfig, err = CreateTLSConfig(t.config.CertFile, t.config.KeyFile)
		if err != nil {
			return fmt.Errorf("failed to create TLS config: %w", err)
		}
	}

	ln, err := tls.Listen("tcp", addr, t.tlsConfig)
	if err != nil {
		return fmt.Errorf("failed to listen: %w", err)
	}
	t.listener = ln

	t.server = &http.Server{
		Handler: mux,
	}

	t.wg.Add(1)
	go func() {
		defer t.wg.Done()
		t.server.Serve(ln)
	}()

	return nil
}

func (t *Tunnel) Stop() {
	t.stopOnce.Do(func() {
		close(t.stopChan)
	})

	if t.server != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		t.server.Shutdown(ctx)
	}

	if t.listener != nil {
		t.listener.Close()
	}

	done := make(chan struct{})
	go func() {
		t.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return
	case <-time.After(15 * time.Second):
		return
	}
}

func (t *Tunnel) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := t.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	wsConn := NewWebSocketConn(conn)

	if t.handler == nil {
		// 没有处理器时直接关闭，避免连接被升级后无人接管而泄漏
		wsConn.Close()
		return
	}

	t.IncrConnection()

	t.wg.Add(1)
	go func() {
		defer t.wg.Done()
		defer t.DecrConnection()
		t.handler(wsConn)
	}()
}

type WebSocketConn struct {
	conn       *websocket.Conn
	local      io.Reader
	remote     io.Reader
	obfuscator *Obfuscator
	stopChan   chan struct{}
	stopOnce   sync.Once
	writeMu    sync.Mutex
	curReader  io.Reader
}

func NewWebSocketConn(conn *websocket.Conn) *WebSocketConn {
	return &WebSocketConn{
		conn:       conn,
		obfuscator: NewObfuscator(),
		stopChan:   make(chan struct{}),
	}
}

func (wsc *WebSocketConn) RemoteAddr() net.Addr {
	return wsc.conn.RemoteAddr()
}

func (wsc *WebSocketConn) LocalAddr() net.Addr {
	return wsc.conn.LocalAddr()
}

// logReadResult 打印一次读取的字节数与前几个字节，便于排查 WebSocket 分片问题。
//
// 注意：这是调试输出，在生产环境中应该关闭。通过 build tag 或配置控制。
// 当前保留是因为 WebSocket 分片问题尚未完全解决，需要诊断信息。
func logReadResult(source, suffix string, n int, p []byte) {
	// 调试输出已关闭：日志量大且会拖慢热路径。
	// 如需排查 WebSocket 分片问题，取消下面的注释即可。
	_ = source
	_ = suffix
	_ = n
	_ = p
}

func (wsc *WebSocketConn) Read(p []byte) (int, error) {
	if wsc.local != nil {
		n, err := wsc.local.Read(p)
		if err == io.EOF {
			wsc.local = nil
			// 关键修复：即使 EOF，也要返回已读取的数据，否则数据会被后续读取覆盖
			if n > 0 {
				logReadResult("local reader", " (EOF)", n, p)
				return n, nil
			}
		} else {
			return n, err
		}
	}

	// Continue reading from the current reader if it still has data
	if wsc.curReader != nil {
		n, err := wsc.curReader.Read(p)
		if err == io.EOF {
			wsc.curReader = nil
			if n > 0 {
				logReadResult("curReader", " (EOF)", n, p)
				return n, nil
			}
		} else if err != nil {
			return n, err
		} else {
			// err == nil
			if n > 0 {
				// 成功读取了数据，返回（curReader 保留，下次继续读取剩余数据）
				return n, nil
			}
			// n=0, err=nil: reader 暂时无数据但未 EOF
			// 注意：不应调用 NextReader()，否则会丢弃 curReader 中的剩余数据
			// 安全做法：返回 0, nil 让调用方重试（虽然违反 io.Reader 约定，但比丢数据好）
			// 实际上 gorilla/websocket 的 reader 不会返回 (0, nil)，所以这里不会到达
		}
	}

	for {
		messageType, reader, err := wsc.conn.NextReader()
		if err != nil {
			return 0, err
		}

		if messageType == websocket.PongMessage || messageType == websocket.PingMessage {
			io.Copy(io.Discard, reader)
			continue
		}

		n, err := reader.Read(p)
		if err == io.EOF {
			if n > 0 {
				wsc.curReader = nil
				logReadResult("new reader", " (EOF)", n, p)
				return n, nil
			}
			continue // empty message, try next
		} else if err != nil {
			return n, err
		}

		// Message has more data, save reader for next Read() call
		wsc.curReader = reader
		logReadResult("new reader", " (more)", n, p)
		return n, nil
	}
}

func (wsc *WebSocketConn) Write(p []byte) (int, error) {
	wsc.writeMu.Lock()
	defer wsc.writeMu.Unlock()
	// 单次写入必须有上限：移动网络上行拥塞时 TCP 发送缓冲区可能长时间无进展，
	// 没有写截止时间会让 WriteMessage 永久阻塞并一直持有写锁，
	// 导致 pong 发不出去、对端把整条 mux 会话判死（节点日志里的成片 i/o timeout）。
	_ = wsc.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	err := wsc.conn.WriteMessage(websocket.BinaryMessage, p)
	if err != nil {
		return 0, err
	}
	return len(p), nil
}

func (wsc *WebSocketConn) WriteText(data string) error {
	wsc.writeMu.Lock()
	defer wsc.writeMu.Unlock()
	_ = wsc.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	return wsc.conn.WriteMessage(websocket.TextMessage, []byte(data))
}

func (wsc *WebSocketConn) WritePing() error {
	wsc.writeMu.Lock()
	defer wsc.writeMu.Unlock()
	// 心跳帧必须能尽快发出，用更短的截止时间避免被拥塞的数据写拖住。
	_ = wsc.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	return wsc.conn.WriteMessage(websocket.PingMessage, nil)
}

func (wsc *WebSocketConn) StartObfuscation() {
	go wsc.obfuscationLoop()
}

// StopObfuscation 停止混淆循环。可重复调用（清理路径可能被走两次）。
func (wsc *WebSocketConn) StopObfuscation() {
	wsc.stopOnce.Do(func() {
		close(wsc.stopChan)
	})
}

func (wsc *WebSocketConn) obfuscationLoop() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-wsc.stopChan:
			return
		case <-ticker.C:
			if wsc.obfuscator.ShouldSendHeartbeat() {
				if err := wsc.WritePing(); err != nil {
					return
				}
			}
		}
	}
}

func (wsc *WebSocketConn) Close() error {
	return wsc.conn.Close()
}

func (wsc *WebSocketConn) SetReadDeadline(t time.Time) error {
	return wsc.conn.SetReadDeadline(t)
}

func (wsc *WebSocketConn) SetWriteDeadline(t time.Time) error {
	return wsc.conn.SetWriteDeadline(t)
}

func (wsc *WebSocketConn) SetDeadline(t time.Time) error {
	if err := wsc.SetReadDeadline(t); err != nil {
		return err
	}
	return wsc.SetWriteDeadline(t)
}

func (t *Tunnel) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"status":"healthy"}`))
}

func (t *Tunnel) handleStats(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(fmt.Sprintf(`{"connections":%d,"bytes_read":%d,"bytes_written":%d}`,
		t.connectionCount.Load(), t.totalBytesRead.Load(), t.totalBytesWrite.Load())))
}

func (t *Tunnel) IncrConnection() {
	t.connectionCount.Add(1)
}

func (t *Tunnel) DecrConnection() {
	t.connectionCount.Add(-1)
}

func (t *Tunnel) AddBytesRead(n int64) {
	t.totalBytesRead.Add(n)
}

func (t *Tunnel) AddBytesWrite(n int64) {
	t.totalBytesWrite.Add(n)
}

func CreateTLSConfig(certFile, keyFile string) (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("failed to load certificate: %w", err)
	}

	config := &tls.Config{
		Certificates: []tls.Certificate{cert},
		NextProtos:   []string{"http/1.1"},
	}

	return config, nil
}
