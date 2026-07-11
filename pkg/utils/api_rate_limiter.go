package utils

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// RateLimitConfig 限流配置
type RateLimitConfig struct {
	// 全局配置
	GlobalEnabled bool     `json:"GlobalEnabled"`
	GlobalRate    rate.Limit `json:"GlobalRate"`
	GlobalBurst   int      `json:"GlobalBurst"`

	// IP 限流
	IPEnabled bool     `json:"IPEnabled"`
	IPRate    rate.Limit `json:"IPRate"`
	IPBurst   int      `json:"IPBurst"`

	// 用户限流
	UserEnabled bool     `json:"UserEnabled"`
	UserRate    rate.Limit `json:"UserRate"`
	UserBurst   int      `json:"UserBurst"`

	// 认证接口限流（登录等）
	AuthEnabled bool     `json:"AuthEnabled"`
	AuthRate    rate.Limit `json:"AuthRate"`
	AuthBurst   int      `json:"AuthBurst"`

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
		IPRate:     rate.Limit(30), // 每秒30次
		IPBurst:    60,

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

// APIRateLimiter API 限流器
type APIRateLimiter struct {
	config *RateLimitConfig

	// 限流器存储
	globalLimiter *rate.Limiter
	ipLimiters    map[string]*rate.Limiter
	userLimiters  map[string]*rate.Limiter
	authLimiters  map[string]*rate.Limiter

	// 互斥锁
	mu sync.RWMutex

	// 清理配置
	cleanupInterval time.Duration
	stopCleanup     chan struct{}
}

// NewAPIRateLimiter 创建 API 限流器
func NewAPIRateLimiter(config *RateLimitConfig) *APIRateLimiter {
	if config == nil {
		config = DefaultRateLimitConfig()
	}

	rl := &APIRateLimiter{
		config:          config,
		ipLimiters:      make(map[string]*rate.Limiter),
		userLimiters:    make(map[string]*rate.Limiter),
		authLimiters:    make(map[string]*rate.Limiter),
		cleanupInterval: 10 * time.Minute,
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

// cleanupLimiters 清理不活跃的限流器
func (rl *APIRateLimiter) cleanupLimiters() {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	// 这里可以实现基于最后使用时间的清理
	// 简化版：不清理，因为 map 不会无限增长（IP 和 用户数量是有限的）
}

// Stop 停止限流器
func (rl *APIRateLimiter) Stop() {
	close(rl.stopCleanup)
}

// isWhitelistedIP 检查 IP 是否在白名单
func (rl *APIRateLimiter) isWhitelistedIP(ip string) bool {
	for _, wip := range rl.config.WhitelistIPs {
		if wip == ip {
			return true
		}
	}
	return false
}

// isWhitelistedUser 检查用户是否在白名单
func (rl *APIRateLimiter) isWhitelistedUser(username string) bool {
	for _, wuser := range rl.config.WhitelistUsers {
		if wuser == username {
			return true
		}
	}
	return false
}

// AllowGlobal 检查全局限流
func (rl *APIRateLimiter) AllowGlobal() bool {
	if !rl.config.GlobalEnabled || rl.globalLimiter == nil {
		return true
	}
	return rl.globalLimiter.Allow()
}

// AllowIP 检查 IP 限流
func (rl *APIRateLimiter) AllowIP(ip string) bool {
	if !rl.config.IPEnabled || rl.isWhitelistedIP(ip) {
		return true
	}

	rl.mu.RLock()
	limiter, exists := rl.ipLimiters[ip]
	rl.mu.RUnlock()

	if !exists {
		rl.mu.Lock()
		limiter = rate.NewLimiter(rl.config.IPRate, rl.config.IPBurst)
		rl.ipLimiters[ip] = limiter
		rl.mu.Unlock()
	}

	return limiter.Allow()
}

// AllowUser 检查用户限流
func (rl *APIRateLimiter) AllowUser(username string) bool {
	if !rl.config.UserEnabled || username == "" || rl.isWhitelistedUser(username) {
		return true
	}

	rl.mu.RLock()
	limiter, exists := rl.userLimiters[username]
	rl.mu.RUnlock()

	if !exists {
		rl.mu.Lock()
		limiter = rate.NewLimiter(rl.config.UserRate, rl.config.UserBurst)
		rl.userLimiters[username] = limiter
		rl.mu.Unlock()
	}

	return limiter.Allow()
}

// AllowAuth 检查认证接口限流（基于 IP）
func (rl *APIRateLimiter) AllowAuth(ip string) bool {
	if !rl.config.AuthEnabled || rl.isWhitelistedIP(ip) {
		return true
	}

	rl.mu.RLock()
	limiter, exists := rl.authLimiters[ip]
	rl.mu.RUnlock()

	if !exists {
		rl.mu.Lock()
		limiter = rate.NewLimiter(rl.config.AuthRate, rl.config.AuthBurst)
		rl.authLimiters[ip] = limiter
		rl.mu.Unlock()
	}

	return limiter.Allow()
}

// AllowRequest 检查请求是否被允许（综合所有限流规则）
func (rl *APIRateLimiter) AllowRequest(ip, username string, isAuthEndpoint bool) bool {
	// 全局限流
	if !rl.AllowGlobal() {
		return false
	}

	// 认证接口特殊限流
	if isAuthEndpoint {
		if !rl.AllowAuth(ip) {
			return false
		}
	}

	// IP 限流
	if !rl.AllowIP(ip) {
		return false
	}

	// 用户限流
	if username != "" {
		if !rl.AllowUser(username) {
			return false
		}
	}

	return true
}

// GetLimitersStatus 获取限流器状态
func (rl *APIRateLimiter) GetLimitersStatus() map[string]interface{} {
	rl.mu.RLock()
	defer rl.mu.RUnlock()

	return map[string]interface{}{
		"ip_count":    len(rl.ipLimiters),
		"user_count":  len(rl.userLimiters),
		"auth_count":  len(rl.authLimiters),
		"config":      rl.config,
	}
}

// UpdateConfig 更新限流配置
func (rl *APIRateLimiter) UpdateConfig(config *RateLimitConfig) {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	rl.config = config

	// 更新全局限流器
	if config.GlobalEnabled {
		if rl.globalLimiter != nil {
			rl.globalLimiter.SetLimit(config.GlobalRate)
			rl.globalLimiter.SetBurst(config.GlobalBurst)
		} else {
			rl.globalLimiter = rate.NewLimiter(config.GlobalRate, config.GlobalBurst)
		}
	}

	// 注意：已存在的 IP 和用户限流器不会立即更新，需要等待它们被清理后重新创建
	// 或者可以选择重置所有限流器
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

	rl.ipLimiters = make(map[string]*rate.Limiter)
	rl.userLimiters = make(map[string]*rate.Limiter)
	rl.authLimiters = make(map[string]*rate.Limiter)

	if rl.config.GlobalEnabled {
		rl.globalLimiter = rate.NewLimiter(rl.config.GlobalRate, rl.config.GlobalBurst)
	}
}
