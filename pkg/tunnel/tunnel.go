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
	"time"

	"github.com/gorilla/websocket"
)

type TunnelConfig struct {
	ListenAddr     string
	CertFile       string
	KeyFile        string
	Path           string
	TLSConfig      *tls.Config
	AllowedOrigins []string
}

type Tunnel struct {
	config          *TunnelConfig
	handler         func(*WebSocketConn)
	server          *http.Server
	tlsConfig       *tls.Config
	listener        net.Listener
	stopChan        chan struct{}
	wg              sync.WaitGroup
	connectionCount int32
	totalBytesRead  int64
	totalBytesWrite int64
	mu              sync.Mutex
	upgrader        websocket.Upgrader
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
	close(t.stopChan)
	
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
	if t.handler != nil {
		t.wg.Add(1)
		go func() {
			defer t.wg.Done()
			t.handler(wsConn)
		}()
	}
}

type WebSocketConn struct {
	conn       *websocket.Conn
	local      io.Reader
	remote     io.Reader
	obfuscator *Obfuscator
	stopChan   chan struct{}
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

func (wsc *WebSocketConn) Read(p []byte) (int, error) {
	if wsc.local != nil {
		n, err := wsc.local.Read(p)
		if err == io.EOF {
			wsc.local = nil
			// 关键修复：即使 EOF，也要返回已读取的数据，否则数据会被后续读取覆盖
			if n > 0 {
				fmt.Printf("[WebSocket Read] local reader returned %d bytes (EOF)\n", n)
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
				if n <= 8 {
					fmt.Printf("[WebSocket Read] curReader returned %d bytes (EOF): %v\n", n, p[:n])
				} else {
					fmt.Printf("[WebSocket Read] curReader returned %d bytes (EOF), first 8: %v\n", n, p[:8])
				}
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
				if n <= 8 {
					fmt.Printf("[WebSocket Read] new reader returned %d bytes (EOF): %v\n", n, p[:n])
				} else {
					fmt.Printf("[WebSocket Read] new reader returned %d bytes (EOF), first 8: %v\n", n, p[:8])
				}
				return n, nil
			}
			continue // empty message, try next
		} else if err != nil {
			return n, err
		}

		// Message has more data, save reader for next Read() call
		wsc.curReader = reader
		if n <= 8 {
			fmt.Printf("[WebSocket Read] new reader returned %d bytes (more): %v\n", n, p[:n])
		} else {
			fmt.Printf("[WebSocket Read] new reader returned %d bytes (more), first 8: %v\n", n, p[:8])
		}
		return n, nil
	}
}

func (wsc *WebSocketConn) Write(p []byte) (int, error) {
	wsc.writeMu.Lock()
	defer wsc.writeMu.Unlock()
	err := wsc.conn.WriteMessage(websocket.BinaryMessage, p)
	if err != nil {
		fmt.Printf("[WebSocket] Write error: %v\n", err)
		return 0, err
	}
	return len(p), nil
}

func (wsc *WebSocketConn) WriteText(data string) error {
	wsc.writeMu.Lock()
	defer wsc.writeMu.Unlock()
	return wsc.conn.WriteMessage(websocket.TextMessage, []byte(data))
}

func (wsc *WebSocketConn) WritePing() error {
	wsc.writeMu.Lock()
	defer wsc.writeMu.Unlock()
	err := wsc.conn.WriteMessage(websocket.PingMessage, nil)
	if err != nil {
		fmt.Printf("[WebSocket] WritePing error: %v\n", err)
	}
	return err
}

func (wsc *WebSocketConn) StartObfuscation() {
	go wsc.obfuscationLoop()
}

func (wsc *WebSocketConn) StopObfuscation() {
	close(wsc.stopChan)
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
					fmt.Printf("[Obfuscation] Ping failed: %v, stopping obfuscation loop\n", err)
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
	t.mu.Lock()
	connCount := t.connectionCount
	bytesRead := t.totalBytesRead
	bytesWrite := t.totalBytesWrite
	t.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(fmt.Sprintf(`{"connections":%d,"bytes_read":%d,"bytes_written":%d}`, connCount, bytesRead, bytesWrite)))
}

func (t *Tunnel) IncrConnection() {
	t.mu.Lock()
	t.connectionCount++
	t.mu.Unlock()
}

func (t *Tunnel) DecrConnection() {
	t.mu.Lock()
	t.connectionCount--
	t.mu.Unlock()
}

func (t *Tunnel) AddBytesRead(n int64) {
	t.mu.Lock()
	t.totalBytesRead += n
	t.mu.Unlock()
}

func (t *Tunnel) AddBytesWrite(n int64) {
	t.mu.Lock()
	t.totalBytesWrite += n
	t.mu.Unlock()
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
