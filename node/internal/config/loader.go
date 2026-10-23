package config

import (
	"os"

	sharedconfig "aldux-proxy/pkg/config"

	"gopkg.in/yaml.v3"
)

// fileConfig 描述配置文件（YAML）的顶层结构。
//
// 复用运行期配置结构，避免为每个配置项维护第二份字段声明。
type fileConfig struct {
	Node NodeSettings `yaml:"node"`
	GRPC GRPCSettings `yaml:"grpc"`
}

// LoadConfigFromFile 从文件加载配置
func LoadConfigFromFile(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var file fileConfig
	if err := yaml.Unmarshal(data, &file); err != nil {
		return nil, err
	}

	cfg := DefaultConfig()
	cfg.NodeSettings = file.Node
	cfg.GRPC = file.GRPC

	applyEnvOverrides(cfg)

	return cfg, nil
}

// applyEnvOverrides 用环境变量覆盖配置，优先级高于配置文件。
func applyEnvOverrides(cfg *Config) {
	sharedconfig.EnvString("NODE_ID", &cfg.NodeID)
	sharedconfig.EnvString("NODE_NAME", &cfg.NodeName)
	sharedconfig.EnvString("MANAGER_ADDRESS", &cfg.ManagerAddress)
	sharedconfig.EnvBool("MANAGER_HTTP_TLS", &cfg.ManagerHTTPTLS)
	sharedconfig.EnvString("NODE_SECRET", &cfg.NodeSecret)
	sharedconfig.EnvString("LISTEN_ADDRESS", &cfg.ListenAddress)
	sharedconfig.EnvString("PUBLIC_ADDRESS", &cfg.PublicAddress)
	sharedconfig.EnvString("WEBSOCKET_PATH", &cfg.WebSocketPath)
	sharedconfig.EnvString("LOCATION", &cfg.Location)
	sharedconfig.EnvInt64("MAX_CONNECTIONS", &cfg.MaxConnections)
	sharedconfig.EnvInt64("MAX_BANDWIDTH", &cfg.MaxBandwidth)
	sharedconfig.EnvString("GRPC_CERT_FILE", &cfg.GRPC.CertFile)
	sharedconfig.EnvString("GRPC_KEY_FILE", &cfg.GRPC.KeyFile)
	sharedconfig.EnvString("GRPC_CA_FILE", &cfg.GRPC.CAFile)
	sharedconfig.EnvBool("GRPC_SKIP_VERIFY", &cfg.GRPC.SkipVerify)
}
