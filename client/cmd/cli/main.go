package main

import (
	"aldux-proxy/client/internal/config"
	"aldux-proxy/client/internal/connection"
	"aldux-proxy/client/internal/manager"
	"aldux-proxy/pkg/mux"
	"aldux-proxy/pkg/proxy"
	"aldux-proxy/pkg/tunnel"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// buildVersion 用于标识客户端构建版本，可通过 ldflags 设置
// 默认值包含固定标记，方便用户确认运行的二进制是否为最新编译
var buildVersion = "dev-20260710-mixed-proxy"

func main() {
	fmt.Printf("=== Aldux Proxy Client (build: %s) ===\n", buildVersion)
	configPath := flag.String("config", "", "Path to configuration file")
	managerAddr := flag.String("manager", "http://localhost:8080", "Manager server address")
	socksAddr := flag.String("socks", ":1080", "SOCKS5 proxy address")
	httpAddr := flag.String("http", ":8080", "HTTP proxy address")
	proxyType := flag.String("proxy-type", "http", "Proxy type: http or socks5 (deprecated, both proxies are always started)")
	_ = proxyType // 保留 flag 兼容桌面后端，但现在同时启动两种代理
	username := flag.String("username", "", "Username")
	password := flag.String("password", "", "Password")
	token := flag.String("token", "", "JWT token (preferred, skips password login)")
	nodeID := flag.String("node", "", "Node ID to connect")
	tlsSkipVerify := flag.Bool("tls-skip-verify", false, "Skip TLS certificate verification (INSECURE - for testing only)")
	caCertFile := flag.String("ca-cert", "", "Path to CA certificate file for self-signed certificates")

	flag.Parse()

	// 优先从环境变量读取 token（desktop 后端通过此方式传递，避免命令行暴露）
	if *token == "" {
		if envToken := os.Getenv("ALDUX_PROXY_TOKEN"); envToken != "" {
			*token = envToken
		}
	}

	var cfg *config.Config
	var err error

	if *configPath != "" {
		cfg, err = config.LoadConfigFromFile(*configPath)
		if err != nil {
			fmt.Printf("Failed to load config: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Loaded config from %s\n", *configPath)
	} else {
		// 默认配置 + 命令行参数覆盖
		cfg = config.DefaultConfig()
		cfg.ManagerAddress = *managerAddr
		cfg.SocksAddress = *socksAddr
		cfg.HTTPAddress = *httpAddr
		cfg.TLSSkipVerify = *tlsSkipVerify
		cfg.CACertFile = *caCertFile
	}

	// 命令行参数优先
	if *username != "" {
		cfg.Username = *username
	}
	if *password != "" {
		cfg.Password = *password
	}
	if *nodeID != "" {
		cfg.SelectedNodeID = *nodeID
	}

	apiClient := manager.NewAPIClient(cfg)

	if *token != "" {
		fmt.Println("Authenticating with token...")
		if err := apiClient.InitWithToken(*token); err != nil {
			fmt.Printf("Token authentication failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Token authenticated!")
	} else if cfg.Username != "" && cfg.Password != "" {
		fmt.Println("Logging in...")
		if err := apiClient.Login(cfg.Username, cfg.Password); err != nil {
			fmt.Printf("Login failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Login successful!")
	} else {
		fmt.Println("Please provide -token or username and password")
		os.Exit(1)
	}

	fmt.Printf("\nWelcome, %s!\n", cfg.UserInfo.Username)
	fmt.Printf("Traffic: %d / %d bytes\n", cfg.UserInfo.TrafficUsed, cfg.UserInfo.TrafficTotal)

	fmt.Println("\nAvailable nodes:")
	for i, node := range cfg.Nodes {
		fmt.Printf("  %d. [%s] %s (%s)\n", i+1, node.ID, node.Name, node.Location)
	}

	selectedNodeIndex := 0
	if *nodeID != "" {
		for i, node := range cfg.Nodes {
			if node.ID == *nodeID {
				selectedNodeIndex = i
				break
			}
		}
	}

	selectedNode := cfg.Nodes[selectedNodeIndex]
	fmt.Printf("\nSelected node: %s\n", selectedNode.Name)

	connManager := connection.NewConnectionManager(cfg.Token, cfg.TLSSkipVerify, cfg.CACertFile)

	nodeInfo := &connection.NodeInfo{
		ID:       selectedNode.ID,
		Name:     selectedNode.Name,
		Address:  selectedNode.Address,
		Port:     selectedNode.Port,
		Location: selectedNode.Location,
		WSPath:   selectedNode.WSPath,
	}

	if err := connManager.Connect(nodeInfo); err != nil {
		fmt.Printf("Failed to connect to node: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Connection successful, getting WebSocket connection...")
	
	ws := connManager.GetConnection()
	if ws == nil {
		fmt.Println("ERROR: WebSocket connection is nil!")
		os.Exit(1)
	}
	fmt.Println("WebSocket connection obtained successfully")

	// 启动Token自动刷新
	tokenRefreshStop := apiClient.StartTokenRefresh()

	// 创建WebSocket连接包装
	fmt.Println("Creating WebSocket wrapper...")
	wsConn := tunnel.NewWebSocketConn(ws)
	fmt.Println("WebSocket wrapper created")

	// 启动混淆
	wsConn.StartObfuscation()

	// 创建多路复用客户端会话
	fmt.Println("Establishing mux session...")
	muxSession, err := mux.NewClientSession(wsConn)
	if err != nil {
		fmt.Printf("Mux session failed: %v, using direct WebSocket connection\n", err)
		
		// 回退到直接使用WebSocket连接
		forward := func(network, addr string) (net.Conn, error) {
			return wsConn, nil
		}
		
		// 启动混合代理服务器（SOCKS5+HTTP）
		socksListener, err := net.Listen("tcp", cfg.SocksAddress)
		if err != nil {
			fmt.Printf("Failed to start mixed proxy on %s: %v\n", cfg.SocksAddress, err)
			os.Exit(1)
		}
		defer socksListener.Close()

		go func() {
			fmt.Printf("Mixed proxy (SOCKS5+HTTP) listening on %s\n", cfg.SocksAddress)
			for {
				conn, err := socksListener.Accept()
				if err != nil {
					break
				}
				go func(conn net.Conn) {
					pr := proxy.NewMixedProxy(cfg.SocksAddress, forward)
					pr.Handle(conn)
				}(conn)
			}
		}()

		// 启动HTTP代理服务器
		httpListener, err := net.Listen("tcp", cfg.HTTPAddress)
		if err != nil {
			fmt.Printf("Failed to start HTTP proxy on %s: %v\n", cfg.HTTPAddress, err)
			os.Exit(1)
		}
		defer httpListener.Close()

		go func() {
			fmt.Printf("HTTP proxy listening on %s\n", cfg.HTTPAddress)
			for {
				conn, err := httpListener.Accept()
				if err != nil {
					break
				}
				go func(conn net.Conn) {
					pr := proxy.NewHTTPProxy(cfg.HTTPAddress, forward)
					pr.Handle(conn)
				}(conn)
			}
		}()

		fmt.Println("\nConnected successfully (fallback mode)!")
		fmt.Println("\nPress Ctrl+C to exit")

		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
		<-sigChan

		fmt.Println("\nDisconnecting...")
		close(tokenRefreshStop)
		socksListener.Close()
		httpListener.Close()
		wsConn.Close()
		connManager.Disconnect()
		fmt.Println("Goodbye!")
		return
	}
	fmt.Println("Mux session established!")

	// 创建代理转发函数
	forward := func(network, addr string) (net.Conn, error) {
		if muxSession.IsClosed() {
			fmt.Println("[ERROR] Mux session is closed, cannot open stream")
			return nil, fmt.Errorf("mux session is closed")
		}
		stream, err := muxSession.OpenStream()
		if err != nil {
			fmt.Printf("[ERROR] Failed to open stream: %v\n", err)
			return nil, fmt.Errorf("failed to open stream: %w", err)
		}

		return stream, nil
	}

	// 启动连接状态监控
	go func() {
		for {
			if muxSession.IsClosed() {
				fmt.Println("[ERROR] Mux session is closed! Connection may be lost.")
				break
			}
			time.Sleep(1 * time.Second)
		}
	}()

	// 端口 1080 使用混合代理（同时支持 SOCKS5 和 HTTP），端口 8080 使用纯 HTTP 代理
	// 这样无论浏览器向 1080 发送 SOCKS5 还是 HTTP 请求，都能正确处理
	// 单个端口绑定失败不会退出进程，另一个代理仍可正常工作
	socksListener, err := net.Listen("tcp", cfg.SocksAddress)
	if err != nil {
		fmt.Printf("Warning: Mixed proxy on %s failed: %v (HTTP proxy still works)\n", cfg.SocksAddress, err)
	} else {
		defer socksListener.Close()
		fmt.Printf("Mixed proxy (SOCKS5+HTTP) listening on %s\n", cfg.SocksAddress)

		go func() {
			for {
				conn, err := socksListener.Accept()
				if err != nil {
					break
				}
				go func(conn net.Conn) {
					pr := proxy.NewMixedProxy(cfg.SocksAddress, forward)
					pr.Handle(conn)
				}(conn)
			}
		}()
	}

	httpListener, err := net.Listen("tcp", cfg.HTTPAddress)
	if err != nil {
		fmt.Printf("Warning: HTTP proxy on %s failed: %v\n", cfg.HTTPAddress, err)
	} else {
		defer httpListener.Close()
		fmt.Printf("HTTP proxy listening on %s\n", cfg.HTTPAddress)

		go func() {
			for {
				conn, err := httpListener.Accept()
				if err != nil {
					break
				}
				go func(conn net.Conn) {
					pr := proxy.NewHTTPProxy(cfg.HTTPAddress, forward)
					pr.Handle(conn)
				}(conn)
			}
		}()
	}

	if socksListener == nil && httpListener == nil {
		fmt.Println("Both proxies failed to start, exiting")
		os.Exit(1)
	}

	fmt.Println("\nConnected successfully!")
	fmt.Println("\nPress Ctrl+C to exit")

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	fmt.Println("\nDisconnecting...")
	close(tokenRefreshStop)
	if socksListener != nil {
		socksListener.Close()
	}
	if httpListener != nil {
		httpListener.Close()
	}
	muxSession.Close()
	wsConn.StopObfuscation()
	wsConn.Close()
	connManager.Disconnect()
	fmt.Println("Goodbye!")
}
