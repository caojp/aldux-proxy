package config

import (
	"os"

	"gopkg.in/yaml.v3"
)

type User struct {
	Username     string `yaml:"username"`
	PasswordHash string `yaml:"password_hash"`
}

type ServerConfig struct {
	Server struct {
		Listen        string `yaml:"listen"`
		WebSocketPath string `yaml:"websocket_path"`
	} `yaml:"server"`
	TLS struct {
		CertFile        string `yaml:"cert_file"`
		KeyFile         string `yaml:"key_file"`
		LongtermKeyFile string `yaml:"longterm_key_file"`
	} `yaml:"tls"`
	Admin struct {
		Listen          string `yaml:"listen"`
		JWTPath         string `yaml:"jwt_secret"`
		Enable          bool   `yaml:"enable"`
		TLSCert         string `yaml:"tls_cert"`
		TLSKey          string `yaml:"tls_key"`
		DefaultPassword string `yaml:"default_password"`
		StorageType     string `yaml:"storage_type"`
	} `yaml:"admin"`
	Database struct {
		Type     string `yaml:"type"`
		Host     string `yaml:"host"`
		Port     int    `yaml:"port"`
		Name     string `yaml:"name"`
		Username string `yaml:"username"`
		Password string `yaml:"password"`
		Charset  string `yaml:"charset"`
		Socket   string `yaml:"socket"`
	} `yaml:"database"`
	Redis struct {
		Host     string `yaml:"host"`
		Port     int    `yaml:"port"`
		Password string `yaml:"password"`
		DB       int    `yaml:"db"`
	} `yaml:"redis"`
	Auth struct {
		Enable bool   `yaml:"enable"`
		Users  []User `yaml:"users"`
	} `yaml:"auth"`
	Crypto struct {
		Algorithm string `yaml:"algorithm"`
	} `yaml:"crypto"`
	Mux struct {
		MaxStreams        int `yaml:"max_streams"`
		KeepaliveInterval int `yaml:"keepalive_interval"`
		KeepaliveTimeout  int `yaml:"keepalive_timeout"`
	} `yaml:"mux"`
	Obfuscation struct {
		Enable       bool    `yaml:"enable"`
		PaddingProb  float64 `yaml:"padding_probability"`
		HeartbeatMin int     `yaml:"heartbeat_min"`
		HeartbeatMax int     `yaml:"heartbeat_max"`
	} `yaml:"obfuscation"`
	Security struct {
		IPWhitelist     []string `yaml:"ip_whitelist"`
		IPBlacklist     []string `yaml:"ip_blacklist"`
		MaxConnPerIP    int      `yaml:"max_connections_per_ip"`
		MaxGlobalConns  int      `yaml:"max_global_connections"`
		AuthTimeout     int      `yaml:"auth_timeout_seconds"`
		RateLimitWindow int      `yaml:"rate_limit_window_seconds"`
	} `yaml:"security"`
	Logging struct {
		Level      string `yaml:"level"`
		File       string `yaml:"file"`
		MaxSize    int    `yaml:"max_size"`
		MaxBackups int    `yaml:"max_backups"`
	} `yaml:"logging"`
}

type ClientConfig struct {
	Client struct {
		SOCKS5Listen string `yaml:"socks5_listen"`
		HTTPListen   string `yaml:"http_listen"`
	} `yaml:"client"`
	Server struct {
		Address       string `yaml:"address"`
		WebSocketPath string `yaml:"websocket_path"`
		Username      string `yaml:"username"`
		Password      string `yaml:"password"`
	} `yaml:"server"`
	TLS struct {
		CertFile            string   `yaml:"cert_file"`
		VerifyCert          bool     `yaml:"verify_cert"`
		SNI                 string   `yaml:"sni"`
		Fingerprint         string   `yaml:"fingerprint"`
		PinCertFingerprint  string   `yaml:"pin_cert_fingerprint"`
		AllowedFingerprints []string `yaml:"allowed_fingerprints"`
	} `yaml:"tls"`
	Crypto struct {
		Algorithm string `yaml:"algorithm"`
	} `yaml:"crypto"`
	Mux struct {
		Enable            bool `yaml:"enable"`
		MaxStreams        int  `yaml:"max_streams"`
		KeepaliveInterval int  `yaml:"keepalive_interval"`
	} `yaml:"mux"`
	Obfuscation struct {
		Enable bool `yaml:"enable"`
	} `yaml:"obfuscation"`
	Proxy struct {
		Mode    string `yaml:"mode"`
		PACFile string `yaml:"pac_file"`
	} `yaml:"proxy"`
	DNS struct {
		RemoteResolve bool `yaml:"remote_resolve"`
	} `yaml:"dns"`
	KillSwitch struct {
		Enable bool `yaml:"enable"`
	} `yaml:"kill_switch"`
	AutoUpdate struct {
		Enable        bool `yaml:"enable"`
		CheckInterval int  `yaml:"check_interval"`
	} `yaml:"auto_update"`
	Logging struct {
		Level string `yaml:"level"`
		File  string `yaml:"file"`
	} `yaml:"logging"`
}

// loadYAML 读取并反序列化 YAML 配置文件，随后按顺序执行传入的加工函数
// （设默认值、应用环境变量覆盖等）。
//
// 此前 LoadServerConfig / LoadClientConfig / LoadManagerConfig 三个加载器
// 各自重复了同一套「读文件 → Unmarshal → 设默认值」骨架，且错误处理分支完全一致。
func loadYAML[T any](path string, postProcess ...func(*T)) (*T, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var cfg T
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}

	for _, fn := range postProcess {
		fn(&cfg)
	}
	return &cfg, nil
}

func LoadServerConfig(path string) (*ServerConfig, error) {
	return loadYAML(path, setServerDefaults)
}

func setServerDefaults(cfg *ServerConfig) {
	if cfg.Server.Listen == "" {
		cfg.Server.Listen = ":8443"
	}
	if cfg.Server.WebSocketPath == "" {
		cfg.Server.WebSocketPath = "/ws"
	}
	if cfg.TLS.CertFile == "" {
		cfg.TLS.CertFile = "/etc/aldux-proxy/server.crt"
	}
	if cfg.TLS.KeyFile == "" {
		cfg.TLS.KeyFile = "/etc/aldux-proxy/server.key"
	}
	if cfg.TLS.LongtermKeyFile == "" {
		cfg.TLS.LongtermKeyFile = "/etc/aldux-proxy/long-term.key"
	}
	if cfg.Admin.Listen == "" {
		cfg.Admin.Listen = "127.0.0.1:9090"
	}
	if cfg.Admin.JWTPath == "" {
		cfg.Admin.JWTPath = "/etc/aldux-proxy/jwt_secret"
	}
	if cfg.Crypto.Algorithm == "" {
		cfg.Crypto.Algorithm = "aes-256-gcm"
	}
	if cfg.Mux.MaxStreams == 0 {
		cfg.Mux.MaxStreams = 1024
	}
	if cfg.Mux.KeepaliveInterval == 0 {
		cfg.Mux.KeepaliveInterval = 10
	}
	if cfg.Mux.KeepaliveTimeout == 0 {
		cfg.Mux.KeepaliveTimeout = 30
	}
	if cfg.Obfuscation.HeartbeatMin == 0 {
		cfg.Obfuscation.HeartbeatMin = 15
	}
	if cfg.Obfuscation.HeartbeatMax == 0 {
		cfg.Obfuscation.HeartbeatMax = 45
	}
	if cfg.Obfuscation.PaddingProb == 0 {
		cfg.Obfuscation.PaddingProb = 0.3
	}
	if cfg.Security.MaxConnPerIP == 0 {
		cfg.Security.MaxConnPerIP = 10
	}
	if cfg.Security.MaxGlobalConns == 0 {
		cfg.Security.MaxGlobalConns = 10000
	}
	if cfg.Security.AuthTimeout == 0 {
		cfg.Security.AuthTimeout = 30
	}
	if cfg.Security.RateLimitWindow == 0 {
		cfg.Security.RateLimitWindow = 60
	}
	if cfg.Logging.Level == "" {
		cfg.Logging.Level = "info"
	}
}

func LoadClientConfig(path string) (*ClientConfig, error) {
	return loadYAML(path, setClientDefaults)
}

func setClientDefaults(cfg *ClientConfig) {
	if cfg.Client.SOCKS5Listen == "" {
		cfg.Client.SOCKS5Listen = "127.0.0.1:1080"
	}
	if cfg.Client.HTTPListen == "" {
		cfg.Client.HTTPListen = "127.0.0.1:8080"
	}
	if cfg.Server.WebSocketPath == "" {
		cfg.Server.WebSocketPath = "/ws"
	}
	if cfg.TLS.SNI == "" {
		cfg.TLS.SNI = "www.google.com"
	}
	if cfg.TLS.Fingerprint == "" {
		cfg.TLS.Fingerprint = "chrome_120"
	}
	if cfg.Crypto.Algorithm == "" {
		cfg.Crypto.Algorithm = "aes-256-gcm"
	}
	if cfg.Mux.MaxStreams == 0 {
		cfg.Mux.MaxStreams = 1024
	}
	if cfg.Mux.KeepaliveInterval == 0 {
		cfg.Mux.KeepaliveInterval = 10
	}
	if cfg.Proxy.Mode == "" {
		cfg.Proxy.Mode = "global"
	}
	if cfg.AutoUpdate.CheckInterval == 0 {
		cfg.AutoUpdate.CheckInterval = 24
	}
	if cfg.Logging.Level == "" {
		cfg.Logging.Level = "info"
	}
}
