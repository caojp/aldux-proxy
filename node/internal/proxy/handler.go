package proxy

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"

	"aldux-proxy/node/internal/logger"
	"aldux-proxy/node/internal/session"
	"aldux-proxy/pkg/mux"
	"aldux-proxy/pkg/proxy"
	"aldux-proxy/pkg/tunnel"

	"github.com/gorilla/websocket"
)

// 代理层超时与端口分配参数。
const (
	connectTimeout  = 10 * time.Second
	keepAlivePeriod = 30 * time.Second

	// UDP ASSOCIATE 的本地中继端口在 [base, base+span) 内随机选取
	udpRelayPortBase = 10000
	udpRelayPortSpan = 50000
)

// ProxyHandler 处理单个用户 WebSocket 上多路复用的 SOCKS5 流。
type ProxyHandler struct {
	sessionManager *session.SessionManager
	totalUpload    *int64
	totalDownload  *int64
	log            *logger.ScopedLogger
}

// NewProxyHandler 创建代理处理器。log 应已绑定模块名，用户上下文由 HandleWebSocket 补充。
func NewProxyHandler(sm *session.SessionManager, tu, td *int64, log *logger.ScopedLogger) *ProxyHandler {
	return &ProxyHandler{
		sessionManager: sm,
		totalUpload:    tu,
		totalDownload:  td,
		log:            log,
	}
}

// HandleWebSocket 在一条 WebSocket 上建立 mux 会话，并逐条处理其中的 SOCKS5 流。
func (ph *ProxyHandler) HandleWebSocket(conn *websocket.Conn, username, connectionID string) {
	defer conn.Close()

	log := ph.log.ForUser(username, connectionID)

	wsConn := tunnel.NewWebSocketConn(conn)

	log.Info("Starting obfuscation")
	wsConn.StartObfuscation()

	log.Info("Establishing mux session")

	muxSession, err := mux.NewServerSession(wsConn)
	if err != nil {
		log.Error(fmt.Sprintf("Mux session failed: %v", err), err)
		return
	}
	defer muxSession.Close()

	log.Info("Mux session established")

	var wg sync.WaitGroup

	for {
		stream, err := muxSession.AcceptStream()
		if err != nil {
			log.Warn(fmt.Sprintf("Stream accept failed: %v", err))
			break
		}

		wg.Add(1)
		go ph.handleStream(stream, username, connectionID, &wg)
	}

	wg.Wait()
}

// handleStream 读取一条流上的 SOCKS5 请求，并按命令分发。
func (ph *ProxyHandler) handleStream(stream net.Conn, username, connectionID string, wg *sync.WaitGroup) {
	defer wg.Done()
	defer stream.Close()

	log := ph.log.ForUser(username, connectionID)

	trafficStream := &TrafficStatStream{
		Conn:         stream,
		connectionID: connectionID,
		upload:       ph.totalUpload,
		download:     ph.totalDownload,
		sessionMgr:   ph.sessionManager,
	}

	req, err := proxy.ReadRequest(trafficStream)
	if err != nil {
		log.Warn(fmt.Sprintf("Failed to read request: %v", err))
		return
	}

	switch req.Command {
	case proxy.Connect:
		ph.handleCONNECT(trafficStream, req, log)
	case proxy.UDPAssociate:
		ph.handleUDPAssociate(trafficStream, req, log)
	default:
		proxy.ReplyFailure(trafficStream, proxy.CommandNotSupported)
	}
}

// handleCONNECT 建立到目标地址的 TCP 连接并双向转发。
func (ph *ProxyHandler) handleCONNECT(stream net.Conn, req *proxy.Request, log *logger.ScopedLogger) {
	target := formatAddress(req.DstAddr, req.DstPort)
	log.Info(fmt.Sprintf("TCP CONNECT: %s", target))

	ctx, cancel := context.WithTimeout(context.Background(), connectTimeout)
	defer cancel()

	dialer := &net.Dialer{
		Timeout:   connectTimeout,
		KeepAlive: keepAlivePeriod,
	}

	targetConn, err := dialer.DialContext(ctx, "tcp", target)
	if err != nil {
		log.Warn(fmt.Sprintf("Failed to connect to target: %v", err))
		proxy.ReplyFailure(stream, proxy.GeneralFailure)
		return
	}
	defer targetConn.Close()

	if tcpConn, ok := targetConn.(*net.TCPConn); ok {
		tcpConn.SetKeepAlive(true)
		tcpConn.SetKeepAlivePeriod(keepAlivePeriod)
		tcpConn.SetLinger(0)
	}

	if err := proxy.Reply(stream, proxy.Succeeded, proxy.UnspecifiedHost, 0); err != nil {
		log.Warn(fmt.Sprintf("Failed to send response: %v", err))
		return
	}

	log.Info(fmt.Sprintf("Starting TCP relay: %s", target))

	proxy.Relay(stream, targetConn, stream, func(direction string, err error) {
		log.Warn(fmt.Sprintf("Relay %s error: %v", direction, err))
	})
}

// handleUDPAssociate 处理 UDP ASSOCIATE。
//
// 当前实现只在本地开一个 UDP 端口并应答，尚未真正转发 UDP 数据报；
// 随后阻塞等待客户端关闭，以免立刻返回导致 handleStream 的 defer 关掉整条流。
func (ph *ProxyHandler) handleUDPAssociate(stream net.Conn, req *proxy.Request, log *logger.ScopedLogger) {
	log.Info(fmt.Sprintf("UDP ASSOCIATE: %s:%d", req.DstAddr, req.DstPort))

	relayAddr := fmt.Sprintf("127.0.0.1:%d", udpRelayPortBase+time.Now().UnixNano()%udpRelayPortSpan)
	udpAddr, err := net.ResolveUDPAddr("udp", relayAddr)
	if err != nil {
		log.Error(fmt.Sprintf("Failed to resolve UDP address: %v", err), err)
		proxy.ReplyFailure(stream, proxy.GeneralFailure)
		return
	}

	udpConn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		log.Error(fmt.Sprintf("Failed to listen UDP: %v", err), err)
		proxy.ReplyFailure(stream, proxy.GeneralFailure)
		return
	}
	defer udpConn.Close()

	bndPort := uint16(udpConn.LocalAddr().(*net.UDPAddr).Port)
	if err := proxy.Reply(stream, proxy.Succeeded, "127.0.0.1", bndPort); err != nil {
		log.Warn(fmt.Sprintf("Failed to send UDP response: %v", err))
		return
	}

	buf := make([]byte, 1)
	_, _ = stream.Read(buf)
}

// formatAddress 把 SOCKS5 请求中的地址与端口拼成 host:port（IPv6 自动加方括号）。
func formatAddress(addr string, port uint16) string {
	return net.JoinHostPort(addr, strconv.FormatUint(uint64(port), 10))
}
