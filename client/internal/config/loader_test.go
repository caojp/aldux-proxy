package config

import (
	"os"
	"path/filepath"
	"testing"
)

// clearEnvOverrides 清空 applyEnvOverrides 读取的所有环境变量，
// 否则宿主机上恰好设置的同名变量会干扰文件加载断言。
func clearEnvOverrides(t *testing.T) {
	t.Helper()
	for _, key := range []string{"MANAGER_ADDRESS", "USERNAME", "PASSWORD", "SOCKS_ADDRESS",
		"HTTP_ADDRESS", "TLS_SKIP_VERIFY", "CA_CERT_FILE", "SELECTED_NODE_ID"} {
		t.Setenv(key, "")
	}
}

// 回归用例：配置文件必须按 ClientConfigFile 的 schema 解析。
// 曾出现过 configs/client.yaml 按另一套（未被加载的）结构书写，
// 结果整份文件被静默忽略、客户端退回默认值的情况。
func TestLoadConfigFromFileMapsEveryField(t *testing.T) {
	clearEnvOverrides(t)

	path := filepath.Join(t.TempDir(), "client.yaml")
	content := `
manager:
  address: "https://manager.example:8443"
  username: "alice"
  password: "s3cret"
proxy:
  socks_address: "127.0.0.1:11080"
  http_address: "127.0.0.1:18080"
tls:
  skip_verify: true
  ca_cert_file: "/etc/aldux/ca.crt"
connection:
  selected_node_id: "node-42"
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadConfigFromFile(path)
	if err != nil {
		t.Fatalf("LoadConfigFromFile: %v", err)
	}

	checks := []struct {
		name string
		got  string
		want string
	}{
		{"ManagerAddress", cfg.ManagerAddress, "https://manager.example:8443"},
		{"Username", cfg.Username, "alice"},
		{"Password", cfg.Password, "s3cret"},
		{"SocksAddress", cfg.SocksAddress, "127.0.0.1:11080"},
		{"HTTPAddress", cfg.HTTPAddress, "127.0.0.1:18080"},
		{"CACertFile", cfg.CACertFile, "/etc/aldux/ca.crt"},
		{"SelectedNodeID", cfg.SelectedNodeID, "node-42"},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %q, want %q", c.name, c.got, c.want)
		}
	}
	if !cfg.TLSSkipVerify {
		t.Error("tls.skip_verify: true 应把 TLSSkipVerify 置为 true")
	}
}

// 未知字段（例如历史遗留的 mux / dns / kill_switch 段）必须被安全忽略，
// 而不是让整份配置解析失败。
func TestLoadConfigFromFileIgnoresUnknownSections(t *testing.T) {
	clearEnvOverrides(t)

	path := filepath.Join(t.TempDir(), "client.yaml")
	content := `
manager:
  address: "https://manager.example:8443"
mux:
  enable: true
dns:
  remote_resolve: true
connection:
  selected_node_id: "node-1"
  auto_reconnect: true
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadConfigFromFile(path)
	if err != nil {
		t.Fatalf("LoadConfigFromFile: %v", err)
	}

	if cfg.ManagerAddress != "https://manager.example:8443" {
		t.Errorf("ManagerAddress = %q, want the file value to survive unknown sections", cfg.ManagerAddress)
	}
	if cfg.SelectedNodeID != "node-1" {
		t.Errorf("SelectedNodeID = %q, want %q", cfg.SelectedNodeID, "node-1")
	}
}

func TestLoadConfigFromFileMissingFileReturnsError(t *testing.T) {
	if _, err := LoadConfigFromFile(filepath.Join(t.TempDir(), "nope.yaml")); err == nil {
		t.Error("缺失的配置文件必须返回错误，而不是静默使用默认值")
	}
}

// 随仓库发布的 configs/client.yaml 必须真的能被解析出非默认值。
// 这条用例是本次「配置文件按另一套 schema 书写、整份被静默忽略」的回归防线：
// 一旦有人再改错 schema，manager.address 会退回默认值，用例立刻失败。
func TestShippedClientConfigIsActuallyApplied(t *testing.T) {
	clearEnvOverrides(t)

	path := filepath.Join("..", "..", "..", "configs", "client.yaml")
	if _, err := os.Stat(path); err != nil {
		t.Skipf("随仓库的配置文件不存在，跳过：%v", err)
	}

	cfg, err := LoadConfigFromFile(path)
	if err != nil {
		t.Fatalf("随仓库的 configs/client.yaml 无法解析: %v", err)
	}

	defaults := DefaultConfig()
	if cfg.ManagerAddress == defaults.ManagerAddress {
		t.Errorf("ManagerAddress 仍是默认值 %q —— 说明 configs/client.yaml 的 schema "+
			"与实际加载的结构不一致，整份配置被忽略了", cfg.ManagerAddress)
	}
	if cfg.SocksAddress == defaults.SocksAddress {
		t.Errorf("SocksAddress 仍是默认值 %q，configs/client.yaml 未生效", cfg.SocksAddress)
	}
	if cfg.ManagerAddress == "" || cfg.SocksAddress == "" {
		t.Error("ManagerAddress / SocksAddress 不能为空")
	}
}

// applyEnvOverrides 已改为复用 pkg/config 的共用原语，本用例锁定行为不变。
func TestApplyEnvOverrides(t *testing.T) {
	t.Setenv("MANAGER_ADDRESS", "http://env-manager:8080")
	t.Setenv("USERNAME", "env-user")
	t.Setenv("PASSWORD", "env-pass")
	t.Setenv("SOCKS_ADDRESS", ":31080")
	t.Setenv("HTTP_ADDRESS", ":38080")
	t.Setenv("TLS_SKIP_VERIFY", "1")
	t.Setenv("CA_CERT_FILE", "/env/ca.crt")
	t.Setenv("SELECTED_NODE_ID", "env-node")

	cfg := DefaultConfig()
	applyEnvOverrides(cfg)

	checks := []struct {
		name string
		got  string
		want string
	}{
		{"ManagerAddress", cfg.ManagerAddress, "http://env-manager:8080"},
		{"Username", cfg.Username, "env-user"},
		{"Password", cfg.Password, "env-pass"},
		{"SocksAddress", cfg.SocksAddress, ":31080"},
		{"HTTPAddress", cfg.HTTPAddress, ":38080"},
		{"CACertFile", cfg.CACertFile, "/env/ca.crt"},
		{"SelectedNodeID", cfg.SelectedNodeID, "env-node"},
	}

	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %q, want %q", c.name, c.got, c.want)
		}
	}

	if !cfg.TLSSkipVerify {
		t.Error("TLS_SKIP_VERIFY=1 应把 TLSSkipVerify 置为 true")
	}
}

func TestApplyEnvOverrides_EmptyValuesKeepDefaults(t *testing.T) {
	for _, key := range []string{"MANAGER_ADDRESS", "USERNAME", "PASSWORD", "SOCKS_ADDRESS",
		"HTTP_ADDRESS", "TLS_SKIP_VERIFY", "CA_CERT_FILE", "SELECTED_NODE_ID"} {
		t.Setenv(key, "")
	}

	cfg := DefaultConfig()
	cfg.ManagerAddress = "http://from-default:8080"
	cfg.SocksAddress = ":11080"

	applyEnvOverrides(cfg)

	if cfg.ManagerAddress != "http://from-default:8080" {
		t.Errorf("空环境变量不应覆盖 ManagerAddress, got %q", cfg.ManagerAddress)
	}
	if cfg.SocksAddress != ":11080" {
		t.Errorf("空环境变量不应覆盖 SocksAddress, got %q", cfg.SocksAddress)
	}
	if cfg.TLSSkipVerify {
		t.Error("空环境变量不应把 TLSSkipVerify 置为 true")
	}
}
