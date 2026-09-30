package utils

import (
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"
)

// RateLimitConfig 限流配置
type RateLimitConfig struct {
	// 全局配置
	GlobalEnabled bool       `json:"GlobalEnabled"`
	GlobalRate    rate.Limit `json:"GlobalRate"`
	GlobalBurst   int        `json:"GlobalBurst"`

	// IP 限流
	IPEnabled bool       `json:"IPEnabled"`
	IPRate    rate.Limit `json:"IPRate"`
	IPBurst   int        `json:"IPBurst"`

	// 用户限流
	UserEnabled bool       `json:"UserEnabled"`
	UserRate    rate.Limit `json:"UserRate"`
	UserBurst   int        `json:"UserBurst"`

	// 认证接口限流（登录等）
	AuthEnabled bool       `json:"AuthEnabled"`
	AuthRate    rate.Limit `json:"AuthRate"`
	AuthBurst   int        `json:"AuthBurst"`

	// 白名单
	WhitelistIPs   []string `json:"WhitelistIPs"`
	WhitelistUsers []string `json:"WhitelistUsers"`
}

// DefaultRateLimitConfig 默认限流配置
func DefaultRateLimitConfig() *RateLimitConfig {
	return &RateLimitConfig{
		GlobalEnabled: true,
		GlobalRate:    rate.Limit(100), // 每秒100次
		GlobalBurst:   200,

		IPEnabled: true,
		IPRate:    rate.Limit(30), // 每秒30次
		IPBurst:   60,

		UserEnabled: true,
		UserRate:    rate.Limit(20), // 每秒20次
		UserBurst:   40,

		AuthEnabled: true,
		AuthRate:    rate.Limit(5), // 每秒5次
		AuthBurst:   10,

		WhitelistIPs:   []string{},
		WhitelistUsers: []string{},
	}
}

// defaultCleanupInterval 默认清理周期
const defaultCleanupInterval = 10 * time.Minute

// limiterEntry 一个维度（IP / 用户 / 认证）的限流桶。
//
// lastUsed 用原子整数记录（UnixNano），使每次请求更新「最后使用时间」时
// 无需再抢一次 map 的写锁。
type limiterEntry struct {
	limiter  *rate.Limiter
	lastUsed atomic.Int64
}

func newLimiterEntry(limit rate.Limit, burst int) *limiterEntry {
	entry := &limiterEntry{limiter: rate.NewLimiter(limit, burst)}
	entry.lastUsed.Store(time.Now().UnixNano())
	return entry
}

// APIRateLimiter API 限流器
type APIRateLimiter struct {
	config *RateLimitConfig

	// 限流器存储
	globalLimiter *rate.Limiter
	ipLimiters    map[string]*limiterEntry
	userLimiters  map[string]*limiterEntry
	authLimiters  map[string]*limiterEntry

	// mu 保护 config 与三张限流器表
	mu sync.RWMutex

	// 清理配置
	cleanupInterval time.Duration
	stopCleanup     chan struct{}
	stopOnce        sync.Once
}

// NewAPIRateLimiter 创建 API 限流器
func NewAPIRateLimiter(config *RateLimitConfig) *APIRateLimiter {
	if config == nil {
		config = DefaultRateLimitConfig()
	}

	rl := &APIRateLimiter{
		config:          config,
		ipLimiters:      make(map[string]*limiterEntry),
		userLimiters:    make(map[string]*limiterEntry),
		authLimiters:    make(map[string]*limiterEntry),
		cleanupInterval: defaultCleanupInterval,
		stopCleanup:     make(chan struct{}),
	}

	if config.GlobalEnabled {
		rl.globalLimiter = rate.NewLimiter(config.GlobalRate, config.GlobalBurst)
	}

	// 启动清理 goroutine
	go rl.startCleanup()

	return rl
}

// startCleanup 启动清理过期的限流器
func (rl *APIRateLimiter) startCleanup() {
	ticker := time.NewTicker(rl.cleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			rl.cleanupLimiters()
		case <-rl.stopCleanup:
			return
		}
	}
}

// cleanupLimiters 清理长期未使用的限流器。
//
// IP / 用户维度是按请求动态建桶的，公网环境下 key 的取值空间没有上界，
// 不清理会让三张表随访问过的地址数持续增长。
func (rl *APIRateLimiter) cleanupLimiters() {
	cutoff := time.Now().Add(-rl.cleanupInterval).UnixNano()

	rl.mu.Lock()
	defer rl.mu.Unlock()

	for _, limiters := range []map[string]*limiterEntry{rl.ipLimiters, rl.userLimiters, rl.authLimiters} {
		for key, entry := range limiters {
			if entry.lastUsed.Load() < cutoff {
				delete(limiters, key)
			}
		}
	}
}

// Stop 停止限流器。可重复调用。
func (rl *APIRateLimiter) Stop() {
	rl.stopOnce.Do(func() {
		close(rl.stopCleanup)
	})
}

// allowFrom 取出（必要时创建）key 对应的限流桶，并判定本次请求是否放行。
//
// AllowIP / AllowUser / AllowAuth 三个方法此前各自重复了同一套
// 「RLock 查 → Lock 建 → Allow」流程。
func (rl *APIRateLimiter) allowFrom(limiters map[string]*limiterEntry, key string, limit rate.Limit, burst int) bool {
	rl.mu.RLock()
	entry, exists := limiters[key]
	rl.mu.RUnlock()

	if !exists {
		rl.mu.Lock()
		// 双重检查：加锁期间可能已被其他 goroutine 建好，
		// 直接覆盖会丢掉对方已累积的令牌状态。
		if entry, exists = limiters[key]; !exists {
			entry = newLimiterEntry(limit, burst)
			limiters[key] = entry
		}
		rl.mu.Unlock()
	}

	entry.lastUsed.Store(time.Now().UnixNano())
	return entry.limiter.Allow()
}

// configSnapshot 返回当前配置的只读快照。
//
// UpdateConfig 整体替换 config 指针而非原地修改，因此拿到指针后即可安全读取；
// 直接读 rl.config 则与 UpdateConfig 构成数据竞争。
func (rl *APIRateLimiter) configSnapshot() *RateLimitConfig {
	rl.mu.RLock()
	defer rl.mu.RUnlock()
	return rl.config
}

// isWhitelisted 判断 key 是否在名单中
func isWhitelisted(list []string, key string) bool {
	return slices.Contains(list, key)
}

// AllowGlobal 检查全局限流
func (rl *APIRateLimiter) AllowGlobal() bool {
	cfg := rl.configSnapshot()

	rl.mu.RLock()
	limiter := rl.globalLimiter
	rl.mu.RUnlock()

	if !cfg.GlobalEnabled || limiter == nil {
		return true
	}
	return limiter.Allow()
}

// AllowIP 检查 IP 限流
func (rl *APIRateLimiter) AllowIP(ip string) bool {
	cfg := rl.configSnapshot()
	if !cfg.IPEnabled || isWhitelisted(cfg.WhitelistIPs, ip) {
		return true
	}

	return rl.allowFrom(rl.ipLimiters, ip, cfg.IPRate, cfg.IPBurst)
}

// AllowUser 检查用户限流
func (rl *APIRateLimiter) AllowUser(username string) bool {
	cfg := rl.configSnapshot()
	if !cfg.UserEnabled || username == "" || isWhitelisted(cfg.WhitelistUsers, username) {
		return true
	}

	return rl.allowFrom(rl.userLimiters, username, cfg.UserRate, cfg.UserBurst)
}

// AllowAuth 检查认证接口限流（基于 IP）
func (rl *APIRateLimiter) AllowAuth(ip string) bool {
	cfg := rl.configSnapshot()
	if !cfg.AuthEnabled || isWhitelisted(cfg.WhitelistIPs, ip) {
		return true
	}

	return rl.allowFrom(rl.authLimiters, ip, cfg.AuthRate, cfg.AuthBurst)
}

// AllowRequest 检查请求是否被允许（综合所有限流规则）
func (rl *APIRateLimiter) AllowRequest(ip, username string, isAuthEndpoint bool) bool {
	// 全局限流
	if !rl.AllowGlobal() {
		return false
	}

	// 认证接口特殊限流
	if isAuthEndpoint && !rl.AllowAuth(ip) {
		return false
	}

	// IP 限流
	if !rl.AllowIP(ip) {
		return false
	}

	// 用户限流
	if username != "" && !rl.AllowUser(username) {
		return false
	}

	return true
}

// GetLimitersStatus 获取限流器状态
func (rl *APIRateLimiter) GetLimitersStatus() map[string]interface{} {
	rl.mu.RLock()
	defer rl.mu.RUnlock()

	return map[string]interface{}{
		"ip_count":   len(rl.ipLimiters),
		"user_count": len(rl.userLimiters),
		"auth_count": len(rl.authLimiters),
		"config":     rl.config,
	}
}

// UpdateConfig 更新限流配置
func (rl *APIRateLimiter) UpdateConfig(config *RateLimitConfig) {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	rl.config = config

	// 只调整全局限流器；已存在的 IP / 用户限流桶要等被清理后重建才会用上新参数。
	if !config.GlobalEnabled {
		return
	}
	if rl.globalLimiter == nil {
		rl.globalLimiter = rate.NewLimiter(config.GlobalRate, config.GlobalBurst)
		return
	}

	rl.globalLimiter.SetLimit(config.GlobalRate)
	rl.globalLimiter.SetBurst(config.GlobalBurst)
}

// ResetIPLimiter 重置 IP 限流器
func (rl *APIRateLimiter) ResetIPLimiter(ip string) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	delete(rl.ipLimiters, ip)
}

// ResetUserLimiter 重置用户限流器
func (rl *APIRateLimiter) ResetUserLimiter(username string) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	delete(rl.userLimiters, username)
}

// ResetAll 重置所有限流器
func (rl *APIRateLimiter) ResetAll() {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	rl.ipLimiters = make(map[string]*limiterEntry)
	rl.userLimiters = make(map[string]*limiterEntry)
	rl.authLimiters = make(map[string]*limiterEntry)

	if rl.config.GlobalEnabled {
		rl.globalLimiter = rate.NewLimiter(rl.config.GlobalRate, rl.config.GlobalBurst)
	}
}

// isWhitelistedIP 检查 IP 是否在白名单
func (rl *APIRateLimiter) isWhitelistedIP(ip string) bool {
	return slices.Contains(rl.config.WhitelistIPs, ip)
}

// isWhitelistedUser 检查用户是否在白名单
func (rl *APIRateLimiter) isWhitelistedUser(username string) bool {
	return slices.Contains(rl.config.WhitelistUsers, username)
}
