package config

import (
	"os"
	"strings"

	sharedconfig "aldux-proxy/pkg/config"

	"gopkg.in/yaml.v3"
)

// ClientConfigFile 客户端配置文件结构。
//
// 这里只声明 Go CLI 真正会使用的字段——每加一个字段就必须有对应的消费方，
// 否则用户填了却不生效，属于静默失效的配置。
//
// 历史上这里还声明过 connection.auto_reconnect，但它从未被读取过（CLI 没有
// 重连逻辑），已于代码整洁化中移除。桌面端有同名开关，但那是 Electron 渲染层
// 自己的设置项（autoReconnectOnWake），与本文件无关。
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
		// 证书钉扎（certpin 接入）：SHA256 指纹列表（openssl x509 -noout -fingerprint -sha256）
		PinCertFingerprints []string `yaml:"pin_cert_fingerprints"`
		RequirePin          bool     `yaml:"require_pin"`
	} `yaml:"tls"`

	Connection struct {
		SelectedNodeID string `yaml:"selected_node_id"`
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
	cfg.PinCertFingerprints = fileCfg.TLS.PinCertFingerprints
	cfg.RequirePin = fileCfg.TLS.RequirePin
	cfg.SelectedNodeID = fileCfg.Connection.SelectedNodeID

	// 应用环境变量覆盖
	applyEnvOverrides(cfg)

	return cfg, nil
}

// applyEnvOverrides 用环境变量覆盖配置，优先级高于配置文件。
//
// 注意：这里读的是未加命名空间的环境变量（USERNAME / PASSWORD 等）。
// Windows 上 USERNAME 由系统设置为当前登录用户，会导致 -config 指定的用户名
// 被静默覆盖。改名为 ALDUX_PROXY_* 前缀属于破坏性变更，待确认后再动。
func applyEnvOverrides(cfg *Config) {
	sharedconfig.EnvString("MANAGER_ADDRESS", &cfg.ManagerAddress)
	sharedconfig.EnvString("USERNAME", &cfg.Username)
	sharedconfig.EnvString("PASSWORD", &cfg.Password)
	sharedconfig.EnvString("SOCKS_ADDRESS", &cfg.SocksAddress)
	sharedconfig.EnvString("HTTP_ADDRESS", &cfg.HTTPAddress)
	sharedconfig.EnvBool("TLS_SKIP_VERIFY", &cfg.TLSSkipVerify)
	sharedconfig.EnvString("CA_CERT_FILE", &cfg.CACertFile)
	// PIN_CERT_FINGERPRINTS 逗号分隔多个指纹，如 "abc...,def..."
	if v := os.Getenv("PIN_CERT_FINGERPRINTS"); v != "" {
		cfg.PinCertFingerprints = splitEnvList(v)
	}
	sharedconfig.EnvBool("REQUIRE_PIN", &cfg.RequirePin)
	sharedconfig.EnvString("SELECTED_NODE_ID", &cfg.SelectedNodeID)
}

// splitEnvList 将环境变量中的逗号分隔列表拆分为去空白切片。
func splitEnvList(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}
