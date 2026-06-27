package main

import (
	"aldux-proxy/client/internal/config"
	"aldux-proxy/client/internal/connection"
	"aldux-proxy/client/internal/manager"
	"aldux-proxy/pkg/proxy"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/gorilla/websocket"
)

func main() {
	configPath := flag.String("config", "", "Path to configuration file")
	managerAddr := flag.String("manager", "http://localhost:8080", "Manager server address")
	socksAddr := flag.String("socks", ":1080", "SOCKS5 proxy address")
	httpAddr := flag.String("http", ":8080", "HTTP proxy address")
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

	// 启动Token自动刷新
	tokenRefreshStop := apiClient.StartTokenRefresh()

	// 创建代理转发函数
	forward := func(network, addr string) (net.Conn, error) {
		conn := connManager.GetConnection()
		if conn == nil {
			return nil, fmt.Errorf("not connected")
		}

		// 创建一个双向管道
		r, w := net.Pipe()

		// 从代理连接读取数据并写入WebSocket
		go func() {
			buf := make([]byte, 65536)
			for {
				n, err := r.Read(buf)
				if err != nil {
					break
				}
				if err := conn.WriteMessage(websocket.BinaryMessage, buf[:n]); err != nil {
					break
				}
			}
			r.Close()
			w.Close()
		}()

		// 从WebSocket读取数据并写入代理连接
		go func() {
			for {
				_, msg, err := conn.ReadMessage()
				if err != nil {
					break
				}
				if _, err := w.Write(msg); err != nil {
					break
				}
			}
			r.Close()
			w.Close()
		}()

		return w, nil
	}

	// 启动SOCKS5代理服务器
	socksListener, err := net.Listen("tcp", cfg.SocksAddress)
	if err != nil {
		fmt.Printf("Failed to start SOCKS5 proxy on %s: %v\n", cfg.SocksAddress, err)
		os.Exit(1)
	}
	defer socksListener.Close()

	go func() {
		fmt.Printf("SOCKS5 proxy listening on %s\n", cfg.SocksAddress)
		for {
			conn, err := socksListener.Accept()
			if err != nil {
				break
			}
			go func(conn net.Conn) {
				pr := proxy.NewSocks5Proxy(forward)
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

	fmt.Println("\nConnected successfully!")
	fmt.Println("\nPress Ctrl+C to exit")

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	fmt.Println("\nDisconnecting...")
	close(tokenRefreshStop)
	socksListener.Close()
	httpListener.Close()
	connManager.Disconnect()
	fmt.Println("Goodbye!")
}
