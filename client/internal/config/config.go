package config

import (
	"time"
)

// Config 客户端配置
type Config struct {
	ManagerAddress string
	SocksAddress   string
	HTTPAddress    string
	Username       string
	Password       string
	SelectedNodeID string

	// TLS 配置
	TLSSkipVerify bool   // 是否跳过证书验证（仅用于测试）
	CACertFile    string // CA 证书文件路径（用于自签名证书）

	// 运行时配置
	Token        string
	TokenExpires time.Time
	UserInfo     *UserInfo
	Nodes        []*NodeInfo
}

// UserInfo 用户信息
type UserInfo struct {
	ID           uint
	Username     string
	Email        string
	TrafficTotal int64
	TrafficUsed  int64
	Enabled      bool
	ExpiresAt    time.Time
}

// NodeInfo 节点信息
type NodeInfo struct {
	ID       string
	Name     string
	Address  string
	Port     int
	Location string
	Status   string
	Latency  int64
	WSPath   string // WebSocket 路径
}

// DefaultConfig 默认配置
func DefaultConfig() *Config {
	return &Config{
		ManagerAddress: "http://localhost:8080",
		SocksAddress:   ":1080",
		HTTPAddress:    ":8080",
	}
}
