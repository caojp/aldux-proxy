package config

import (
	"errors"
	"strings"
	"time"
)

// Config 节点配置
type Config struct {
	NodeID              string
	NodeName            string
	ManagerAddress      string
	NodeSecret          string
	ListenAddress       string
	PublicAddress       string
	WebSocketPath       string
	Location            string
	MaxConnections      int64
	MaxBandwidth        int64

	// WebSocket 安全配置
	AllowedOrigins []string // 允许的 Origin 列表（空列表表示允许所有）

	// gRPC TLS 配置
	GRPCCertFile   string // gRPC客户端证书文件
	GRPCKeyFile    string // gRPC客户端私钥文件
	GRPCCAFile     string // gRPC CA证书文件
	GRPCSkipVerify bool   // 是否跳过gRPC证书验证

	// 动态配置（从Manager获取）
	HeartbeatInterval     int64
	TrafficReportInterval int64
	LogReportInterval     int64
	MaxConnectionsPerUser int64
	SessionTimeout        int64
	EnableEncryption      bool
	EnableObfuscation     bool
	AllowedCiphers        []string
}

// DefaultConfig 默认配置
func DefaultConfig() *Config {
	return &Config{
		NodeID:              "node-001",
		NodeName:            "Default Node",
		ManagerAddress:      "localhost:50051",
		ListenAddress:       ":8443",
		PublicAddress:       "",
		WebSocketPath:       "/ws",
		Location:            "Unknown",
		MaxConnections:      1000,
		MaxBandwidth:        1000000000, // 1Gbps

		HeartbeatInterval:     30,
		TrafficReportInterval: 30,
		LogReportInterval:     10,
		MaxConnectionsPerUser: 10,
		SessionTimeout:        86400,
		EnableEncryption:      true,
		EnableObfuscation:     true,
		AllowedCiphers:        []string{"aes-256-gcm", "chacha20-poly1305"},
	}
}

// NodeStats 节点统计信息
type NodeStats struct {
	CPUUsage          int64
	MemoryUsage       int64
	NetworkRX         int64
	NetworkTX         int64
	LoadAverage       float64
	ActiveConnections int64
}

// UserSession 用户会话
type UserSession struct {
	Username      string
	ConnectionID  string
	RemoteAddr    string
	ConnectTime   time.Time
	LastActive    time.Time
	BytesUpload   int64
	BytesDownload int64
	IsActive      bool
}

// Validate 验证配置
func (c *Config) Validate() error {
	if strings.TrimSpace(c.NodeID) == "" {
		return errors.New("node ID is required")
	}
	if strings.TrimSpace(c.NodeName) == "" {
		return errors.New("node name is required")
	}
	if strings.TrimSpace(c.ManagerAddress) == "" {
		return errors.New("manager address is required")
	}
	if strings.TrimSpace(c.ListenAddress) == "" {
		return errors.New("listen address is required")
	}
	if strings.TrimSpace(c.WebSocketPath) == "" {
		return errors.New("websocket path is required")
	}
	if c.MaxConnections <= 0 {
		return errors.New("max connections must be positive")
	}
	if c.HeartbeatInterval <= 0 {
		return errors.New("heartbeat interval must be positive")
	}
	if c.TrafficReportInterval <= 0 {
		return errors.New("traffic report interval must be positive")
	}
	if c.LogReportInterval <= 0 {
		return errors.New("log report interval must be positive")
	}
	if c.MaxConnectionsPerUser <= 0 {
		return errors.New("max connections per user must be positive")
	}
	if c.SessionTimeout <= 0 {
		return errors.New("session timeout must be positive")
	}
	return nil
}
