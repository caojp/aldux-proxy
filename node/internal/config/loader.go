package config

import (
	"os"
	"strconv"

	"gopkg.in/yaml.v3"
)

// NodeConfig Node 配置结构
type NodeConfig struct {
	Node struct {
		ID              string   `yaml:"id"`
		Name            string   `yaml:"name"`
		ManagerAddress  string   `yaml:"manager_address"`
		Secret          string   `yaml:"secret"`
		ListenAddress   string   `yaml:"listen_address"`
		PublicAddress   string   `yaml:"public_address"`
		WebSocketPath   string   `yaml:"websocket_path"`
		Location        string   `yaml:"location"`
		MaxConnections  int64    `yaml:"max_connections"`
		MaxBandwidth    int64    `yaml:"max_bandwidth"`
		AllowedOrigins  []string `yaml:"allowed_origins"`
	} `yaml:"node"`

	GRPC struct {
		CertFile   string `yaml:"cert_file"`
		KeyFile    string `yaml:"key_file"`
		CAFile     string `yaml:"ca_file"`
		SkipVerify bool   `yaml:"skip_verify"`
	} `yaml:"grpc"`

	TLS struct {
		CertFile string `yaml:"cert_file"`
		KeyFile  string `yaml:"key_file"`
	} `yaml:"tls"`

	Logging struct {
		Level string `yaml:"level"`
		File  string `yaml:"file"`
	} `yaml:"logging"`
}

// LoadConfigFromFile 从文件加载配置
func LoadConfigFromFile(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var nodeCfg NodeConfig
	if err := yaml.Unmarshal(data, &nodeCfg); err != nil {
		return nil, err
	}

	// 转换为内部 Config 结构
	cfg := DefaultConfig()
	cfg.NodeID = nodeCfg.Node.ID
	cfg.NodeName = nodeCfg.Node.Name
	cfg.ManagerAddress = nodeCfg.Node.ManagerAddress
	cfg.NodeSecret = nodeCfg.Node.Secret
	cfg.ListenAddress = nodeCfg.Node.ListenAddress
	cfg.PublicAddress = nodeCfg.Node.PublicAddress
	cfg.WebSocketPath = nodeCfg.Node.WebSocketPath
	cfg.Location = nodeCfg.Node.Location
	cfg.MaxConnections = nodeCfg.Node.MaxConnections
	cfg.MaxBandwidth = nodeCfg.Node.MaxBandwidth
	cfg.AllowedOrigins = nodeCfg.Node.AllowedOrigins

	cfg.GRPCCertFile = nodeCfg.GRPC.CertFile
	cfg.GRPCKeyFile = nodeCfg.GRPC.KeyFile
	cfg.GRPCCAFile = nodeCfg.GRPC.CAFile
	cfg.GRPCSkipVerify = nodeCfg.GRPC.SkipVerify

	// 应用环境变量覆盖
	applyEnvOverrides(cfg)

	return cfg, nil
}

func applyEnvOverrides(cfg *Config) {
	if v := os.Getenv("NODE_ID"); v != "" {
		cfg.NodeID = v
	}
	if v := os.Getenv("NODE_NAME"); v != "" {
		cfg.NodeName = v
	}
	if v := os.Getenv("MANAGER_ADDRESS"); v != "" {
		cfg.ManagerAddress = v
	}
	if v := os.Getenv("NODE_SECRET"); v != "" {
		cfg.NodeSecret = v
	}
	if v := os.Getenv("LISTEN_ADDRESS"); v != "" {
		cfg.ListenAddress = v
	}
	if v := os.Getenv("PUBLIC_ADDRESS"); v != "" {
		cfg.PublicAddress = v
	}
	if v := os.Getenv("WEBSOCKET_PATH"); v != "" {
		cfg.WebSocketPath = v
	}
	if v := os.Getenv("LOCATION"); v != "" {
		cfg.Location = v
	}
	if v := os.Getenv("MAX_CONNECTIONS"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			cfg.MaxConnections = n
		}
	}
	if v := os.Getenv("MAX_BANDWIDTH"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			cfg.MaxBandwidth = n
		}
	}
	if v := os.Getenv("GRPC_CERT_FILE"); v != "" {
		cfg.GRPCCertFile = v
	}
	if v := os.Getenv("GRPC_KEY_FILE"); v != "" {
		cfg.GRPCKeyFile = v
	}
	if v := os.Getenv("GRPC_CA_FILE"); v != "" {
		cfg.GRPCCAFile = v
	}
	if v := os.Getenv("GRPC_SKIP_VERIFY"); v != "" {
		cfg.GRPCSkipVerify = v == "true" || v == "1"
	}
}
