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

	if err := connManager.Connect(toConnectionNode(selectedNode)); err != nil {
		return fmt.Errorf("Failed to connect to node: %w", err)
	}

	fmt.Println("Connection successful, getting WebSocket connection...")

	ws := connManager.GetConnection()
	if ws == nil {
		return errors.New("ERROR: WebSocket connection is nil!")
	}
	fmt.Println("WebSocket connection obtained successfully")

	// Token 自动刷新覆盖整段会话。
	tokenRefreshStop := apiClient.StartTokenRefresh()
	defer close(tokenRefreshStop)

	fmt.Println("Creating WebSocket wrapper...")
	wsConn := tunnel.NewWebSocketConn(ws)
	fmt.Println("WebSocket wrapper created")

	wsConn.StartObfuscation()
	// defer 后进先出：先停混淆循环，再关闭连接。
	defer wsConn.Close()
	defer wsConn.StopObfuscation()

	fmt.Println("Establishing mux session...")
	muxSession, err := mux.NewClientSession(wsConn)
	if err != nil {
		// 无法建立 mux 会话时降级为直连模式。
		fmt.Printf("Mux session failed: %v, using direct WebSocket connection\n", err)
		return runDirectMode(cfg, wsConn)
	}
	defer muxSession.Close()

	fmt.Println("Mux session established!")

	stopWatcher, sessionClosed := watchSession(muxSession)
	defer stopWatcher()

	return runMuxMode(cfg, muxSession, sessionClosed)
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

// runMuxMode 是正常的数据面路径：每条入站连接通过 mux 会话开启独立流。
func runMuxMode(cfg *config.Config, muxSession *mux.MuxSession, sessionClosed <-chan struct{}) error {
	forward := func(_, _ string) (net.Conn, error) {
		if muxSession.IsClosed() {
			fmt.Println("[ERROR] Mux session is closed, cannot open stream")
			return nil, errors.New("mux session is closed")
		}

		stream, err := muxSession.OpenStream()
		if err != nil {
			fmt.Printf("[ERROR] Failed to open stream: %v\n", err)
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
	return waitForSignalOrSessionClose(sessionClosed)
}

// watchSession 监控 mux 会话状态，一旦关闭立即提示。
// 返回的 stop 用于在正常退出时结束监控，避免 goroutine 泄漏。
func watchSession(session *mux.MuxSession) (stop func(), sessionClosed <-chan struct{}) {
	done := make(chan struct{})
	closed := make(chan struct{})

	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if session.IsClosed() {
					fmt.Println("[ERROR] Mux session is closed! Connection may be lost.")
					close(closed)
					return
				}
			}
		}
	}()

	var once sync.Once
	return func() { once.Do(func() { close(done) }) }, closed
}

func waitForSignalOrSessionClose(sessionClosed <-chan struct{}) error {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sigChan)

	select {
	case <-sigChan:
		return nil
	case <-sessionClosed:
		return errors.New("Mux session closed unexpectedly")
	}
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
