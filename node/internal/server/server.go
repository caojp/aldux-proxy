package server

import (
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

	"aldux-proxy/node/internal/config"
	"aldux-proxy/node/internal/logger"
	"aldux-proxy/node/internal/manager"
	"aldux-proxy/node/internal/proxy"
	"aldux-proxy/node/internal/session"

	"github.com/gorilla/websocket"
)

// 日志模块名集中声明，避免各处手写字符串导致同一模块出现多种拼写。
const (
	moduleNode      = "NodeServer"
	moduleWebSocket = "WebSocket"
	moduleHeartbeat = "Heartbeat"
	moduleTraffic   = "Traffic"
	moduleSession   = "Session"
	moduleKick      = "KickUser"
	moduleProxy     = "Proxy"
)

// 服务器超时与周期参数。
//
// 注意：WebSocket 路径不能用 http.Server 的 ReadTimeout / WriteTimeout。
// Go 的 net/http 把这两个超时算在整个连接生命周期上（从读请求头到写完响应），
// 对 WebSocket 而言 WriteTimeout 一到就把底层 TCP 连接杀掉，
// 表现为客户端突然收到 close 1006 (abnormal closure): unexpected EOF。
// 因此对承载 WebSocket 的 HTTP 服务器，这两个值必须为 0（不限超时），
// 连接活性交给 WebSocket 层的 ping/pong + smux keepalive 保障。
const (
	httpReadTimeout  = 0 // WebSocket 连接不设读超时
	httpWriteTimeout = 0 // WebSocket 连接不设写超时（否则会杀掉长连接）
	httpIdleTimeout  = 0 // WebSocket 连接不设空闲超时

	shutdownTimeout = 30 * time.Second

	// Manager 的 HTTP API 超时（handleManagerProxy 使用）
	// Manager 反代超时：反馈附件上传可达 20MB，移动网络下需要更长等待时间。
	managerProxyTimeout = 5 * time.Minute

	sessionCleanupInterval = 5 * time.Minute
	sessionIdleTimeout     = 30 * time.Minute

	logBufferSize = 1000

	// WebSocket ping/pong 超时：服务端每 20s 发 ping，客户端 90s 内未回 pong 才判定连接已死。
	//
	// 原来是 15s / 30s，对移动网络过于激进：4G/5G 小区切换、运营商 NAT 短暂挂起时，
	// 客户端可能在 30s 内一个 pong 都发不出去（发送缓冲区被上行数据占满，
	// WriteControl 排队等写锁），服务端就判定"连接已死"并拆掉整个 mux 会话，
	// 连带把几十条已建立的 relay 一起打断——日志里就是成片的
	// "read tcp ...: i/o timeout" + "broken pipe"。
	// 放宽到 90s 后，短暂链路停顿可以自愈；真正的死连接由客户端健康探测兜底。
	wsPingInterval = 20 * time.Second
	wsPongTimeout  = 90 * time.Second
)

// Manager 地址端口约定：配置里给的是 gRPC 端口，透传认证请求时要换成 HTTP 端口。
const (
	managerDefaultAPIBase = "http://localhost:8090"
	managerGRPCPort       = ":50051"
	managerHTTPPort       = ":8090"
)

// managerProxyPrefixes 需要透传到 Manager HTTP API 的路径前缀。
var managerProxyPrefixes = []string{"/api/v1/auth/", "/api/v1/user/", "/api/v1/captcha/", "/api/v1/app/", "/api/v1/feedback", "/api/v1/feedback/"}

// NodeServer 节点服务器
type NodeServer struct {
	config         *config.Config
	managerClient  *manager.ManagerClient
	sessionManager *session.SessionManager
	logger         *logger.NodeLogger
	log            *logger.ScopedLogger // 模块名为 moduleNode
	proxyHandler   *proxy.ProxyHandler

	// managerHTTP 复用同一个客户端，以保留 TCP 连接池；
	// 此前每次请求都新建 http.Client，既无法复用连接也无法复用 TLS 会话。
	managerHTTP *http.Client

	totalUpload   int64
	totalDownload int64
	// reportMu 串行化流量上报：周期上报与关闭前的补报可能并发触发，
	// 而 periodStart 是普通字段，不加锁会产生数据竞争。
	reportMu sync.Mutex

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

	// managerHTTP 根据 ManagerHTTPTLS 决定是否走 HTTPS。
	// 当 Manager 的 HTTP API (8090) 套了 TLS（反代/证书）时：
	//   - ManagerHTTPTLS=false → 明文 HTTP，会被 Manager TLS 层以 "Client sent an HTTP request to an HTTPS server" 拒绝
	//   - ManagerHTTPTLS=true  → HTTPS，需跳过证书验证（Manager 用自签证书）
	var managerHTTPClient *http.Client
	if cfg.ManagerHTTPTLS {
		managerHTTPClient = &http.Client{
			Timeout: managerProxyTimeout,
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
			},
		}
	} else {
		managerHTTPClient = &http.Client{Timeout: managerProxyTimeout}
	}

	ns := &NodeServer{
		config:         cfg,
		managerClient:  managerClient,
		sessionManager: sessionManager,
		connections:    make(map[*websocket.Conn]*ConnectionContext),
		periodStart:    time.Now(),
		shutdownCh:     make(chan struct{}),
		managerHTTP:    managerHTTPClient,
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
		logBufferSize,
	)
	ns.log = ns.logger.Module(moduleNode)

	ns.proxyHandler = proxy.NewProxyHandler(
		sessionManager,
		&ns.totalUpload,
		&ns.totalDownload,
		ns.logger.Module(moduleProxy),
	)

	return ns, nil
}

// checkOrigin 检查Origin头
func (ns *NodeServer) checkOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")

	// 没有配置白名单（开发模式），或请求不带 Origin 头（直接访问）时一律放行
	if len(ns.config.AllowedOrigins) == 0 || origin == "" {
		return true
	}

	for _, allowed := range ns.config.AllowedOrigins {
		if strings.EqualFold(allowed, "*") || strings.EqualFold(allowed, origin) {
			return true
		}
	}

	ns.log.Module(moduleWebSocket).Warn("Rejected WebSocket connection from invalid origin: " + origin)
	return false
}

// Start 启动节点服务器
func (ns *NodeServer) Start() error {
	// 连接到Manager
	if err := ns.managerClient.Connect(); err != nil {
		return fmt.Errorf("failed to connect to manager: %w", err)
	}
	defer ns.managerClient.Close()

	ns.log.Info("Connecting to Manager...")

	// 注册节点
	if _, err := ns.managerClient.Register(); err != nil {
		return fmt.Errorf("failed to register node: %w", err)
	}
	ns.log.Info("Node registered successfully")

	// 启动后台任务
	go ns.startHeartbeatLoop()
	go ns.startTrafficReportLoop()
	go ns.startSessionCleanupLoop()
	ns.logger.StartReportLoop()

	// 启动WebSocket服务器
	return ns.startWebSocketServer()
}

// startWebSocketServer 组装并启动 HTTP(S) 服务器
func (ns *NodeServer) startWebSocketServer() error {
	handler := ns.buildRouter()

	tlsConfig, err := ns.loadTLSConfig()
	if err != nil {
		// 证书缺失或损坏时降级为 HTTP，保持原有行为
		ns.log.Warn("Failed to load TLS certificate, using HTTP")
		ns.log.Warn(fmt.Sprintf("Error: %v", err))
		ns.log.Info(fmt.Sprintf("Starting HTTP server on %s", ns.config.ListenAddress))

		ns.httpServer = ns.newHTTPServer(handler, nil)
		return ns.httpServer.ListenAndServe()
	}

	ns.log.Info(fmt.Sprintf("Starting WebSocket server on %s%s", ns.config.ListenAddress, ns.config.WebSocketPath))

	ns.httpServer = ns.newHTTPServer(handler, tlsConfig)
	return ns.httpServer.ListenAndServeTLS("", "")
}

// buildRouter 注册全部 HTTP 路由
func (ns *NodeServer) buildRouter() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc(ns.config.WebSocketPath, ns.handleWebSocket)
	mux.HandleFunc("/health", ns.handleHealthCheck)

	// 认证相关接口透传到 Manager 的 HTTP API
	for _, prefix := range managerProxyPrefixes {
		mux.HandleFunc(prefix, ns.handleManagerProxy)
	}

	return mux
}

// newHTTPServer 用统一的超时参数构造 http.Server
func (ns *NodeServer) newHTTPServer(handler http.Handler, tlsConfig *tls.Config) *http.Server {
	return &http.Server{
		Addr:         ns.config.ListenAddress,
		Handler:      handler,
		TLSConfig:    tlsConfig,
		ReadTimeout:  httpReadTimeout,
		WriteTimeout: httpWriteTimeout,
		IdleTimeout:  httpIdleTimeout,
	}
}

// loadTLSConfig 加载 TLS 证书并构造 tls.Config
func (ns *NodeServer) loadTLSConfig() (*tls.Config, error) {
	certFile, keyFile := resolveCertPaths()

	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, err
	}

	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
		CipherSuites: []uint16{
			tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,
			tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
			tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
			tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
			tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305,
			tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305,
		},
	}, nil
}

// resolveCertPaths 返回实际存在的证书路径：优先相对源码目录的 ../..，
// 不存在时回退到工作目录下的 certs/。
func resolveCertPaths() (certFile, keyFile string) {
	certFile, keyFile = "../../certs/server.crt", "../../certs/server.key"
	if _, err := os.Stat(certFile); os.IsNotExist(err) {
		certFile, keyFile = "certs/server.crt", "certs/server.key"
	}
	return certFile, keyFile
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
	log := ns.log.Module(moduleWebSocket)

	// 从查询参数获取Token
	token := r.URL.Query().Get("token")
	if token == "" {
		log.Warn("No token provided")
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	clientIP := getClientIP(r)

	// 验证Token
	valid, username, _, err := ns.managerClient.VerifyToken(token, clientIP)
	if err != nil || !valid {
		log.Warn(fmt.Sprintf("Token verification failed: %v", err))
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// 全局连接数上限（P2 改造：ACL/限流口径对齐——node 本地连接数限制双保险）
	ns.connMu.RLock()
	activeConns := len(ns.connections)
	ns.connMu.RUnlock()
	if activeConns >= int(ns.config.MaxConnections) {
		log.Warn(fmt.Sprintf("Connection rejected: max connections reached (%d)", activeConns))
		http.Error(w, "Server busy: max connections reached", http.StatusTooManyRequests)
		return
	}

	// 检查用户状态
	enabled, expired, trafficExceeded, _, _, _, message := ns.managerClient.CheckUserStatus(username)
	if !enabled || expired || trafficExceeded {
		log.ForUser(username, "").Warn(fmt.Sprintf("User connection rejected: %s", message))
		http.Error(w, message, http.StatusForbidden)
		return
	}

	// 升级WebSocket连接
	conn, err := ns.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.ForUser(username, "").Error("WebSocket upgrade failed", err)
		return
	}

	// 设置 WebSocket 心跳：服务端定期发 ping，客户端不回 pong 则判死。
	// 这是连接活性的最终保障——http.Server 的超时已设为 0，
	// 没有 ping/pong 就无法检测半开连接（TCP 已断但 OS 未通知）。
	conn.SetPingHandler(func(appData string) error {
		return conn.WriteControl(websocket.PongMessage, []byte(appData), time.Now().Add(10*time.Second))
	})
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(wsPongTimeout))
		return nil
	})
	// 初始读截止时间：在收到第一条消息前也保留一个上限，防止握手后客户端不发数据的空占位
	conn.SetReadDeadline(time.Now().Add(wsPongTimeout))

	// 启动服务端 ping 循环
	go ns.startWSPing(conn)

	// 生成连接ID
	connectionID := fmt.Sprintf("conn-%d", time.Now().UnixNano())
	userLog := log.ForUser(username, connectionID)

	// 添加会话
	if err := ns.sessionManager.AddSession(username, connectionID, clientIP); err != nil {
		userLog.Error(fmt.Sprintf("Failed to add session: %v", err), err)
		conn.Close()
		return
	}

	userLog.Info(fmt.Sprintf("User connected: %s from %s", username, clientIP))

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
	log := ns.log.Module(moduleWebSocket).ForUser(ctx.Username, ctx.ConnectionID)

	defer func() {
		conn.Close()
		ns.connMu.Lock()
		delete(ns.connections, conn)
		ns.connMu.Unlock()
		ns.sessionManager.RemoveSession(ctx.ConnectionID)
		log.Info("User disconnected")
	}()

	// 使用代理处理器处理连接
	ns.proxyHandler.HandleWebSocket(conn, ctx.Username, ctx.ConnectionID)
}

// every 按 interval 周期执行 fn，直到服务器开始关闭。
//
// 三个后台循环此前各自维护一份 ticker + for range 骨架，且都不会随关闭退出。
func (ns *NodeServer) every(interval time.Duration, fn func()) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			fn()
		case <-ns.shutdownCh:
			return
		}
	}
}

// startHeartbeatLoop 启动心跳循环
func (ns *NodeServer) startHeartbeatLoop() {
	log := ns.log.Module(moduleHeartbeat)

	ns.every(time.Duration(ns.config.HeartbeatInterval)*time.Second, func() {
		stats := &config.NodeStats{
			ActiveConnections: ns.sessionManager.GetActiveCount(),
		}

		if err := ns.managerClient.SendHeartbeat(stats); err != nil {
			log.Warn(fmt.Sprintf("Heartbeat failed: %v", err))
		}

		// 周期复核用户状态：Manager 主判定为权威，node 本地执行断开（P2 改造）
		ns.reviewUserStatus(log)
	})
}

// reviewUserStatus 遍历当前连接的用户，向 Manager 复核状态，
// 发现停用/过期/配额超额时立即断开其全部连接。
func (ns *NodeServer) reviewUserStatus(log *logger.ScopedLogger) {
	ns.connMu.RLock()
	usernames := make(map[string]struct{}, len(ns.connections))
	for _, ctx := range ns.connections {
		usernames[ctx.Username] = struct{}{}
	}
	ns.connMu.RUnlock()

	for username := range usernames {
		enabled, expired, trafficExceeded, _, _, _, message := ns.managerClient.CheckUserStatus(username)
		if enabled && !expired && !trafficExceeded {
			continue
		}
		reason := message
		if reason == "" {
			switch {
			case !enabled:
				reason = "account disabled"
			case expired:
				reason = "account expired"
			case trafficExceeded:
				reason = "traffic quota exceeded"
			}
		}
		ns.disconnectUser(username, reason)
	}
}

// disconnectUser 断开指定用户的所有连接，触发 handleConnection 的清理流程。
func (ns *NodeServer) disconnectUser(username, reason string) {
	ns.connMu.Lock()
	defer ns.connMu.Unlock()

	var closed int
	for conn, ctx := range ns.connections {
		if ctx.Username != username {
			continue
		}
		_ = conn.Close()
		closed++
	}
	if closed > 0 {
		ns.log.Module(moduleSession).ForUser(username, "").
			Warn(fmt.Sprintf("Disconnected %d connection(s): %s", closed, reason))
	}
}

// startTrafficReportLoop 启动流量上报循环
func (ns *NodeServer) startTrafficReportLoop() {
	log := ns.log.Module(moduleTraffic)

	ns.every(time.Duration(ns.config.TrafficReportInterval)*time.Second, func() {
		if err := ns.reportTraffic(); err != nil {
			log.Warn(fmt.Sprintf("Traffic report failed: %v", err))
		}
	})
}

// startSessionCleanupLoop 启动会话清理循环
func (ns *NodeServer) startSessionCleanupLoop() {
	log := ns.log.Module(moduleSession)

	ns.every(sessionCleanupInterval, func() {
		if cleaned := ns.sessionManager.CleanupInactiveSessions(sessionIdleTimeout); cleaned > 0 {
			log.Info(fmt.Sprintf("Cleaned %d inactive sessions", cleaned))
		}
	})
}

// startWSPing 每隔 wsPingInterval 向客户端发一个 WebSocket ping。
// ping/pong 是检测半开连接的唯一可靠手段：TCP 层在 NAT 超时或
// 网络切换后可能不通知应用层，只有 ping 不被 pong 才能发现。
func (ns *NodeServer) startWSPing(conn *websocket.Conn) {
	ticker := time.NewTicker(wsPingInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ns.shutdownCh:
			return
		case <-ticker.C:
			// WriteControl 不走 upgrader 的写锁，可安全并发调用
			if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(10*time.Second)); err != nil {
				return
			}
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

	ns.log.Module(moduleKick).ForUser(username, "").Info(
		fmt.Sprintf("User kicked: %s, reason: %s, connections: %d", username, reason, len(connectionIDs)))

	return int64(len(connectionIDs))
}

// getClientIP 获取客户端IP
func getClientIP(r *http.Request) string {
	// 检查X-Forwarded-For头
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		// 可能是 "client, proxy1, proxy2"，取最左侧的原始客户端地址
		first, _, _ := strings.Cut(xff, ",")
		return strings.TrimSpace(first)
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

	ns.log.Info("Initiating graceful shutdown...")

	// 关闭所有活跃的WebSocket连接
	ns.closeAllConnections()

	// 关闭HTTP服务器
	if ns.httpServer != nil {
		ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := ns.httpServer.Shutdown(ctx); err != nil {
			ns.log.Warn(fmt.Sprintf("HTTP server shutdown error: %v", err))
		}
	}

	// 上报剩余流量
	if err := ns.reportTraffic(); err != nil {
		ns.log.Warn(fmt.Sprintf("Failed to flush remaining traffic: %v", err))
	}

	// 刷新日志
	ns.logger.Flush()

	// 关闭Manager客户端
	ns.managerClient.Close()

	ns.log.Info("Graceful shutdown completed")
	return nil
}

// closeAllConnections 关闭并清空所有活跃的 WebSocket 连接
func (ns *NodeServer) closeAllConnections() {
	ns.connMu.Lock()
	defer ns.connMu.Unlock()

	for conn := range ns.connections {
		conn.Close()
	}
	ns.connections = make(map[*websocket.Conn]*ConnectionContext)
}

// handleManagerProxy 代理请求到Manager
func (ns *NodeServer) handleManagerProxy(w http.ResponseWriter, r *http.Request) {
	// 浏览器 CORS 预检无需转发到后端
	if r.Method == http.MethodOptions {
		writeCORSPreflight(w)
		return
	}

	log := ns.log.Module(moduleProxy)

	// 创建新请求（保留查询参数，例如反馈列表的分页参数）
	targetURL := ns.managerAPIURL(r.URL.Path)
	if r.URL.RawQuery != "" {
		targetURL += "?" + r.URL.RawQuery
	}
	proxyReq, err := http.NewRequest(r.Method, targetURL, r.Body)
	if err != nil {
		log.Error("Failed to create proxy request", err)
		http.Error(w, "Proxy error", http.StatusInternalServerError)
		return
	}
	copyHeader(proxyReq.Header, r.Header)

	// 执行代理请求
	proxyResp, err := ns.managerHTTP.Do(proxyReq)
	if err != nil {
		log.Error(fmt.Sprintf("Proxy request failed: %v", err), nil)
		http.Error(w, "Backend unavailable", http.StatusBadGateway)
		return
	}
	defer proxyResp.Body.Close()

	copyHeader(w.Header(), proxyResp.Header)
	w.WriteHeader(proxyResp.StatusCode)

	// 复制响应体
	if _, err := io.Copy(w, proxyResp.Body); err != nil {
		log.Error(fmt.Sprintf("Failed to copy proxy response: %v", err), nil)
	}
}

// managerAPIURL 把 Manager 的 gRPC 地址换算成 HTTP API 地址并拼接请求路径。
// 根据 ManagerHTTPTLS 决定 scheme：明文 http:// 或加密 https://。
func (ns *NodeServer) managerAPIURL(path string) string {
	scheme := "http"
	if ns.config.ManagerHTTPTLS {
		scheme = "https"
	}

	if ns.config.ManagerAddress == "" {
		if ns.config.ManagerHTTPTLS {
			return "https://localhost:8090" + path
		}
		return managerDefaultAPIBase + path
	}

	// Manager 的 HTTP API 监听 8090，而配置里填的是 gRPC 端口 50051
	return scheme + "://" + strings.Replace(ns.config.ManagerAddress, managerGRPCPort, managerHTTPPort, 1) + path
}

// copyHeader 逐项复制 HTTP 头
func copyHeader(dst, src http.Header) {
	for key, values := range src {
		for _, value := range values {
			dst.Add(key, value)
		}
	}
}

// writeCORSPreflight 回应浏览器 CORS 预检请求
func writeCORSPreflight(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With")
	w.WriteHeader(http.StatusOK)
}

// reportTraffic 上报本周期流量并重置周期计数。
//
// 周期上报与关闭前的补报共用此实现：关闭时重置计数已无意义，行为等价。
// 两次上报可能并发发生，故整体串行化。
func (ns *NodeServer) reportTraffic() error {
	ns.reportMu.Lock()
	defer ns.reportMu.Unlock()

	connections := ns.sessionManager.GetAllSessions()
	totalUpload := atomic.LoadInt64(&ns.totalUpload)
	totalDownload := atomic.LoadInt64(&ns.totalDownload)
	periodEnd := time.Now()

	err := ns.managerClient.ReportTraffic(connections, totalUpload, totalDownload, ns.periodStart, periodEnd)

	if err == nil {
		// 上报成功：会话流量清零，使下次上报为周期增量（与 manager 累加语义对齐）
		ns.sessionManager.ResetAllTraffic()
	}

	ns.periodStart = periodEnd
	atomic.StoreInt64(&ns.totalUpload, 0)
	atomic.StoreInt64(&ns.totalDownload, 0)

	return err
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
