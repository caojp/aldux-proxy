package config

// ManagerConfig Manager 服务配置
type ManagerConfig struct {
	Server struct {
		HTTPAddr string `yaml:"http_addr"`
		GRPCAddr string `yaml:"grpc_addr"`
	} `yaml:"server"`

	Database struct {
		DSN string `yaml:"dsn"`
	} `yaml:"database"`

	Redis struct {
		Host     string `yaml:"host"`
		Port     int    `yaml:"port"`
		Password string `yaml:"password"`
		DB       int    `yaml:"db"`
	} `yaml:"redis"`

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
			MaxAttempts    int `yaml:"max_attempts"`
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
	return loadYAML(path, setManagerDefaults, applyEnvOverrides)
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
		cfg.Server.HTTPAddr = ":8090"
	}
	if cfg.Server.GRPCAddr == "" {
		cfg.Server.GRPCAddr = ":50051"
	}
	if cfg.Redis.Host == "" {
		cfg.Redis.Host = "localhost"
	}
	if cfg.Redis.Port == 0 {
		cfg.Redis.Port = 6379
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
	EnvString("MANAGER_HTTP_ADDR", &cfg.Server.HTTPAddr)
	EnvString("MANAGER_GRPC_ADDR", &cfg.Server.GRPCAddr)
	EnvString("DB_DSN", &cfg.Database.DSN)
	EnvString("REDIS_HOST", &cfg.Redis.Host)
	EnvIntMin("REDIS_PORT", &cfg.Redis.Port, 1)
	EnvString("REDIS_PASSWORD", &cfg.Redis.Password)
	EnvIntMin("REDIS_DB", &cfg.Redis.DB, 0)
	EnvString("JWT_SECRET", &cfg.JWT.Secret)
	EnvIntMin("JWT_EXPIRE_HOURS", &cfg.JWT.ExpireHours, 1)
	EnvString("GRPC_CERT_FILE", &cfg.GRPC.CertFile)
	EnvString("GRPC_KEY_FILE", &cfg.GRPC.KeyFile)
	EnvString("GRPC_CA_FILE", &cfg.GRPC.CAFile)
}
