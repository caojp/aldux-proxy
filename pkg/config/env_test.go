package config

import "testing"

func TestEnvString(t *testing.T) {
	t.Setenv("TEST_ENV_STRING", "from-env")
	dst := "original"
	EnvString("TEST_ENV_STRING", &dst)
	if dst != "from-env" {
		t.Errorf("非空环境变量应覆盖: got %q", dst)
	}

	t.Setenv("TEST_ENV_STRING", "")
	dst = "original"
	EnvString("TEST_ENV_STRING", &dst)
	if dst != "original" {
		t.Errorf("空环境变量应保留原值: got %q", dst)
	}
}

func TestEnvInt64(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		initial int64
		want    int64
	}{
		{"合法值覆盖", "4096", 100, 4096},
		{"负值同样接受（与旧实现一致）", "-1", 100, -1},
		{"非法值保留原值", "abc", 100, 100},
		{"空值保留原值", "", 100, 100},
		{"超出 int64 范围保留原值", "99999999999999999999", 100, 100},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TEST_ENV_INT64", tc.value)

			dst := tc.initial
			EnvInt64("TEST_ENV_INT64", &dst)

			if dst != tc.want {
				t.Errorf("EnvInt64(%q) = %d, want %d", tc.value, dst, tc.want)
			}
		})
	}
}

// EnvIntMin 替代了旧实现里三处手写的下界判断（port > 0 / db >= 0 / hours > 0），
// 本用例锁定其下界语义。
func TestEnvIntMin(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		min     int
		initial int
		want    int
	}{
		{"高于下界覆盖", "8080", 1, 99, 8080},
		{"恰好等于下界覆盖", "1", 1, 99, 1},
		{"低于下界保留原值", "0", 1, 99, 99},
		{"负值低于下界保留原值", "-5", 1, 99, 99},
		{"下界为 0 时接受 0", "0", 0, 99, 0},
		{"非法值保留原值", "abc", 1, 99, 99},
		{"空值保留原值", "", 1, 99, 99},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TEST_ENV_INT_MIN", tc.value)

			dst := tc.initial
			EnvIntMin("TEST_ENV_INT_MIN", &dst, tc.min)

			if dst != tc.want {
				t.Errorf("EnvIntMin(%q, min=%d) = %d, want %d", tc.value, tc.min, dst, tc.want)
			}
		})
	}
}

func TestEnvBool(t *testing.T) {
	tests := []struct {
		value string
		want  bool
	}{
		{"true", true},
		{"1", true},
		{"false", false},
		{"0", false},
		{"TRUE", false}, // 旧实现只认小写 true，大写视为 false
		{"yes", false},
	}

	for _, tc := range tests {
		t.Run(tc.value, func(t *testing.T) {
			t.Setenv("TEST_ENV_BOOL", tc.value)

			// 初值取 true，确保 "false" / "0" / "yes" 确实把它改成了 false。
			dst := true
			EnvBool("TEST_ENV_BOOL", &dst)

			if dst != tc.want {
				t.Errorf("EnvBool(%q) = %v, want %v", tc.value, dst, tc.want)
			}
		})
	}

	t.Setenv("TEST_ENV_BOOL", "")
	dst := true
	EnvBool("TEST_ENV_BOOL", &dst)
	if !dst {
		t.Error("空环境变量不应覆盖 dst")
	}
}

// 回归用例：applyEnvOverrides 原本是三段手写判断（port > 0 / db >= 0 / hours > 0），
// 改用 EnvIntMin 后必须保持完全相同的接受/拒绝语义。
func TestApplyEnvOverrides_ManagerIntBounds(t *testing.T) {
	t.Setenv("REDIS_PORT", "0")       // 旧实现：port > 0 不满足 → 拒绝
	t.Setenv("REDIS_DB", "0")         // 旧实现：db >= 0 满足 → 接受
	t.Setenv("JWT_EXPIRE_HOURS", "0") // 旧实现：hours > 0 不满足 → 拒绝

	cfg := &ManagerConfig{}
	cfg.Redis.Port = 6379
	cfg.Redis.DB = 5
	cfg.JWT.ExpireHours = 72

	applyEnvOverrides(cfg)

	if cfg.Redis.Port != 6379 {
		t.Errorf("REDIS_PORT=0 应被拒绝，got %d", cfg.Redis.Port)
	}
	if cfg.Redis.DB != 0 {
		t.Errorf("REDIS_DB=0 应被接受，got %d", cfg.Redis.DB)
	}
	if cfg.JWT.ExpireHours != 72 {
		t.Errorf("JWT_EXPIRE_HOURS=0 应被拒绝，got %d", cfg.JWT.ExpireHours)
	}
}
