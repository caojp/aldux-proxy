package utils

import (
	"testing"
	"time"

	"golang.org/x/time/rate"
)

// tightConfig 返回一个 burst=1 且补充速率为 0 的配置，
// 使第一个请求放行、后续请求必然被拒。
func tightConfig() *RateLimitConfig {
	cfg := DefaultRateLimitConfig()
	cfg.GlobalRate, cfg.GlobalBurst = 0, 1
	cfg.IPRate, cfg.IPBurst = 0, 1
	cfg.UserRate, cfg.UserBurst = 0, 1
	cfg.AuthRate, cfg.AuthBurst = 0, 1
	return cfg
}

func TestAPIRateLimiter_GlobalLimit(t *testing.T) {
	rl := NewAPIRateLimiter(tightConfig())
	defer rl.Stop()

	if !rl.AllowGlobal() {
		t.Fatal("首个请求应放行")
	}
	if rl.AllowGlobal() {
		t.Error("令牌耗尽后应拒绝")
	}
}

func TestAPIRateLimiter_GlobalDisabled(t *testing.T) {
	cfg := tightConfig()
	cfg.GlobalEnabled = false

	rl := NewAPIRateLimiter(cfg)
	defer rl.Stop()

	for i := 0; i < 5; i++ {
		if !rl.AllowGlobal() {
			t.Fatal("全局限流关闭时应始终放行")
		}
	}
}

func TestAPIRateLimiter_IPLimit(t *testing.T) {
	rl := NewAPIRateLimiter(tightConfig())
	defer rl.Stop()

	if !rl.AllowIP("1.1.1.1") {
		t.Fatal("首个请求应放行")
	}
	if rl.AllowIP("1.1.1.1") {
		t.Error("同一 IP 令牌耗尽后应拒绝")
	}
	// 不同 IP 有独立令牌桶
	if !rl.AllowIP("2.2.2.2") {
		t.Error("不同 IP 应各自计数")
	}
}

func TestAPIRateLimiter_UserLimit(t *testing.T) {
	rl := NewAPIRateLimiter(tightConfig())
	defer rl.Stop()

	if !rl.AllowUser("alice") {
		t.Fatal("首个请求应放行")
	}
	if rl.AllowUser("alice") {
		t.Error("同一用户令牌耗尽后应拒绝")
	}

	// 空用户名视为不限流
	for i := 0; i < 5; i++ {
		if !rl.AllowUser("") {
			t.Fatal("空用户名不应限流")
		}
	}
}

func TestAPIRateLimiter_WhitelistBypassesLimit(t *testing.T) {
	cfg := tightConfig()
	cfg.WhitelistIPs = []string{"10.0.0.1"}
	cfg.WhitelistUsers = []string{"admin"}

	rl := NewAPIRateLimiter(cfg)
	defer rl.Stop()

	for i := 0; i < 5; i++ {
		if !rl.AllowIP("10.0.0.1") {
			t.Fatal("白名单 IP 应始终放行")
		}
		if !rl.AllowAuth("10.0.0.1") {
			t.Fatal("白名单 IP 的认证接口应始终放行")
		}
		if !rl.AllowUser("admin") {
			t.Fatal("白名单用户应始终放行")
		}
	}
}

func TestAPIRateLimiter_AuthLimit(t *testing.T) {
	rl := NewAPIRateLimiter(tightConfig())
	defer rl.Stop()

	if !rl.AllowAuth("3.3.3.3") {
		t.Fatal("首个认证请求应放行")
	}
	if rl.AllowAuth("3.3.3.3") {
		t.Error("认证接口令牌耗尽后应拒绝")
	}
}

// AllowRequest 是组合判定：任一维度拒绝即整体拒绝。
func TestAPIRateLimiter_AllowRequestCombinesRules(t *testing.T) {
	t.Run("全局限流优先", func(t *testing.T) {
		rl := NewAPIRateLimiter(tightConfig())
		defer rl.Stop()

		if !rl.AllowRequest("9.9.9.9", "bob", false) {
			t.Fatal("首个请求应放行")
		}
		if rl.AllowRequest("9.9.9.9", "bob", false) {
			t.Error("全局令牌耗尽后应拒绝")
		}
	})

	t.Run("全部放行", func(t *testing.T) {
		cfg := DefaultRateLimitConfig()
		rl := NewAPIRateLimiter(cfg)
		defer rl.Stop()

		if !rl.AllowRequest("8.8.8.8", "carol", true) {
			t.Error("默认配置下首个请求应放行")
		}
	})
}

func TestAPIRateLimiter_GetLimitersStatus(t *testing.T) {
	rl := NewAPIRateLimiter(DefaultRateLimitConfig())
	defer rl.Stop()

	rl.AllowIP("1.1.1.1")
	rl.AllowIP("2.2.2.2")
	rl.AllowUser("alice")
	rl.AllowAuth("3.3.3.3")

	status := rl.GetLimitersStatus()

	for key, want := range map[string]int{"ip_count": 2, "user_count": 1, "auth_count": 1} {
		if got := status[key].(int); got != want {
			t.Errorf("%s = %d, want %d", key, got, want)
		}
	}
	if status["config"] != rl.config {
		t.Error("status 应包含当前配置")
	}
}

// 长期未使用的限流桶必须被清理，否则 IP / 用户维度会随访问量无限增长。
func TestAPIRateLimiter_CleanupLimitersRemovesStale(t *testing.T) {
	rl := NewAPIRateLimiter(DefaultRateLimitConfig())
	defer rl.Stop()

	rl.AllowIP("1.1.1.1")
	rl.AllowUser("alice")
	rl.AllowAuth("2.2.2.2")

	markAllStale(t, rl)
	rl.cleanupLimiters()

	status := rl.GetLimitersStatus()
	for _, key := range []string{"ip_count", "user_count", "auth_count"} {
		if got := status[key].(int); got != 0 {
			t.Errorf("过期限流桶应被清理: %s = %d", key, got)
		}
	}
}

// 仍在活跃使用的限流桶不应被清理。
func TestAPIRateLimiter_CleanupLimitersKeepsFresh(t *testing.T) {
	rl := NewAPIRateLimiter(DefaultRateLimitConfig())
	defer rl.Stop()

	rl.AllowIP("1.1.1.1")

	rl.cleanupLimiters()

	if got := rl.GetLimitersStatus()["ip_count"].(int); got != 1 {
		t.Errorf("活跃限流桶不应被清理: ip_count = %d", got)
	}
}

// markAllStale 把当前所有限流桶的「最后使用时间」拨回到清理阈值之前。
func markAllStale(t *testing.T, rl *APIRateLimiter) {
	t.Helper()

	stale := time.Now().Add(-2 * rl.cleanupInterval).UnixNano()

	rl.mu.RLock()
	defer rl.mu.RUnlock()

	for _, limiters := range []map[string]*limiterEntry{rl.ipLimiters, rl.userLimiters, rl.authLimiters} {
		for _, entry := range limiters {
			entry.lastUsed.Store(stale)
		}
	}
}

func TestAPIRateLimiter_Reset(t *testing.T) {
	rl := NewAPIRateLimiter(DefaultRateLimitConfig())
	defer rl.Stop()

	rl.AllowIP("1.1.1.1")
	rl.ResetIPLimiter("1.1.1.1")
	if got := rl.GetLimitersStatus()["ip_count"].(int); got != 0 {
		t.Errorf("ResetIPLimiter 后 ip_count = %d, want 0", got)
	}

	rl.AllowUser("alice")
	rl.ResetUserLimiter("alice")
	if got := rl.GetLimitersStatus()["user_count"].(int); got != 0 {
		t.Errorf("ResetUserLimiter 后 user_count = %d, want 0", got)
	}

	rl.AllowIP("1.1.1.1")
	rl.AllowUser("alice")
	rl.AllowAuth("2.2.2.2")
	rl.ResetAll()

	status := rl.GetLimitersStatus()
	for _, key := range []string{"ip_count", "user_count", "auth_count"} {
		if got := status[key].(int); got != 0 {
			t.Errorf("ResetAll 后 %s = %d, want 0", key, got)
		}
	}
}

func TestAPIRateLimiter_UpdateConfig(t *testing.T) {
	rl := NewAPIRateLimiter(tightConfig())
	defer rl.Stop()

	if !rl.AllowGlobal() {
		t.Fatal("首个请求应放行")
	}
	if rl.AllowGlobal() {
		t.Fatal("令牌耗尽后应拒绝")
	}

	// 放宽全局限流
	relaxed := DefaultRateLimitConfig()
	relaxed.GlobalRate, relaxed.GlobalBurst = rate.Limit(1000), 1000
	rl.UpdateConfig(relaxed)

	if rl.config != relaxed {
		t.Error("UpdateConfig 应替换配置指针")
	}

	// 桶内令牌已耗尽，需要等新速率补上（1000/s，20ms 足够）
	time.Sleep(20 * time.Millisecond)
	if !rl.AllowGlobal() {
		t.Error("放宽配置并补充令牌后应放行")
	}
}

func TestAPIRateLimiter_UpdateConfigDisablesGlobal(t *testing.T) {
	rl := NewAPIRateLimiter(tightConfig())
	defer rl.Stop()

	disabled := DefaultRateLimitConfig()
	disabled.GlobalEnabled = false
	rl.UpdateConfig(disabled)

	for i := 0; i < 5; i++ {
		if !rl.AllowGlobal() {
			t.Fatal("关闭全局限流后应始终放行")
		}
	}
}

func TestAPIRateLimiter_StopIsIdempotent(t *testing.T) {
	rl := NewAPIRateLimiter(DefaultRateLimitConfig())

	rl.Stop()
	rl.Stop()
	rl.Stop()
}

// 传入 nil 配置时应回退到默认配置，而不是 panic。
func TestNewAPIRateLimiter_NilConfigUsesDefaults(t *testing.T) {
	rl := NewAPIRateLimiter(nil)
	defer rl.Stop()

	if rl.config == nil {
		t.Fatal("nil 配置应回退到默认配置")
	}
	if !rl.AllowRequest("1.1.1.1", "alice", false) {
		t.Error("默认配置下应放行")
	}
}
