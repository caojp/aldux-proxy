package config

import (
	"errors"
	"strings"
	"time"
)

// NodeSettings 与配置文件 YAML 中的 node: 段一一对应。
//
// 该结构同时承担两个角色：既是 YAML 反序列化的目标，又内嵌进运行期的 Config。
// 此前 loader.go 里的 NodeConfig.Node 与 Config 各自声明了一遍完全相同的字段，
// 增删一个配置项必须同时改两处，漏改就会静默失效。
type NodeSettings struct {
	NodeID            string   `yaml:"id"`
	NodeName          string   `yaml:"name"`
	ManagerAddress    string   `yaml:"manager_address"`
	// ManagerHTTPTLS 控制 Node 代理层连 Manager HTTP API（8090）时是否走 HTTPS。
	// 默认 false（明文 HTTP）；当 Manager 的 8090 端口套了 TLS（反代/证书）时必须置 true，
	// 否则 Node 代理请求会被 Manager TLS 层以 "Client sent an HTTP request to an HTTPS server" 拒绝，
	// 前端表现为 captcha/auth 接口全部 400。
	ManagerHTTPTLS    bool     `yaml:"manager_http_tls"`
	NodeSecret        string   `yaml:"secret"`
	ListenAddress     string   `yaml:"listen_address"`
	PublicAddress     string   `yaml:"public_address"`
	WebSocketPath     string   `yaml:"websocket_path"`
	Location          string   `yaml:"location"`
	MaxConnections    int64    `yaml:"max_connections"`
	MaxBandwidth      int64    `yaml:"max_bandwidth"`
	AllowedOrigins    []string `yaml:"allowed_origins"`
}

// GRPCSettings 与配置文件 YAML 中的 grpc: 段一一对应。
type GRPCSettings struct {
	CertFile   string `yaml:"cert_file"`
	KeyFile    string `yaml:"key_file"`
	CAFile     string `yaml:"ca_file"`
	SkipVerify bool   `yaml:"skip_verify"`
}

// Config 节点运行期配置 = 静态配置（YAML 文件 / 环境变量）+ Manager 下发的动态配置。
type Config struct {
	NodeSettings

	// gRPC TLS 配置
	GRPC GRPCSettings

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
		NodeSettings: NodeSettings{
			NodeID:         "node-001",
			NodeName:       "Default Node",
			ManagerAddress: "localhost:50051",
			ListenAddress:  ":8443",
			WebSocketPath:  "/ws",
			Location:       "Unknown",
			MaxConnections: 1000,
			MaxBandwidth:   1000000000, // 1Gbps
		},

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
	required := []struct {
		value string
		err   error
	}{
		{c.NodeID, errors.New("node ID is required")},
		{c.NodeName, errors.New("node name is required")},
		{c.ManagerAddress, errors.New("manager address is required")},
		{c.ListenAddress, errors.New("listen address is required")},
		{c.WebSocketPath, errors.New("websocket path is required")},
	}
	for _, field := range required {
		if strings.TrimSpace(field.value) == "" {
			return field.err
		}
	}

	positive := []struct {
		value int64
		err   error
	}{
		{c.MaxConnections, errors.New("max connections must be positive")},
		{c.HeartbeatInterval, errors.New("heartbeat interval must be positive")},
		{c.TrafficReportInterval, errors.New("traffic report interval must be positive")},
		{c.LogReportInterval, errors.New("log report interval must be positive")},
		{c.MaxConnectionsPerUser, errors.New("max connections per user must be positive")},
		{c.SessionTimeout, errors.New("session timeout must be positive")},
	}
	for _, field := range positive {
		if field.value <= 0 {
			return field.err
		}
	}

	return nil
}
