package config

import (
	"os"

	"gopkg.in/yaml.v3"
)

// ClientConfigFile 客户端配置文件结构
type ClientConfigFile struct {
	Manager struct {
		Address  string `yaml:"address"`
		Username string `yaml:"username"`
		Password string `yaml:"password"`
	} `yaml:"manager"`

	Proxy struct {
		SOCKSAddress string `yaml:"socks_address"`
		HTTPAddress  string `yaml:"http_address"`
	} `yaml:"proxy"`

	TLS struct {
		SkipVerify bool   `yaml:"skip_verify"`
		CACertFile string `yaml:"ca_cert_file"`
	} `yaml:"tls"`

	Connection struct {
		SelectedNodeID string `yaml:"selected_node_id"`
		AutoReconnect  bool   `yaml:"auto_reconnect"`
	} `yaml:"connection"`
}

// LoadConfigFromFile 从文件加载配置
func LoadConfigFromFile(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var fileCfg ClientConfigFile
	if err := yaml.Unmarshal(data, &fileCfg); err != nil {
		return nil, err
	}

	// 转换为内部 Config 结构
	cfg := DefaultConfig()
	cfg.ManagerAddress = fileCfg.Manager.Address
	cfg.Username = fileCfg.Manager.Username
	cfg.Password = fileCfg.Manager.Password
	cfg.SocksAddress = fileCfg.Proxy.SOCKSAddress
	cfg.HTTPAddress = fileCfg.Proxy.HTTPAddress
	cfg.TLSSkipVerify = fileCfg.TLS.SkipVerify
	cfg.CACertFile = fileCfg.TLS.CACertFile
	cfg.SelectedNodeID = fileCfg.Connection.SelectedNodeID

	// 应用环境变量覆盖
	applyEnvOverrides(cfg)

	return cfg, nil
}

func applyEnvOverrides(cfg *Config) {
	if v := os.Getenv("MANAGER_ADDRESS"); v != "" {
		cfg.ManagerAddress = v
	}
	if v := os.Getenv("USERNAME"); v != "" {
		cfg.Username = v
	}
	if v := os.Getenv("PASSWORD"); v != "" {
		cfg.Password = v
	}
	if v := os.Getenv("SOCKS_ADDRESS"); v != "" {
		cfg.SocksAddress = v
	}
	if v := os.Getenv("HTTP_ADDRESS"); v != "" {
		cfg.HTTPAddress = v
	}
	if v := os.Getenv("TLS_SKIP_VERIFY"); v != "" {
		cfg.TLSSkipVerify = v == "true" || v == "1"
	}
	if v := os.Getenv("CA_CERT_FILE"); v != "" {
		cfg.CACertFile = v
	}
	if v := os.Getenv("SELECTED_NODE_ID"); v != "" {
		cfg.SelectedNodeID = v
	}
}
