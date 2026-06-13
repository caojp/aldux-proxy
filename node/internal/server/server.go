package server

import (
	"aldux-proxy/node/internal/config"
	"aldux-proxy/node/internal/logger"
	"aldux-proxy/node/internal/manager"
	"aldux-proxy/node/internal/proxy"
	"aldux-proxy/node/internal/session"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
)

// NodeServer 节点服务器
type NodeServer struct {
	config         *config.Config
	managerClient  *manager.ManagerClient
	sessionManager *session.SessionManager
	logger         *logger.NodeLogger
	proxyHandler   *proxy.ProxyHandler

	totalUpload   int64
	totalDownload int64

	connections map[*websocket.Conn]*ConnectionContext
	connMu      sync.RWMutex

	periodStart time.Time
	httpServer  *http.Server
	shutdownCh  chan struct{}
	shutdownMu  sync.Mutex
	shutdown    bool

	upgrader websocket.Upgrader
}

// ConnectionContext 连接上下文
type ConnectionContext struct {
	Conn         *websocket.Conn
	Username     string
	ConnectionID string
	RemoteAddr   string
}

// NewNodeServer 创建节点服务器
func NewNodeServer(cfg *config.Config) (*NodeServer, error) {
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	managerClient := manager.NewManagerClient(cfg)
	sessionManager := session.NewSessionManager(cfg.MaxConnectionsPerUser)

	ns := &NodeServer{
		config:         cfg,
		managerClient:  managerClient,
		sessionManager: sessionManager,
		connections:    make(map[*websocket.Conn]*ConnectionContext),
		periodStart:    time.Now(),
		shutdownCh:     make(chan struct{}),
	}

	// 初始化WebSocket upgrader
	ns.upgrader = websocket.Upgrader{
		ReadBufferSize:    4096,
		WriteBufferSize:   4096,
		EnableCompression: true,
		CheckOrigin:       ns.checkOrigin,
	}

	ns.logger = logger.NewNodeLogger(
		managerClient,
		time.Duration(cfg.LogReportInterval)*time.Second,
		1000,
	)

	ns.proxyHandler = proxy.NewProxyHandler(
		sessionManager,
		&ns.totalUpload,
		&ns.totalDownload,
		ns.logger,
	)

	return ns, nil
}

// checkOrigin 检查Origin头
func (ns *NodeServer) checkOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")

	// 如果没有配置允许的Origin列表，允许所有Origin（开发模式）
	if len(ns.config.AllowedOrigins) == 0 {
		return true
	}

	// 如果没有Origin头，可能是直接访问，允许
	if origin == "" {
		return true
	}

	// 检查Origin是否在白名单中
	for _, allowed := range ns.config.AllowedOrigins {
		if strings.EqualFold(allowed, "*") {
			return true
		}
		if strings.EqualFold(allowed, origin) {
			return true
		}
	}

	ns.logger.Warn("Rejected WebSocket connection from invalid origin: "+origin, "", "", "WebSocket")
	return false
}

// Start 启动节点服务器
func (ns *NodeServer) Start() error {
	// 连接到Manager
	if err := ns.managerClient.Connect(); err != nil {
		return fmt.Errorf("failed to connect to manager: %w", err)
	}
	defer ns.managerClient.Close()

	ns.logger.Info("Connecting to Manager...", "", "", "NodeServer")

	// 注册节点
	if _, err := ns.managerClient.Register(); err != nil {
		return fmt.Errorf("failed to register node: %w", err)
	}
	ns.logger.Info("Node registered successfully", "", "", "NodeServer")

	// 启动后台任务
	go ns.startHeartbeatLoop()
	go ns.startTrafficReportLoop()
	go ns.startSessionCleanupLoop()
	ns.logger.StartReportLoop()

	// 启动WebSocket服务器
	return ns.startWebSocketServer()
}

// startWebSocketServer 启动WebSocket服务器
func (ns *NodeServer) startWebSocketServer() error {
	mux := http.NewServeMux()
	mux.HandleFunc(ns.config.WebSocketPath, ns.handleWebSocket)

	// 添加健康检查接口
	mux.HandleFunc("/health", ns.handleHealthCheck)

	// 添加代理到Manager的API（认证相关）
	mux.HandleFunc("/api/v1/auth/", ns.handleManagerProxy)
	mux.HandleFunc("/api/v1/user/", ns.handleManagerProxy)
	mux.HandleFunc("/api/v1/captcha/", ns.handleManagerProxy)

	// 加载TLS证书
	certFile := "../../certs/server.crt"
	keyFile := "../../certs/server.key"

	if _, err := os.Stat(certFile); os.IsNotExist(err) {
		certFile = "certs/server.crt"
		keyFile = "certs/server.key"
	}

	tlsConfig := &tls.Config{
		Certificates: make([]tls.Certificate, 1),
		MinVersion:   tls.VersionTLS12,
		CipherSuites: []uint16{
			tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,
			tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
			tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
			tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
			tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305,
			tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305,
		},
	}

	var err error
	tlsConfig.Certificates[0], err = tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		ns.logger.Warn("Failed to load TLS certificate, using HTTP", "", "", "NodeServer")
		ns.logger.Warn(fmt.Sprintf("Error: %v", err), "", "", "NodeServer")
		ns.logger.Info(fmt.Sprintf("Starting HTTP server on %s", ns.config.ListenAddress), "", "", "NodeServer")
		ns.httpServer = &http.Server{
			Addr:         ns.config.ListenAddress,
			Handler:      mux,
			ReadTimeout:  30 * time.Second,
			WriteTimeout: 30 * time.Second,
			IdleTimeout:  60 * time.Second,
		}
		return ns.httpServer.ListenAndServe()
	}

	ns.httpServer = &http.Server{
		Addr:         ns.config.ListenAddress,
		Handler:      mux,
		TLSConfig:    tlsConfig,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	ns.logger.Info(fmt.Sprintf("Starting WebSocket server on %s%s", ns.config.ListenAddress, ns.config.WebSocketPath), "", "", "NodeServer")
	return ns.httpServer.ListenAndServeTLS("", "")
}

// handleHealthCheck 健康检查
func (ns *NodeServer) handleHealthCheck(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":    "healthy",
		"node_id":   ns.config.NodeID,
		"timestamp": time.Now().Unix(),
	})
}

// handleWebSocket 处理WebSocket连接
func (ns *NodeServer) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	// 从查询参数获取Token
	token := r.URL.Query().Get("token")
	if token == "" {
		ns.logger.Warn("No token provided", "", "", "WebSocket")
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	clientIP := getClientIP(r)

	// 验证Token
	valid, username, _, err := ns.managerClient.VerifyToken(token, clientIP)
	if err != nil || !valid {
		ns.logger.Warn(fmt.Sprintf("Token verification failed: %v", err), "", "", "WebSocket")
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// 检查用户状态
	enabled, expired, trafficExceeded, _, _, _, message := ns.managerClient.CheckUserStatus(username)
	if !enabled || expired || trafficExceeded {
		ns.logger.Warn(fmt.Sprintf("User connection rejected: %s", message), username, "", "WebSocket")
		http.Error(w, message, http.StatusForbidden)
		return
	}

	// 升级WebSocket连接
	conn, err := ns.upgrader.Upgrade(w, r, nil)
	if err != nil {
		ns.logger.Error("WebSocket upgrade failed", username, "", "WebSocket", err)
		return
	}

	// 生成连接ID
	connectionID := fmt.Sprintf("conn-%d", time.Now().UnixNano())

	// 添加会话
	if err := ns.sessionManager.AddSession(username, connectionID, clientIP); err != nil {
		ns.logger.Error(fmt.Sprintf("Failed to add session: %v", err), username, connectionID, "WebSocket", nil)
		conn.Close()
		return
	}

	ns.logger.Info(fmt.Sprintf("User connected: %s from %s", username, clientIP), username, connectionID, "WebSocket")

	// 保存连接
	ctx := &ConnectionContext{
		Conn:         conn,
		Username:     username,
		ConnectionID: connectionID,
		RemoteAddr:   clientIP,
	}

	ns.connMu.Lock()
	ns.connections[conn] = ctx
	ns.connMu.Unlock()

	// 处理连接
	ns.handleConnection(conn, ctx)
}

// handleConnection 处理连接
func (ns *NodeServer) handleConnection(conn *websocket.Conn, ctx *ConnectionContext) {
	defer func() {
		conn.Close()
		ns.connMu.Lock()
		delete(ns.connections, conn)
		ns.connMu.Unlock()
		ns.sessionManager.RemoveSession(ctx.ConnectionID)
		ns.logger.Info("User disconnected", ctx.Username, ctx.ConnectionID, "WebSocket")
	}()

	// 使用代理处理器处理连接
	ns.proxyHandler.HandleWebSocket(conn, ctx.Username, ctx.ConnectionID)
}

// startHeartbeatLoop 启动心跳循环
func (ns *NodeServer) startHeartbeatLoop() {
	ticker := time.NewTicker(time.Duration(ns.config.HeartbeatInterval) * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		stats := &config.NodeStats{
			ActiveConnections: ns.sessionManager.GetActiveCount(),
		}

		if err := ns.managerClient.SendHeartbeat(stats); err != nil {
			ns.logger.Warn(fmt.Sprintf("Heartbeat failed: %v", err), "", "", "Heartbeat")
		}
	}
}

// startTrafficReportLoop 启动流量上报循环
func (ns *NodeServer) startTrafficReportLoop() {
	ticker := time.NewTicker(time.Duration(ns.config.TrafficReportInterval) * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		connections := ns.sessionManager.GetAllSessions()
		totalUpload := atomic.LoadInt64(&ns.totalUpload)
		totalDownload := atomic.LoadInt64(&ns.totalDownload)
		periodEnd := time.Now()

		if err := ns.managerClient.ReportTraffic(connections, totalUpload, totalDownload, ns.periodStart, periodEnd); err != nil {
			ns.logger.Warn(fmt.Sprintf("Traffic report failed: %v", err), "", "", "Traffic")
		}

		// 重置周期
		ns.periodStart = periodEnd
		atomic.StoreInt64(&ns.totalUpload, 0)
		atomic.StoreInt64(&ns.totalDownload, 0)
	}
}

// startSessionCleanupLoop 启动会话清理循环
func (ns *NodeServer) startSessionCleanupLoop() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		cleaned := ns.sessionManager.CleanupInactiveSessions(30 * time.Minute)
		if cleaned > 0 {
			ns.logger.Info(fmt.Sprintf("Cleaned %d inactive sessions", cleaned), "", "", "Session")
		}
	}
}

// KickUser 踢出用户
func (ns *NodeServer) KickUser(username, reason string) int64 {
	connectionIDs := ns.sessionManager.KickUser(username)

	ns.connMu.RLock()
	for conn, ctx := range ns.connections {
		if ctx.Username == username {
			conn.Close()
		}
	}
	ns.connMu.RUnlock()

	ns.logger.Info(fmt.Sprintf("User kicked: %s, reason: %s, connections: %d", username, reason, len(connectionIDs)), username, "", "KickUser")

	return int64(len(connectionIDs))
}

// getClientIP 获取客户端IP
func getClientIP(r *http.Request) string {
	// 检查X-Forwarded-For头
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		if len(parts) > 0 {
			return strings.TrimSpace(parts[0])
		}
	}

	// 检查X-Real-IP头
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return xri
	}

	// 从RemoteAddr获取
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// Shutdown 优雅关闭服务器
func (ns *NodeServer) Shutdown() error {
	ns.shutdownMu.Lock()
	if ns.shutdown {
		ns.shutdownMu.Unlock()
		return nil
	}
	ns.shutdown = true
	close(ns.shutdownCh)
	ns.shutdownMu.Unlock()

	ns.logger.Info("Initiating graceful shutdown...", "", "", "NodeServer")

	// 关闭所有活跃的WebSocket连接
	ns.connMu.Lock()
	for conn := range ns.connections {
		conn.Close()
	}
	ns.connections = make(map[*websocket.Conn]*ConnectionContext)
	ns.connMu.Unlock()

	// 关闭HTTP服务器
	if ns.httpServer != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := ns.httpServer.Shutdown(ctx); err != nil {
			ns.logger.Warn(fmt.Sprintf("HTTP server shutdown error: %v", err), "", "", "NodeServer")
		}
	}

	// 上报剩余流量
	if err := ns.flushRemainingTraffic(); err != nil {
		ns.logger.Warn(fmt.Sprintf("Failed to flush remaining traffic: %v", err), "", "", "NodeServer")
	}

	// 刷新日志
	ns.logger.Flush()

	// 关闭Manager客户端
	ns.managerClient.Close()

	ns.logger.Info("Graceful shutdown completed", "", "", "NodeServer")
	return nil
}

// handleManagerProxy 代理请求到Manager
func (ns *NodeServer) handleManagerProxy(w http.ResponseWriter, r *http.Request) {
	// 构建Manager的地址（假设Manager运行在 8090 端口）
	managerURL := "http://localhost:8090" + r.URL.Path

	// 如果Manager配置了地址，使用配置的地址，但将gRPC端口(50051)替换为HTTP端口(8090)
	if ns.config.ManagerAddress != "" {
		managerAddr := ns.config.ManagerAddress
		// 将gRPC端口50051替换为HTTP API端口8090
		managerAddr = strings.Replace(managerAddr, ":50051", ":8090", 1)
		managerURL = "http://" + managerAddr + r.URL.Path
	}

	// 创建新请求
	proxyReq, err := http.NewRequest(r.Method, managerURL, r.Body)
	if err != nil {
		ns.logger.Error("Failed to create proxy request", "", "", "Proxy", err)
		http.Error(w, "Proxy error", http.StatusInternalServerError)
		return
	}

	// 复制请求头
	for key, values := range r.Header {
		for _, value := range values {
			proxyReq.Header.Add(key, value)
		}
	}

	// 添加CORS头
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With")

	// 处理OPTIONS请求
	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}

	// 执行代理请求
	client := &http.Client{
		Timeout: 30 * time.Second,
	}
	proxyResp, err := client.Do(proxyReq)
	if err != nil {
		ns.logger.Error(fmt.Sprintf("Proxy request failed: %v", err), "", "", "Proxy", nil)
		http.Error(w, "Backend unavailable", http.StatusBadGateway)
		return
	}
	defer proxyResp.Body.Close()

	// 复制响应头
	for key, values := range proxyResp.Header {
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}

	// 设置响应状态码
	w.WriteHeader(proxyResp.StatusCode)

	// 复制响应体
	_, err = io.Copy(w, proxyResp.Body)
	if err != nil {
		ns.logger.Error(fmt.Sprintf("Failed to copy proxy response: %v", err), "", "", "Proxy", nil)
	}
}

// flushRemainingTraffic 上报剩余流量
func (ns *NodeServer) flushRemainingTraffic() error {
	connections := ns.sessionManager.GetAllSessions()
	totalUpload := atomic.LoadInt64(&ns.totalUpload)
	totalDownload := atomic.LoadInt64(&ns.totalDownload)
	periodEnd := time.Now()

	return ns.managerClient.ReportTraffic(connections, totalUpload, totalDownload, ns.periodStart, periodEnd)
}

// Run 运行服务器并等待信号
func (ns *NodeServer) Run() error {
	errChan := make(chan error, 1)

	go func() {
		errChan <- ns.Start()
	}()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errChan:
		ns.Shutdown()
		return err
	case <-sigChan:
		return ns.Shutdown()
	}
}
