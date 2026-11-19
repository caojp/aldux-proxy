package main

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"aldux-proxy/client/internal/config"
	"aldux-proxy/client/internal/connection"
	"aldux-proxy/client/internal/manager"
	"aldux-proxy/pkg/mux"
	"aldux-proxy/pkg/proxy"
	"aldux-proxy/pkg/tunnel"
)

// buildVersion 用于标识客户端构建版本，可通过 ldflags 设置
// 默认值包含固定标记，方便用户确认运行的二进制是否为最新编译
var buildVersion = "dev-20260710-mixed-proxy"

func main() {
	fmt.Printf("=== Aldux Proxy Client (build: %s) ===\n", buildVersion)

	// 错误信息本身已包含完整上下文，直接原样输出即可。
	if err := run(); err != nil {
		fmt.Printf("%v\n", err)
		os.Exit(1)
	}
}

// run 承载全部启动逻辑。清理动作统一用 defer 注册，避免每条退出路径各写一遍收尾代码。
func run() error {
	opts := parseOptions()

	cfg, err := loadConfig(opts)
	if err != nil {
		return err
	}

	apiClient := manager.NewAPIClient(cfg)
	if err := authenticate(apiClient, cfg, opts.token); err != nil {
		return err
	}

	printAccountSummary(cfg)

	selectedNode, err := selectNode(cfg, opts.nodeID)
	if err != nil {
		return err
	}
	fmt.Printf("\nSelected node: %s\n", selectedNode.Name)

	connManager := connection.NewConnectionManager(cfg.Token, cfg.TLSSkipVerify, cfg.CACertFile, cfg.PinCertFingerprints, cfg.RequirePin)
	defer connManager.Disconnect()

	connNode := toConnectionNode(selectedNode)
	if err := connManager.Connect(connNode); err != nil {
		return fmt.Errorf("Failed to connect to node: %w", err)
	}
	fmt.Println("Connection successful, getting WebSocket connection...")

	// Token 自动刷新覆盖整段会话（含之后的断线重连）。
	tokenRefreshStop := apiClient.StartTokenRefresh()
	defer close(tokenRefreshStop)

	fmt.Println("Establishing mux session...")
	first, err := newMuxSession(connManager)
	if err != nil {
		// 无法建立 mux 会话时降级为直连模式。
		fmt.Printf("Mux session failed: %v, using direct WebSocket connection\n", err)
		ws := connManager.GetConnection()
		if ws == nil {
			return errors.New("ERROR: WebSocket connection is nil!")
		}
		wsConn := tunnel.NewWebSocketConn(ws)
		wsConn.StartObfuscation()
		// defer 后进先出：先停混淆循环，再关闭连接。
		defer wsConn.Close()
		defer wsConn.StopObfuscation()
		return runDirectMode(cfg, wsConn)
	}
	defer first.cleanup()

	fmt.Println("Mux session established!")
	return runMuxMode(cfg, connManager, connNode, first)
}

// options 汇总全部命令行参数。
type options struct {
	configPath    string
	managerAddr   string
	socksAddr     string
	httpAddr      string
	username      string
	password      string
	token         string
	nodeID        string
	tlsSkipVerify bool
	caCertFile    string
}

func parseOptions() *options {
	opts := &options{}

	flag.StringVar(&opts.configPath, "config", "", "Path to configuration file")
	flag.StringVar(&opts.managerAddr, "manager", "http://localhost:8080", "Manager server address")
	flag.StringVar(&opts.socksAddr, "socks", ":1080", "SOCKS5 proxy address")
	flag.StringVar(&opts.httpAddr, "http", ":8080", "HTTP proxy address")
	flag.StringVar(&opts.username, "username", "", "Username")
	flag.StringVar(&opts.password, "password", "", "Password")
	flag.StringVar(&opts.token, "token", "", "JWT token (preferred, skips password login)")
	flag.StringVar(&opts.nodeID, "node", "", "Node ID to connect")
	flag.BoolVar(&opts.tlsSkipVerify, "tls-skip-verify", false, "Skip TLS certificate verification (INSECURE - for testing only)")
	flag.StringVar(&opts.caCertFile, "ca-cert", "", "Path to CA certificate file for self-signed certificates")

	// 保留该 flag 以兼容桌面后端，但两种代理现在始终同时启动。
	deprecatedProxyType := flag.String("proxy-type", "http", "Proxy type: http or socks5 (deprecated, both proxies are always started)")

	flag.Parse()
	_ = deprecatedProxyType

	// 优先从环境变量读取 token（desktop 后端通过此方式传递，避免命令行暴露）
	if opts.token == "" {
		opts.token = os.Getenv("ALDUX_PROXY_TOKEN")
	}
	return opts
}

// loadConfig 载入配置：显式配置文件优先，否则使用默认值 + 命令行覆盖。
func loadConfig(opts *options) (*config.Config, error) {
	var cfg *config.Config

	if opts.configPath != "" {
		loaded, err := config.LoadConfigFromFile(opts.configPath)
		if err != nil {
			return nil, fmt.Errorf("Failed to load config: %w", err)
		}
		cfg = loaded
		fmt.Printf("Loaded config from %s\n", opts.configPath)
	} else {
		cfg = config.DefaultConfig()
		cfg.ManagerAddress = opts.managerAddr
		cfg.SocksAddress = opts.socksAddr
		cfg.HTTPAddress = opts.httpAddr
		cfg.TLSSkipVerify = opts.tlsSkipVerify
		cfg.CACertFile = opts.caCertFile
	}

	// 命令行参数优先于配置文件。
	if opts.username != "" {
		cfg.Username = opts.username
	}
	if opts.password != "" {
		cfg.Password = opts.password
	}
	if opts.nodeID != "" {
		cfg.SelectedNodeID = opts.nodeID
	}
	return cfg, nil
}

// authenticate 用 token 或用户名密码完成登录。
func authenticate(apiClient *manager.APIClient, cfg *config.Config, token string) error {
	switch {
	case token != "":
		fmt.Println("Authenticating with token...")
		if err := apiClient.InitWithToken(token); err != nil {
			return fmt.Errorf("Token authentication failed: %w", err)
		}
		fmt.Println("Token authenticated!")

	case cfg.Username != "" && cfg.Password != "":
		fmt.Println("Logging in...")
		if err := apiClient.Login(cfg.Username, cfg.Password); err != nil {
			return fmt.Errorf("Login failed: %w", err)
		}
		fmt.Println("Login successful!")

	default:
		return errors.New("Please provide -token or username and password")
	}
	return nil
}

// printAccountSummary 打印用户信息与可选节点列表。
func printAccountSummary(cfg *config.Config) {
	if cfg.UserInfo != nil {
		fmt.Printf("\nWelcome, %s!\n", cfg.UserInfo.Username)
		fmt.Printf("Traffic: %d / %d bytes\n", cfg.UserInfo.TrafficUsed, cfg.UserInfo.TrafficTotal)
	}

	fmt.Println("\nAvailable nodes:")
	for i, node := range cfg.Nodes {
		fmt.Printf("  %d. [%s] %s (%s)\n", i+1, node.ID, node.Name, node.Location)
	}
}

// selectNode 按 ID 选择节点。
// 旧实现直接取 cfg.Nodes[selectedNodeIndex]：节点列表为空时越界 panic，
// 且 -node 指定了不存在的 ID 时会静默回退到第一个节点。
func selectNode(cfg *config.Config, nodeID string) (*config.NodeInfo, error) {
	if len(cfg.Nodes) == 0 {
		return nil, errors.New("No nodes available from manager")
	}

	if nodeID == "" {
		return cfg.Nodes[0], nil
	}

	for _, node := range cfg.Nodes {
		if node.ID == nodeID {
			return node, nil
		}
	}
	return nil, fmt.Errorf("Node %q not found among %d available node(s)", nodeID, len(cfg.Nodes))
}

// toConnectionNode 把配置层节点转换为连接层节点。
func toConnectionNode(node *config.NodeInfo) *connection.NodeInfo {
	return &connection.NodeInfo{
		ID:       node.ID,
		Name:     node.Name,
		Address:  node.Address,
		Port:     node.Port,
		Location: node.Location,
		WSPath:   node.WSPath,
	}
}

// runDirectMode 是 mux 会话建立失败时的降级路径：所有入站连接共享同一条 WebSocket。
// 并发连接会互相干扰，因此只在降级场景使用。
func runDirectMode(cfg *config.Config, wsConn *tunnel.WebSocketConn) error {
	forward := func(_, _ string) (net.Conn, error) {
		return wsConn, nil
	}

	servers, err := startProxies(cfg, forward, true)
	if err != nil {
		return err
	}
	defer closeProxies(servers)

	fmt.Println("\nConnected successfully (fallback mode)!")
	fmt.Println("\nPress Ctrl+C to exit")
	waitForSignal()
	return nil
}

// tunnelSession 是一次已建立的 WebSocket + mux 会话，以及配套的清理动作。
// 断线重连时整个对象会被替换，但本地代理监听端口保持不变。
type tunnelSession struct {
	mux     *mux.MuxSession
	wsConn  *tunnel.WebSocketConn
	cleanup func()
}

// newMuxSession 在当前 WebSocket 上叠加混淆层并建立 mux 会话。
func newMuxSession(cm *connection.ConnectionManager) (*tunnelSession, error) {
	ws := cm.GetConnection()
	if ws == nil {
		return nil, errors.New("WebSocket connection is nil")
	}

	wsConn := tunnel.NewWebSocketConn(ws)
	wsConn.StartObfuscation()

	session, err := mux.NewClientSession(wsConn)
	if err != nil {
		wsConn.StopObfuscation()
		_ = wsConn.Close()
		return nil, err
	}

	return &tunnelSession{
		mux:    session,
		wsConn: wsConn,
		cleanup: func() {
			_ = session.Close()
			_ = wsConn.Close()
			wsConn.StopObfuscation()
			cm.Disconnect()
		},
	}, nil
}

// reconnectTunnel 重建底层 WebSocket 与 mux 会话。
func reconnectTunnel(cm *connection.ConnectionManager, node *connection.NodeInfo) (*tunnelSession, error) {
	cm.Disconnect()
	if err := cm.Connect(node); err != nil {
		return nil, fmt.Errorf("connect to node: %w", err)
	}
	return newMuxSession(cm)
}

// sessionHolder 让代理转发函数始终拿到"当前有效"的 mux 会话。
// 重连成功后原子替换，已在传输中的连接继续用旧会话（它们本来就已经断了）。
type sessionHolder struct {
	mu      sync.RWMutex
	session *mux.MuxSession
}

func (h *sessionHolder) set(s *mux.MuxSession) {
	h.mu.Lock()
	h.session = s
	h.mu.Unlock()
}

func (h *sessionHolder) get() *mux.MuxSession {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.session
}

// runMuxMode 是正常的数据面路径：每条入站连接通过 mux 会话开启独立流。
//
// 关键点：本地代理端口只启动一次，隧道断开后进程不退出，而是在进程内重连并
// 替换当前的 mux 会话。这样系统代理始终指向一个仍在监听的本地端口，
// 用户不会因为运营商 NAT 的一次 TCP RST 就被判定为"掉线"。
func runMuxMode(cfg *config.Config, cm *connection.ConnectionManager, node *connection.NodeInfo, first *tunnelSession) error {
	holder := &sessionHolder{}
	holder.set(first.mux)
	defer holder.set(nil)

	forward := func(_, _ string) (net.Conn, error) {
		session := holder.get()
		if session == nil || session.IsClosed() {
			return nil, errors.New("tunnel reconnecting")
		}
		stream, err := session.OpenStream()
		if err != nil {
			return nil, fmt.Errorf("failed to open stream: %w", err)
		}
		return stream, nil
	}

	// 单个端口启动失败不致命：另一个代理仍可服务。
	servers, err := startProxies(cfg, forward, false)
	if err != nil {
		return err
	}
	defer closeProxies(servers)

	fmt.Println("\nConnected successfully!")
	fmt.Println("\nPress Ctrl+C to exit")

	shutdown := make(chan struct{})
	go func() {
		waitForSignal()
		close(shutdown)
	}()

	current := first
	backoff := time.Second

	for {
		select {
		case <-shutdown:
			return nil
		case <-waitSessionClosed(current.mux):
		}

		fmt.Println("[WARN] 隧道连接已断开，本地代理端口保持监听，开始自动重连...")
		holder.set(nil)
		current.cleanup()

		// 进程内重连：失败按 1s → 2s → 4s … 退避重试，最长 30s 一次，直到成功或用户退出。
		for {
			select {
			case <-shutdown:
				return nil
			default:
			}

			next, err := reconnectTunnel(cm, node)
			if err == nil {
				holder.set(next.mux)
				current = next
				backoff = time.Second
				fmt.Println("[INFO] 隧道已恢复，本地代理端口无需重启")
				break
			}

			fmt.Printf("[WARN] 隧道重连失败: %v（%s 后重试）\n", err, backoff)
			select {
			case <-shutdown:
				return nil
			case <-time.After(backoff):
			}
			if backoff < 30*time.Second {
				backoff *= 2
			}
		}
	}
}

// waitSessionClosed 在 mux 会话关闭时关闭返回的 channel。
// 只负责发出一次信号：会话本身不可复用，重连后会创建新的 MuxSession。
func waitSessionClosed(session *mux.MuxSession) <-chan struct{} {
	closed := make(chan struct{})

	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()

		for range ticker.C {
			if session.IsClosed() {
				close(closed)
				return
			}
		}
	}()

	return closed
}

// connHandler 抽象“按连接处理”的代理实现，使 MixedProxy 与 HTTPProxy
// 可以共用同一套监听与关闭代码。
type connHandler interface {
	Handle(net.Conn)
}

// forwardFunc 与 pkg/proxy 的转发函数签名一致（类型别名，可直接传递）。
type forwardFunc = func(network, addr string) (net.Conn, error)

// proxyFactory 按监听地址与转发函数构造代理实现。
type proxyFactory func(listenAddr string, forward forwardFunc) connHandler

func newMixedProxy(listenAddr string, forward forwardFunc) connHandler {
	return proxy.NewMixedProxy(listenAddr, forward)
}

func newHTTPProxy(listenAddr string, forward forwardFunc) connHandler {
	return proxy.NewHTTPProxy(listenAddr, forward)
}

// proxyServer 绑定一个监听端口，并为每条入站连接创建独立的代理处理器。
type proxyServer struct {
	addr     string
	listener net.Listener
	factory  proxyFactory
	forward  forwardFunc
}

func startProxyServer(label, addr string, factory proxyFactory, forward forwardFunc) (*proxyServer, error) {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("%s on %s failed: %w", label, addr, err)
	}

	ps := &proxyServer{addr: addr, listener: listener, factory: factory, forward: forward}
	fmt.Printf("%s listening on %s\n", label, addr)

	go ps.serve()
	return ps, nil
}

func (ps *proxyServer) serve() {
	for {
		conn, err := ps.listener.Accept()
		if err != nil {
			return // 监听器已关闭
		}
		// 每条连接使用独立的处理器实例，与旧实现一致。
		go ps.factory(ps.addr, ps.forward).Handle(conn)
	}
}

func (ps *proxyServer) Close() {
	if ps != nil && ps.listener != nil {
		_ = ps.listener.Close()
	}
}

// startProxies 启动混合代理（SOCKS5+HTTP）与纯 HTTP 代理。
//
// strict 为 true 时任一端口失败即整体失败（降级路径没有备选方案）；
// 为 false 时仅告警，只要还有一个端口可用就继续。
func startProxies(cfg *config.Config, forward forwardFunc, strict bool) ([]*proxyServer, error) {
	specs := []struct {
		label   string
		addr    string
		factory proxyFactory
	}{
		{"Mixed proxy (SOCKS5+HTTP)", cfg.SocksAddress, newMixedProxy},
		{"HTTP proxy", cfg.HTTPAddress, newHTTPProxy},
	}

	var (
		servers []*proxyServer
		lastErr error
	)

	for _, spec := range specs {
		ps, err := startProxyServer(spec.label, spec.addr, spec.factory, forward)
		if err != nil {
			if strict {
				closeProxies(servers)
				return nil, err
			}
			fmt.Printf("Warning: %v (continuing with the remaining proxy)\n", err)
			lastErr = err
			continue
		}
		servers = append(servers, ps)
	}

	if len(servers) == 0 {
		return nil, fmt.Errorf("Both proxies failed to start, exiting: %w", lastErr)
	}
	return servers, nil
}

func closeProxies(servers []*proxyServer) {
	for _, ps := range servers {
		ps.Close()
	}
}

// waitForSignal 阻塞直到收到 SIGINT / SIGTERM。
func waitForSignal() {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan
}
