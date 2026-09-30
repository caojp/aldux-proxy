package service

import (
	"aldux-proxy/manager/internal/repository"
	"encoding/json"
	"fmt"
	"time"
)

// 密码长度下限。
//
// 此前 6 与 8 这两个数字硬编码在 ValidatePassword、defaultPasswordValidation、
// strongPasswordValidation 三处，改一处很容易漏掉另外两处，导致校验规则不一致。
const (
	// MinPasswordLength 未启用强密码策略时的最短长度。
	MinPasswordLength = 6
	// MinStrongPasswordLength 启用强密码策略时的最短长度。
	MinStrongPasswordLength = 8
)

// SecurityConfig 安全配置
type SecurityConfig struct {
	JWTExpireHours        int      `json:"jwt_expire_hours"`
	MaxLoginAttempts      int      `json:"max_login_attempts"`
	LockoutMinutes        int      `json:"lockout_minutes"`
	SessionTimeoutMinutes int      `json:"session_timeout_minutes"`
	RequireStrongPassword bool     `json:"require_strong_password"`
	IPWhitelistEnabled    bool     `json:"ip_whitelist_enabled"`
	IPWhitelist           []string `json:"ip_whitelist"`
}

// DefaultSecurityConfig 默认安全配置
func DefaultSecurityConfig() *SecurityConfig {
	return &SecurityConfig{
		JWTExpireHours:        24,
		MaxLoginAttempts:      5,
		LockoutMinutes:        15,
		SessionTimeoutMinutes: 30,
		RequireStrongPassword: true,
		IPWhitelistEnabled:    false,
		IPWhitelist:           []string{},
	}
}

// SecurityService 安全服务
type SecurityService struct {
	configRepo repository.SystemConfigRepositoryInterface
	configKey  string
}

// NewSecurityService 创建安全服务
func NewSecurityService(configRepo repository.SystemConfigRepositoryInterface) *SecurityService {
	return &SecurityService{
		configRepo: configRepo,
		configKey:  "security_config",
	}
}

// GetConfig 获取安全配置
func (s *SecurityService) GetConfig() (*SecurityConfig, error) {
	value, err := s.configRepo.Get(s.configKey)
	if err != nil {
		// 如果配置不存在，返回默认配置
		if err.Error() == "record not found" {
			return DefaultSecurityConfig(), nil
		}
		return nil, err
	}

	var config SecurityConfig
	err = json.Unmarshal([]byte(value), &config)
	if err != nil {
		// 如果解析失败，返回默认配置
		return DefaultSecurityConfig(), nil
	}

	return &config, nil
}

// UpdateConfig 更新安全配置
func (s *SecurityService) UpdateConfig(config *SecurityConfig) error {
	// 验证配置
	if config.JWTExpireHours <= 0 {
		config.JWTExpireHours = 24
	}
	if config.MaxLoginAttempts <= 0 {
		config.MaxLoginAttempts = 5
	}
	if config.LockoutMinutes <= 0 {
		config.LockoutMinutes = 15
	}
	if config.SessionTimeoutMinutes <= 0 {
		config.SessionTimeoutMinutes = 30
	}

	value, err := json.Marshal(config)
	if err != nil {
		return err
	}

	return s.configRepo.Set(s.configKey, string(value))
}

// GetIntConfig 获取整数配置
func (s *SecurityService) GetIntConfig(key string, defaultValue int) int {
	config, err := s.GetConfig()
	if err != nil {
		return defaultValue
	}

	switch key {
	case "jwt_expire_hours":
		return config.JWTExpireHours
	case "max_login_attempts":
		return config.MaxLoginAttempts
	case "lockout_minutes":
		return config.LockoutMinutes
	case "session_timeout_minutes":
		return config.SessionTimeoutMinutes
	default:
		return defaultValue
	}
}

// GetBoolConfig 获取布尔配置
func (s *SecurityService) GetBoolConfig(key string, defaultValue bool) bool {
	config, err := s.GetConfig()
	if err != nil {
		return defaultValue
	}

	switch key {
	case "require_strong_password":
		return config.RequireStrongPassword
	case "ip_whitelist_enabled":
		return config.IPWhitelistEnabled
	default:
		return defaultValue
	}
}

// IsIPWhitelisted 检查IP是否在白名单中
func (s *SecurityService) IsIPWhitelisted(ip string) bool {
	config, err := s.GetConfig()
	if err != nil {
		return false
	}

	if !config.IPWhitelistEnabled {
		return true // 如果白名单未启用，允许所有IP
	}

	for _, whitelistIP := range config.IPWhitelist {
		if whitelistIP == ip {
			return true
		}
	}

	return false
}

// ValidatePassword 验证密码强度
func (s *SecurityService) ValidatePassword(password string) (bool, string) {
	config, err := s.GetConfig()
	if err != nil || !config.RequireStrongPassword {
		// 获取配置失败、或未要求强密码时，退化为默认（仅校验长度）策略
		return s.defaultPasswordValidation(password)
	}

	return s.strongPasswordValidation(password)
}

// defaultPasswordValidation 默认密码验证
func (s *SecurityService) defaultPasswordValidation(password string) (bool, string) {
	if len(password) < MinPasswordLength {
		return false, fmt.Sprintf("密码长度不能少于%d位", MinPasswordLength)
	}
	return true, ""
}

// strongPasswordValidation 强密码验证
func (s *SecurityService) strongPasswordValidation(password string) (bool, string) {
	if len(password) < MinStrongPasswordLength {
		return false, fmt.Sprintf("密码长度不能少于%d位", MinStrongPasswordLength)
	}

	hasUpper := false
	hasLower := false
	hasDigit := false
	hasSpecial := false

	for _, c := range password {
		switch {
		case c >= 'A' && c <= 'Z':
			hasUpper = true
		case c >= 'a' && c <= 'z':
			hasLower = true
		case c >= '0' && c <= '9':
			hasDigit = true
		default:
			hasSpecial = true
		}
	}

	if !hasUpper {
		return false, "密码必须包含大写字母"
	}
	if !hasLower {
		return false, "密码必须包含小写字母"
	}
	if !hasDigit {
		return false, "密码必须包含数字"
	}
	if !hasSpecial {
		return false, "密码必须包含特殊字符"
	}

	return true, ""
}

// GetJWTExpireDuration 获取JWT过期时间
func (s *SecurityService) GetJWTExpireDuration() time.Duration {
	hours := s.GetIntConfig("jwt_expire_hours", 24)
	return time.Duration(hours) * time.Hour
}

// GetLockoutDuration 获取锁定时间
func (s *SecurityService) GetLockoutDuration() time.Duration {
	minutes := s.GetIntConfig("lockout_minutes", 15)
	return time.Duration(minutes) * time.Minute
}

// GetMaxLoginAttempts 获取最大登录尝试次数
func (s *SecurityService) GetMaxLoginAttempts() int {
	return s.GetIntConfig("max_login_attempts", 5)
}
