package config

import (
	"os"
	"path/filepath"
	"testing"
)

// writeTempYAML 在临时目录写入一份 YAML 配置，返回其路径。
func writeTempYAML(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("写入临时配置失败: %v", err)
	}
	return path
}

func TestLoadServerConfig_AppliesDefaults(t *testing.T) {
	// 只给一个字段，其余应落到默认值
	path := writeTempYAML(t, "server:\n  listen: \":9999\"\n")

	cfg, err := LoadServerConfig(path)
	if err != nil {
		t.Fatalf("LoadServerConfig 返回错误: %v", err)
	}

	if cfg.Server.Listen != ":9999" {
		t.Errorf("显式配置被覆盖: got %q, want %q", cfg.Server.Listen, ":9999")
	}
	if cfg.Server.WebSocketPath != "/ws" {
		t.Errorf("WebSocketPath 默认值未生效: got %q", cfg.Server.WebSocketPath)
	}
	if cfg.Mux.MaxStreams != 1024 {
		t.Errorf("MaxStreams 默认值未生效: got %d", cfg.Mux.MaxStreams)
	}
	if cfg.Crypto.Algorithm != "aes-256-gcm" {
		t.Errorf("Crypto.Algorithm 默认值未生效: got %q", cfg.Crypto.Algorithm)
	}
}

func TestLoadClientConfig_AppliesDefaults(t *testing.T) {
	path := writeTempYAML(t, "client:\n  socks5_listen: \"127.0.0.1:1081\"\n")

	cfg, err := LoadClientConfig(path)
	if err != nil {
		t.Fatalf("LoadClientConfig 返回错误: %v", err)
	}

	if cfg.Client.SOCKS5Listen != "127.0.0.1:1081" {
		t.Errorf("显式配置被覆盖: got %q", cfg.Client.SOCKS5Listen)
	}
	if cfg.Client.HTTPListen != "127.0.0.1:8080" {
		t.Errorf("HTTPListen 默认值未生效: got %q", cfg.Client.HTTPListen)
	}
	if cfg.Proxy.Mode != "global" {
		t.Errorf("Proxy.Mode 默认值未生效: got %q", cfg.Proxy.Mode)
	}
	if cfg.AutoUpdate.CheckInterval != 24 {
		t.Errorf("AutoUpdate.CheckInterval 默认值未生效: got %d", cfg.AutoUpdate.CheckInterval)
	}
}

func TestLoadManagerConfig_DefaultsThenEnvOverrides(t *testing.T) {
	path := writeTempYAML(t, "server:\n  http_addr: \":8091\"\n")

	// 环境变量应覆盖文件中的值
	t.Setenv("MANAGER_HTTP_ADDR", ":7777")
	t.Setenv("REDIS_PORT", "6380")
	t.Setenv("JWT_EXPIRE_HOURS", "48")

	cfg, err := LoadManagerConfig(path)
	if err != nil {
		t.Fatalf("LoadManagerConfig 返回错误: %v", err)
	}

	if cfg.Server.HTTPAddr != ":7777" {
		t.Errorf("环境变量未覆盖文件配置: got %q, want %q", cfg.Server.HTTPAddr, ":7777")
	}
	if cfg.Redis.Port != 6380 {
		t.Errorf("REDIS_PORT 未生效: got %d", cfg.Redis.Port)
	}
	if cfg.JWT.ExpireHours != 48 {
		t.Errorf("JWT_EXPIRE_HOURS 未生效: got %d", cfg.JWT.ExpireHours)
	}
	// 未被覆盖的字段仍取默认值
	if cfg.Server.GRPCAddr != ":50051" {
		t.Errorf("GRPCAddr 默认值未生效: got %q", cfg.Server.GRPCAddr)
	}
	if cfg.Security.LoginAttempts.MaxAttempts != 5 {
		t.Errorf("MaxAttempts 默认值未生效: got %d", cfg.Security.LoginAttempts.MaxAttempts)
	}
	if cfg.Logging.Format != "text" {
		t.Errorf("Logging.Format 默认值未生效: got %q", cfg.Logging.Format)
	}
}

func TestLoadManagerConfig_InvalidEnvValuesAreIgnored(t *testing.T) {
	path := writeTempYAML(t, "server:\n  http_addr: \":8091\"\n")

	// 非法端口 / 负数不应覆盖默认值
	t.Setenv("REDIS_PORT", "not-a-number")
	t.Setenv("REDIS_DB", "-1")
	t.Setenv("JWT_EXPIRE_HOURS", "abc")

	cfg, err := LoadManagerConfig(path)
	if err != nil {
		t.Fatalf("LoadManagerConfig 返回错误: %v", err)
	}

	if cfg.Redis.Port != 6379 {
		t.Errorf("非法 REDIS_PORT 应保留默认值, got %d", cfg.Redis.Port)
	}
	if cfg.Redis.DB != 0 {
		t.Errorf("负数 REDIS_DB 应被忽略, got %d", cfg.Redis.DB)
	}
	if cfg.JWT.ExpireHours != 24 {
		t.Errorf("非法 JWT_EXPIRE_HOURS 应保留默认值, got %d", cfg.JWT.ExpireHours)
	}
}

func TestLoadYAML_MissingFileReturnsError(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist.yaml")

	if _, err := LoadServerConfig(missing); err == nil {
		t.Error("加载不存在的文件应返回错误")
	}
	if _, err := LoadClientConfig(missing); err == nil {
		t.Error("加载不存在的文件应返回错误")
	}
	if _, err := LoadManagerConfig(missing); err == nil {
		t.Error("加载不存在的文件应返回错误")
	}
}

func TestLoadYAML_InvalidYAMLReturnsError(t *testing.T) {
	// 缩进错误会导致 Unmarshal 失败
	path := writeTempYAML(t, "server:\n\tlisten: bad-tab-indent\n")

	if _, err := LoadServerConfig(path); err == nil {
		t.Error("非法 YAML 应返回错误")
	}
}
