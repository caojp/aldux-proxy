package main

import (
	"aldux-proxy/node/internal/config"
	"aldux-proxy/node/internal/server"
	"flag"
	"fmt"
	"os"
)

func main() {
	// 解析命令行参数
	configPath := flag.String("config", "", "Path to configuration file")
	nodeID := flag.String("node-id", "node-001", "Node ID")
	nodeName := flag.String("node-name", "Default Node", "Node name")
	managerAddr := flag.String("manager", "localhost:50051", "Manager server address")
	listenAddr := flag.String("listen", ":8443", "Listen address")
	publicAddr := flag.String("public", "", "Public address (for clients to connect)")
	wsPath := flag.String("ws-path", "/ws", "WebSocket path")
	location := flag.String("location", "Unknown", "Node location")
	maxConns := flag.Int64("max-connections", 1000, "Max connections")
	maxBW := flag.Int64("max-bandwidth", 1000000000, "Max bandwidth (bps)")

	flag.Parse()

	// 创建配置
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
		cfg.NodeID = *nodeID
		cfg.NodeName = *nodeName
		cfg.ManagerAddress = *managerAddr
		cfg.ListenAddress = *listenAddr
		cfg.PublicAddress = *publicAddr
		cfg.WebSocketPath = *wsPath
		cfg.Location = *location
		cfg.MaxConnections = *maxConns
		cfg.MaxBandwidth = *maxBW
	}

	// 创建并启动节点服务器
	nodeServer, err := server.NewNodeServer(cfg)
	if err != nil {
		fmt.Printf("Failed to create node server: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("========================================")
	fmt.Println("Aldux Proxy Node Server")
	fmt.Println("========================================")
	fmt.Printf("Node ID:        %s\n", cfg.NodeID)
	fmt.Printf("Node Name:      %s\n", cfg.NodeName)
	fmt.Printf("Manager:        %s\n", cfg.ManagerAddress)
	fmt.Printf("Listen:         %s\n", cfg.ListenAddress)
	fmt.Printf("WebSocket Path: %s\n", cfg.WebSocketPath)
	fmt.Printf("Location:       %s\n", cfg.Location)
	fmt.Println("========================================")

	if err := nodeServer.Run(); err != nil {
		fmt.Printf("Server error: %v\n", err)
		os.Exit(1)
	}
}
