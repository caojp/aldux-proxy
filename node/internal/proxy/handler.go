package proxy

import (
	"aldux-proxy/node/internal/session"
	"aldux-proxy/pkg/mux"
	"aldux-proxy/pkg/proxy"
	"aldux-proxy/pkg/tunnel"
	"context"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

type ProxyHandler struct {
	sessionManager *session.SessionManager
	totalUpload    *int64
	totalDownload  *int64
	logger         ProxyLogger
}

type ProxyLogger interface {
	Info(message, username, connectionID, module string)
	Warn(message, username, connectionID, module string)
	Error(message, username, connectionID, module string, err error)
}

func NewProxyHandler(sm *session.SessionManager, tu, td *int64, logger ProxyLogger) *ProxyHandler {
	return &ProxyHandler{
		sessionManager: sm,
		totalUpload:    tu,
		totalDownload:  td,
		logger:         logger,
	}
}

func (ph *ProxyHandler) HandleWebSocket(conn *websocket.Conn, username, connectionID string) {
	defer conn.Close()

	wsConn := tunnel.NewWebSocketConn(conn)

	ph.logger.Info("Starting key exchange", username, connectionID, "Proxy")

	secureTunnel, err := tunnel.NewSecureTunnel(wsConn, nil, true)
	if err != nil {
		ph.logger.Error(fmt.Sprintf("Key exchange failed: %v", err), username, connectionID, "Proxy", err)
		return
	}

	ph.logger.Info("Key exchange successful", username, connectionID, "Proxy")

	wsConn.StartObfuscation()

	ph.logger.Info("Establishing mux session", username, connectionID, "Proxy")

	muxSession, err := mux.NewServerSession(secureTunnel)
	if err != nil {
		ph.logger.Error(fmt.Sprintf("Mux session failed: %v", err), username, connectionID, "Proxy", err)
		return
	}
	defer muxSession.Close()

	ph.logger.Info("Mux session established", username, connectionID, "Proxy")

	var wg sync.WaitGroup

	for {
		stream, err := muxSession.AcceptStream()
		if err != nil {
			ph.logger.Warn(fmt.Sprintf("Stream accept failed: %v", err), username, connectionID, "Proxy")
			break
		}

		wg.Add(1)
		go ph.handleStream(stream, username, connectionID, &wg)
	}

	wg.Wait()
}

func (ph *ProxyHandler) handleStream(stream net.Conn, username, connectionID string, wg *sync.WaitGroup) {
	defer wg.Done()
	defer stream.Close()

	trafficStream := &TrafficStatStream{
		Conn:         stream,
		username:     username,
		connectionID: connectionID,
		upload:       ph.totalUpload,
		download:     ph.totalDownload,
		sessionMgr:   ph.sessionManager,
	}

	if err := proxy.Handshake(trafficStream); err != nil {
		ph.logger.Warn(fmt.Sprintf("SOCKS5 handshake failed: %v", err), username, connectionID, "Proxy")
		return
	}

	req, err := proxy.ReadRequest(trafficStream)
	if err != nil {
		ph.logger.Warn(fmt.Sprintf("Failed to read request: %v", err), username, connectionID, "Proxy")
		return
	}

	if req.Command == proxy.UDPAssociate {
		ph.handleUDPAssociate(trafficStream, req, username, connectionID)
		return
	}

	if req.Command != proxy.Connect {
		resp := &proxy.Response{
			Version: proxy.Version,
			Reply:   proxy.CommandNotSupported,
			BndAddr: "0.0.0.0",
			BndPort: 0,
		}
		proxy.WriteResponse(trafficStream, resp)
		return
	}

	ph.handleCONNECT(trafficStream, req, username, connectionID)
}

func (ph *ProxyHandler) handleCONNECT(stream net.Conn, req *proxy.Request, username, connectionID string) {
	target := formatAddress(req.DstAddr, req.DstPort)
	ph.logger.Info(fmt.Sprintf("TCP CONNECT: %s", target), username, connectionID, "Proxy")

	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	targetConn, err := dialer.DialContext(ctx, "tcp", target)
	if err != nil {
		ph.logger.Warn(fmt.Sprintf("Failed to connect to target: %v", err), username, connectionID, "Proxy")
		resp := &proxy.Response{
			Version: proxy.Version,
			Reply:   proxy.GeneralFailure,
			BndAddr: "0.0.0.0",
			BndPort: 0,
		}
		proxy.WriteResponse(stream, resp)
		return
	}
	defer targetConn.Close()

	tcpConn, ok := targetConn.(*net.TCPConn)
	if ok {
		tcpConn.SetKeepAlive(true)
		tcpConn.SetKeepAlivePeriod(30 * time.Second)
		tcpConn.SetLinger(0)
	}

	resp := &proxy.Response{
		Version: proxy.Version,
		Reply:   proxy.Succeeded,
		BndAddr: "0.0.0.0",
		BndPort: 0,
	}
	if err := proxy.WriteResponse(stream, resp); err != nil {
		ph.logger.Warn(fmt.Sprintf("Failed to send response: %v", err), username, connectionID, "Proxy")
		return
	}

	ph.logger.Info(fmt.Sprintf("Starting TCP relay: %s", target), username, connectionID, "Proxy")

	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		_, err := io.Copy(targetConn, stream)
		if err != nil && err != io.EOF {
			ph.logger.Warn(fmt.Sprintf("Relay upload error: %v", err), username, connectionID, "Proxy")
		}
		targetConn.Close()
	}()

	go func() {
		defer wg.Done()
		_, err := io.Copy(stream, targetConn)
		if err != nil && err != io.EOF {
			ph.logger.Warn(fmt.Sprintf("Relay download error: %v", err), username, connectionID, "Proxy")
		}
	}()

	wg.Wait()
}

func formatAddress(addr string, port uint16) string {
	if strings.Contains(addr, ":") {
		return fmt.Sprintf("[%s]:%d", addr, port)
	}
	return fmt.Sprintf("%s:%d", addr, port)
}

func (ph *ProxyHandler) handleUDPAssociate(stream net.Conn, req *proxy.Request, username, connectionID string) {
	ph.logger.Info(fmt.Sprintf("UDP ASSOCIATE: %s:%d", req.DstAddr, req.DstPort), username, connectionID, "Proxy")

	relayAddr := fmt.Sprintf("127.0.0.1:%d", 10000+time.Now().UnixNano()%50000)
	udpAddr, err := net.ResolveUDPAddr("udp", relayAddr)
	if err != nil {
		ph.logger.Error(fmt.Sprintf("Failed to resolve UDP address: %v", err), username, connectionID, "Proxy", err)
		resp := &proxy.Response{
			Version: proxy.Version,
			Reply:   proxy.GeneralFailure,
			BndAddr: "0.0.0.0",
			BndPort: 0,
		}
		proxy.WriteResponse(stream, resp)
		return
	}

	udpConn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		ph.logger.Error(fmt.Sprintf("Failed to listen UDP: %v", err), username, connectionID, "Proxy", err)
		resp := &proxy.Response{
			Version: proxy.Version,
			Reply:   proxy.GeneralFailure,
			BndAddr: "0.0.0.0",
			BndPort: 0,
		}
		proxy.WriteResponse(stream, resp)
		return
	}
	defer udpConn.Close()

	resp := &proxy.Response{
		Version: proxy.Version,
		Reply:   proxy.Succeeded,
		BndAddr: "127.0.0.1",
		BndPort: uint16(udpConn.LocalAddr().(*net.UDPAddr).Port),
	}
	if err := proxy.WriteResponse(stream, resp); err != nil {
		ph.logger.Warn(fmt.Sprintf("Failed to send UDP response: %v", err), username, connectionID, "Proxy")
		return
	}

	buf := make([]byte, 1)
	_, _ = stream.Read(buf)
}

type TrafficStatStream struct {
	net.Conn
	username     string
	connectionID string
	upload       *int64
	download     *int64
	sessionMgr   *session.SessionManager
}

func (t *TrafficStatStream) Read(p []byte) (int, error) {
	n, err := t.Conn.Read(p)
	if n > 0 {
		atomic.AddInt64(t.download, int64(n))
		t.sessionMgr.UpdateTraffic(t.connectionID, 0, int64(n))
	}
	return n, err
}

func (t *TrafficStatStream) Write(p []byte) (int, error) {
	n, err := t.Conn.Write(p)
	if n > 0 {
		atomic.AddInt64(t.upload, int64(n))
		t.sessionMgr.UpdateTraffic(t.connectionID, int64(n), 0)
	}
	return n, err
}
