package config

import (
	"os"

	"gopkg.in/yaml.v3"
)

// ManagerConfig Manager 服务配置
type ManagerConfig struct {
	Server struct {
		HTTPAddr string `yaml:"http_addr"`
		GRPCAddr string `yaml:"grpc_addr"`
	} `yaml:"server"`

	Database struct {
		DSN string `yaml:"dsn"`
	} `yaml:"database"`

	JWT struct {
		Secret      string `yaml:"secret"`
		ExpireHours int    `yaml:"expire_hours"`
	} `yaml:"jwt"`

	GRPC struct {
		CertFile string `yaml:"cert_file"`
		KeyFile  string `yaml:"key_file"`
		CAFile   string `yaml:"ca_file"`
	} `yaml:"grpc"`

	Security struct {
		LoginAttempts struct {
			MaxAttempts   int `yaml:"max_attempts"`
			LockoutMinutes int `yaml:"lockout_minutes"`
		} `yaml:"login_attempts"`
		TokenBlacklistCleanupMinutes int `yaml:"token_blacklist_cleanup_minutes"`
	} `yaml:"security"`

	Logging struct {
		Level  string `yaml:"level"`
		Format string `yaml:"format"`
	} `yaml:"logging"`
}

// LoadManagerConfig 加载 Manager 配置
func LoadManagerConfig(path string) (*ManagerConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var cfg ManagerConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}

	setManagerDefaults(&cfg)
	applyEnvOverrides(&cfg)
	return &cfg, nil
}

// NewDefaultManagerConfig 创建带默认值的配置并应用环境变量
func NewDefaultManagerConfig() *ManagerConfig {
	cfg := &ManagerConfig{}
	setManagerDefaults(cfg)
	applyEnvOverrides(cfg)
	return cfg
}

func setManagerDefaults(cfg *ManagerConfig) {
	if cfg.Server.HTTPAddr == "" {
		cfg.Server.HTTPAddr = ":8080"
	}
	if cfg.Server.GRPCAddr == "" {
		cfg.Server.GRPCAddr = ":50051"
	}
	if cfg.Database.DSN == "" {
		cfg.Database.DSN = "root:password@tcp(127.0.0.1:3306)/aldux_proxy?charset=utf8mb4&parseTime=True&loc=Local"
	}
	if cfg.JWT.ExpireHours == 0 {
		cfg.JWT.ExpireHours = 24
	}
	if cfg.Security.LoginAttempts.MaxAttempts == 0 {
		cfg.Security.LoginAttempts.MaxAttempts = 5
	}
	if cfg.Security.LoginAttempts.LockoutMinutes == 0 {
		cfg.Security.LoginAttempts.LockoutMinutes = 15
	}
	if cfg.Security.TokenBlacklistCleanupMinutes == 0 {
		cfg.Security.TokenBlacklistCleanupMinutes = 60
	}
	if cfg.Logging.Level == "" {
		cfg.Logging.Level = "info"
	}
	if cfg.Logging.Format == "" {
		cfg.Logging.Format = "text"
	}
}

func applyEnvOverrides(cfg *ManagerConfig) {
	if v := os.Getenv("MANAGER_HTTP_ADDR"); v != "" {
		cfg.Server.HTTPAddr = v
	}
	if v := os.Getenv("MANAGER_GRPC_ADDR"); v != "" {
		cfg.Server.GRPCAddr = v
	}
	if v := os.Getenv("DB_DSN"); v != "" {
		cfg.Database.DSN = v
	}
	if v := os.Getenv("JWT_SECRET"); v != "" {
		cfg.JWT.Secret = v
	}
	if v := os.Getenv("JWT_EXPIRE_HOURS"); v != "" {
		if hours, err := parseInt(v); err == nil && hours > 0 {
			cfg.JWT.ExpireHours = hours
		}
	}
	if v := os.Getenv("GRPC_CERT_FILE"); v != "" {
		cfg.GRPC.CertFile = v
	}
	if v := os.Getenv("GRPC_KEY_FILE"); v != "" {
		cfg.GRPC.KeyFile = v
	}
	if v := os.Getenv("GRPC_CA_FILE"); v != "" {
		cfg.GRPC.CAFile = v
	}
}

func parseInt(s string) (int, error) {
	result := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, nil
		}
		result = result*10 + int(c-'0')
	}
	return result, nil
}
