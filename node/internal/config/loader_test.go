package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeConfigFile(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "node.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("写入临时配置文件失败: %v", err)
	}
	return path
}

const sampleConfig = `
node:
  id: "node-042"
  name: "Tokyo Edge"
  manager_address: "manager.internal:50051"
  secret: "s3cret"
  listen_address: ":9443"
  public_address: "edge.example.com"
  websocket_path: "/tunnel"
  location: "JP"
  max_connections: 2048
  max_bandwidth: 500000000
  allowed_origins:
    - "https://example.com"

grpc:
  cert_file: "/etc/aldux/client.crt"
  key_file: "/etc/aldux/client.key"
  ca_file: "/etc/aldux/ca.crt"
  skip_verify: true
`

func TestLoadConfigFromFile_MapsNodeAndGRPCSections(t *testing.T) {
	cfg, err := LoadConfigFromFile(writeConfigFile(t, sampleConfig))
	if err != nil {
		t.Fatalf("LoadConfigFromFile 返回错误: %v", err)
	}

	nodeChecks := map[string]struct{ got, want string }{
		"NodeID":         {cfg.NodeID, "node-042"},
		"NodeName":       {cfg.NodeName, "Tokyo Edge"},
		"ManagerAddress": {cfg.ManagerAddress, "manager.internal:50051"},
		"NodeSecret":     {cfg.NodeSecret, "s3cret"},
		"ListenAddress":  {cfg.ListenAddress, ":9443"},
		"PublicAddress":  {cfg.PublicAddress, "edge.example.com"},
		"WebSocketPath":  {cfg.WebSocketPath, "/tunnel"},
		"Location":       {cfg.Location, "JP"},
	}
	for field, check := range nodeChecks {
		if check.got != check.want {
			t.Errorf("%s = %q, want %q", field, check.got, check.want)
		}
	}

	if cfg.MaxConnections != 2048 {
		t.Errorf("MaxConnections = %d, want 2048", cfg.MaxConnections)
	}
	if cfg.MaxBandwidth != 500000000 {
		t.Errorf("MaxBandwidth = %d, want 500000000", cfg.MaxBandwidth)
	}
	if len(cfg.AllowedOrigins) != 1 || cfg.AllowedOrigins[0] != "https://example.com" {
		t.Errorf("AllowedOrigins = %v, want [https://example.com]", cfg.AllowedOrigins)
	}

	if cfg.GRPC.CertFile != "/etc/aldux/client.crt" {
		t.Errorf("GRPC.CertFile = %q", cfg.GRPC.CertFile)
	}
	if cfg.GRPC.KeyFile != "/etc/aldux/client.key" {
		t.Errorf("GRPC.KeyFile = %q", cfg.GRPC.KeyFile)
	}
	if cfg.GRPC.CAFile != "/etc/aldux/ca.crt" {
		t.Errorf("GRPC.CAFile = %q", cfg.GRPC.CAFile)
	}
	if !cfg.GRPC.SkipVerify {
		t.Error("GRPC.SkipVerify = false, want true")
	}
}

// 配置文件中未提及的动态配置项应保留 DefaultConfig 的取值。
func TestLoadConfigFromFile_KeepsDynamicDefaults(t *testing.T) {
	cfg, err := LoadConfigFromFile(writeConfigFile(t, sampleConfig))
	if err != nil {
		t.Fatalf("LoadConfigFromFile 返回错误: %v", err)
	}

	defaults := DefaultConfig()
	if cfg.HeartbeatInterval != defaults.HeartbeatInterval {
		t.Errorf("HeartbeatInterval = %d, want %d", cfg.HeartbeatInterval, defaults.HeartbeatInterval)
	}
	if cfg.MaxConnectionsPerUser != defaults.MaxConnectionsPerUser {
		t.Errorf("MaxConnectionsPerUser = %d, want %d", cfg.MaxConnectionsPerUser, defaults.MaxConnectionsPerUser)
	}
	if cfg.LogReportInterval != defaults.LogReportInterval {
		t.Errorf("LogReportInterval = %d, want %d", cfg.LogReportInterval, defaults.LogReportInterval)
	}
}

// 配置文件中出现的未知段落（如 tls / logging）不应导致解析失败。
func TestLoadConfigFromFile_IgnoresUnknownSections(t *testing.T) {
	content := sampleConfig + "\ntls:\n  cert_file: /tmp/a.crt\nlogging:\n  level: debug\n"

	cfg, err := LoadConfigFromFile(writeConfigFile(t, content))
	if err != nil {
		t.Fatalf("LoadConfigFromFile 返回错误: %v", err)
	}
	if cfg.NodeID != "node-042" {
		t.Errorf("NodeID = %q, want node-042", cfg.NodeID)
	}
}

func TestLoadConfigFromFile_MissingFileReturnsError(t *testing.T) {
	if _, err := LoadConfigFromFile(filepath.Join(t.TempDir(), "nope.yaml")); err == nil {
		t.Fatal("文件不存在时应返回错误")
	}
}

func TestLoadConfigFromFile_InvalidYAMLReturnsError(t *testing.T) {
	if _, err := LoadConfigFromFile(writeConfigFile(t, "node: [this is not a mapping")); err == nil {
		t.Fatal("YAML 非法时应返回错误")
	}
}

func TestApplyEnvOverrides_OverridesEveryKind(t *testing.T) {
	t.Setenv("NODE_ID", "env-node")
	t.Setenv("NODE_NAME", "Env Node")
	t.Setenv("MANAGER_ADDRESS", "env-manager:50051")
	t.Setenv("NODE_SECRET", "env-secret")
	t.Setenv("LISTEN_ADDRESS", ":7000")
	t.Setenv("PUBLIC_ADDRESS", "env.example.com")
	t.Setenv("WEBSOCKET_PATH", "/envws")
	t.Setenv("LOCATION", "SG")
	t.Setenv("MAX_CONNECTIONS", "77")
	t.Setenv("MAX_BANDWIDTH", "88")
	t.Setenv("GRPC_CERT_FILE", "/env/client.crt")
	t.Setenv("GRPC_KEY_FILE", "/env/client.key")
	t.Setenv("GRPC_CA_FILE", "/env/ca.crt")
	t.Setenv("GRPC_SKIP_VERIFY", "true")

	cfg := DefaultConfig()
	applyEnvOverrides(cfg)

	if cfg.NodeID != "env-node" || cfg.NodeName != "Env Node" {
		t.Errorf("节点标识未被覆盖: %q / %q", cfg.NodeID, cfg.NodeName)
	}
	if cfg.ManagerAddress != "env-manager:50051" || cfg.NodeSecret != "env-secret" {
		t.Errorf("Manager 配置未被覆盖: %q / %q", cfg.ManagerAddress, cfg.NodeSecret)
	}
	if cfg.ListenAddress != ":7000" || cfg.PublicAddress != "env.example.com" {
		t.Errorf("监听配置未被覆盖: %q / %q", cfg.ListenAddress, cfg.PublicAddress)
	}
	if cfg.WebSocketPath != "/envws" || cfg.Location != "SG" {
		t.Errorf("路径/地域未被覆盖: %q / %q", cfg.WebSocketPath, cfg.Location)
	}
	if cfg.MaxConnections != 77 || cfg.MaxBandwidth != 88 {
		t.Errorf("数值配置未被覆盖: %d / %d", cfg.MaxConnections, cfg.MaxBandwidth)
	}
	if cfg.GRPC.CertFile != "/env/client.crt" || cfg.GRPC.KeyFile != "/env/client.key" {
		t.Errorf("gRPC 证书未被覆盖: %q / %q", cfg.GRPC.CertFile, cfg.GRPC.KeyFile)
	}
	if cfg.GRPC.CAFile != "/env/ca.crt" || !cfg.GRPC.SkipVerify {
		t.Errorf("gRPC CA/跳过校验未被覆盖: %q / %v", cfg.GRPC.CAFile, cfg.GRPC.SkipVerify)
	}
}

// 空值与非数字取值都必须保留原配置，不能让配置被清空或置零。
func TestApplyEnvOverrides_IgnoresEmptyAndInvalidValues(t *testing.T) {
	t.Setenv("NODE_ID", "")
	t.Setenv("MAX_CONNECTIONS", "not-a-number")
	t.Setenv("GRPC_SKIP_VERIFY", "")

	cfg := DefaultConfig()
	applyEnvOverrides(cfg)

	if cfg.NodeID != "node-001" {
		t.Errorf("空环境变量不应覆盖: NodeID = %q", cfg.NodeID)
	}
	if cfg.MaxConnections != 1000 {
		t.Errorf("非法数字不应覆盖: MaxConnections = %d", cfg.MaxConnections)
	}
	if cfg.GRPC.SkipVerify {
		t.Error("空环境变量不应把 SkipVerify 置为 true")
	}
}

// GRPC_SKIP_VERIFY 只认 "true" / "1"，其余取值一律为 false。
func TestApplyEnvOverrides_BooleanParsing(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  bool
	}{
		{"true", true},
		{"1", true},
		{"false", false},
		{"0", false},
		{"yes", false},
	} {
		t.Run(tc.value, func(t *testing.T) {
			t.Setenv("GRPC_SKIP_VERIFY", tc.value)

			cfg := DefaultConfig()
			applyEnvOverrides(cfg)

			if cfg.GRPC.SkipVerify != tc.want {
				t.Errorf("GRPC_SKIP_VERIFY=%q -> %v, want %v", tc.value, cfg.GRPC.SkipVerify, tc.want)
			}
		})
	}
}

func TestDefaultConfig_PassesValidation(t *testing.T) {
	if err := DefaultConfig().Validate(); err != nil {
		t.Fatalf("默认配置应通过校验, got: %v", err)
	}
}

func TestConfigValidate_RejectsMissingRequiredFields(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Config)
		want   string
	}{
		{"node id", func(c *Config) { c.NodeID = "  " }, "node ID is required"},
		{"node name", func(c *Config) { c.NodeName = "" }, "node name is required"},
		{"manager", func(c *Config) { c.ManagerAddress = "" }, "manager address is required"},
		{"listen", func(c *Config) { c.ListenAddress = "" }, "listen address is required"},
		{"ws path", func(c *Config) { c.WebSocketPath = "" }, "websocket path is required"},
		{"max conns", func(c *Config) { c.MaxConnections = 0 }, "max connections must be positive"},
		{"heartbeat", func(c *Config) { c.HeartbeatInterval = 0 }, "heartbeat interval must be positive"},
		{"traffic", func(c *Config) { c.TrafficReportInterval = -1 }, "traffic report interval must be positive"},
		{"log", func(c *Config) { c.LogReportInterval = 0 }, "log report interval must be positive"},
		{"per user", func(c *Config) { c.MaxConnectionsPerUser = 0 }, "max connections per user must be positive"},
		{"session", func(c *Config) { c.SessionTimeout = 0 }, "session timeout must be positive"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			tc.mutate(cfg)

			err := cfg.Validate()
			if err == nil {
				t.Fatal("期望校验失败，实际通过")
			}
			if err.Error() != tc.want {
				t.Errorf("错误信息 = %q, want %q", err.Error(), tc.want)
			}
		})
	}
}
