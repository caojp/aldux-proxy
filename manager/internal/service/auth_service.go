package service

import (
	"crypto/rsa"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"aldux-proxy/manager/internal/repository"

	"github.com/golang-jwt/jwt/v4"
)

const (
	MinJWTSecretLength         = 32
	DefaultMaxLoginAttempts    = 5
	DefaultMaxPermanentLock    = 10
	DefaultLockoutMinutes      = 15
	DefaultBlacklistCleanupMin = 60
)

// SecuritySettings 安全设置（可配置）
type SecuritySettings struct {
	MaxLoginAttempts     int
	MaxPermanentLock     int
	LockoutDuration      time.Duration
	BlacklistCleanupTime time.Duration
}

// AuthService 认证服务
type AuthService struct {
	jwtSecret     []byte
	jwtExpireTime time.Duration
	auditService  *AuditService
	userRepo      repository.UserRepositoryInterface
	settings      SecuritySettings

	// rsaPrivateKey 配置后使用 RS256 非对称签名；为 nil 时回退 HS256。
	// 仅在启动期通过 SetRSAPrivateKey 设置一次，运行期只读。
	rsaPrivateKey *rsa.PrivateKey

	blacklistRepo  repository.BlacklistRepositoryInterface
	blacklistMutex sync.RWMutex

	loginAttempts map[string]*LoginAttempt
	attemptsMutex sync.RWMutex
}

// LoginAttempt 登录尝试记录
type LoginAttempt struct {
	Count        int
	LockoutUntil time.Time
	LastAttempt  time.Time
}

// NewAuthService 创建认证服务
func NewAuthService(jwtSecret string, jwtExpireHours int, auditService *AuditService, userRepo repository.UserRepositoryInterface) (*AuthService, error) {
	// 默认使用内存黑名单存储
	return NewAuthServiceWithBlacklist(jwtSecret, jwtExpireHours, auditService, userRepo, repository.NewMemoryBlacklistRepository())
}

// NewAuthServiceWithBlacklist 创建认证服务（可指定黑名单存储）
func NewAuthServiceWithBlacklist(jwtSecret string, jwtExpireHours int, auditService *AuditService, userRepo repository.UserRepositoryInterface, blacklistRepo repository.BlacklistRepositoryInterface) (*AuthService, error) {
	// 验证密钥长度
	if len(jwtSecret) < MinJWTSecretLength {
		return nil, fmt.Errorf("JWT secret must be at least %d characters long", MinJWTSecretLength)
	}

	if blacklistRepo == nil {
		blacklistRepo = repository.NewMemoryBlacklistRepository()
	}

	as := &AuthService{
		jwtSecret:     []byte(jwtSecret),
		jwtExpireTime: time.Duration(jwtExpireHours) * time.Hour,
		auditService:  auditService,
		userRepo:      userRepo,
		blacklistRepo: blacklistRepo,
		settings: SecuritySettings{
			MaxLoginAttempts:     DefaultMaxLoginAttempts,
			MaxPermanentLock:     DefaultMaxPermanentLock,
			LockoutDuration:      time.Duration(DefaultLockoutMinutes) * time.Minute,
			BlacklistCleanupTime: time.Duration(DefaultBlacklistCleanupMin) * time.Minute,
		},
		loginAttempts: make(map[string]*LoginAttempt),
	}

	// 启动黑名单清理goroutine
	go as.startBlacklistCleanup()

	return as, nil
}

// startBlacklistCleanup 定期清理过期的黑名单Token
func (s *AuthService) startBlacklistCleanup() {
	ticker := time.NewTicker(s.settings.BlacklistCleanupTime)
	defer ticker.Stop()

	for range ticker.C {
		s.cleanupBlacklist()
	}
}

// UpdateSecuritySettings 更新安全设置
func (s *AuthService) UpdateSecuritySettings(maxLoginAttempts, lockoutMinutes int) {
	s.attemptsMutex.Lock()
	defer s.attemptsMutex.Unlock()

	if maxLoginAttempts > 0 {
		s.settings.MaxLoginAttempts = maxLoginAttempts
	}
	if lockoutMinutes > 0 {
		s.settings.LockoutDuration = time.Duration(lockoutMinutes) * time.Minute
	}
}

// cleanupBlacklist 清理过期的黑名单Token
func (s *AuthService) cleanupBlacklist() {
	s.blacklistMutex.Lock()
	defer s.blacklistMutex.Unlock()

	_ = s.blacklistRepo.CleanupExpired()
}

// AddToBlacklist 将Token加入黑名单
func (s *AuthService) AddToBlacklist(tokenString string) error {
	claims, err := s.ParseToken(tokenString)
	if err != nil {
		return err
	}

	s.blacklistMutex.Lock()
	defer s.blacklistMutex.Unlock()

	return s.blacklistRepo.Add(claims.ID, claims.ExpiresAt.Time)
}

// IsBlacklisted 检查Token是否在黑名单中
func (s *AuthService) IsBlacklisted(tokenID string) bool {
	s.blacklistMutex.RLock()
	defer s.blacklistMutex.RUnlock()

	exists, _ := s.blacklistRepo.Exists(tokenID)
	return exists
}

// Claims JWT声明
type Claims struct {
	UserID      uint   `json:"user_id"`
	Username    string `json:"username"`
	Fingerprint string `json:"fp"`
	ClientIP    string `json:"ip"`
	jwt.RegisteredClaims
}

// SetRSAPrivateKey 启用 RS256 非对称签名。仅在启动期调用，运行期只读。
// 配置后签发的 Token 将无法被旧的 HS256 验证逻辑接受，切换前需评估存量 Token 影响。
func (s *AuthService) SetRSAPrivateKey(key *rsa.PrivateKey) {
	s.rsaPrivateKey = key
}

// signingMethod 返回当前生效的签名算法：配置了 RSA 私钥则 RS256，否则 HS256。
func (s *AuthService) signingMethod() jwt.SigningMethod {
	if s.rsaPrivateKey != nil {
		return jwt.SigningMethodRS256
	}
	return jwt.SigningMethodHS256
}

// signingKey 返回当前生效的签名密钥。
func (s *AuthService) signingKey() interface{} {
	if s.rsaPrivateKey != nil {
		return s.rsaPrivateKey
	}
	return s.jwtSecret
}

// GenerateToken 生成JWT Token
func (s *AuthService) GenerateToken(userID uint, username string, clientIP string) (tokenString string, tokenID string, fingerprint string, expireTime time.Time, err error) {
	expireTime = time.Now().Add(s.jwtExpireTime)
	now := time.Now()

	// 生成Token指纹（基于IP和时间）
	tokenFingerprint := generateTokenFingerprint(username, clientIP, now)
	tokenID = generateTokenID()

	claims := &Claims{
		UserID:      userID,
		Username:    username,
		Fingerprint: tokenFingerprint,
		ClientIP:    clientIP,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expireTime),
			IssuedAt:  jwt.NewNumericDate(now),
			Issuer:    "aldux-proxy-manager",
			ID:        tokenID,
		},
	}

	token := jwt.NewWithClaims(s.signingMethod(), claims)
	tokenString, err = token.SignedString(s.signingKey())
	if err != nil {
		return "", "", "", time.Time{}, err
	}

	return tokenString, tokenID, tokenFingerprint, expireTime, nil
}

// generateTokenFingerprint 生成Token指纹
func generateTokenFingerprint(username, clientIP string, issuedAt time.Time) string {
	data := fmt.Sprintf("%s:%s:%d", username, clientIP, issuedAt.UnixNano())
	hash := sha256.Sum256([]byte(data))
	return hex.EncodeToString(hash[:16])
}

// generateTokenID 生成Token ID
func generateTokenID() string {
	now := time.Now().UnixNano()
	return fmt.Sprintf("tkn_%d", now)
}

// ParseToken 解析JWT Token
func (s *AuthService) ParseToken(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		switch token.Method.(type) {
		case *jwt.SigningMethodHMAC:
			return s.jwtSecret, nil
		case *jwt.SigningMethodRSA:
			if s.rsaPrivateKey == nil {
				return nil, errors.New("RSA public key not configured")
			}
			return &s.rsaPrivateKey.PublicKey, nil
		default:
			return nil, errors.New("unexpected signing method")
		}
	})

	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(*Claims); ok && token.Valid {
		return claims, nil
	}

	return nil, errors.New("invalid token")
}

// RefreshToken 刷新Token
func (s *AuthService) RefreshToken(tokenString string) (newToken string, oldTokenID string, newTokenID string, expiresAt time.Time, err error) {
	claims, err := s.ParseToken(tokenString)
	if err != nil {
		return "", "", "", time.Time{}, err
	}

	oldTokenID = claims.ID

	// 检查是否需要刷新 (剩余时间小于一半时才刷新)
	remainingTime := time.Until(claims.ExpiresAt.Time)
	if remainingTime > s.jwtExpireTime/2 {
		return tokenString, oldTokenID, oldTokenID, claims.ExpiresAt.Time, nil
	}

	// 生成新Token
	newToken, newTokenID, _, expiresAt, err = s.GenerateToken(claims.UserID, claims.Username, claims.ClientIP)
	if err != nil {
		return "", "", "", time.Time{}, err
	}
	return newToken, oldTokenID, newTokenID, expiresAt, nil
}

// ValidateAndParse 解析并校验令牌，返回其 claims。
// 中间件需要同时拿到"是否有效"和 claims（会话 ID），此方法把这两件事
// 合并为一次 JWT 解析；此前 ValidateToken + ParseToken 会把同一个 JWT 解两遍。
func (s *AuthService) ValidateAndParse(tokenString string) (*Claims, error) {
	claims, err := s.ParseToken(tokenString)
	if err != nil {
		return nil, err
	}

	// 检查Token是否在黑名单中
	if s.IsBlacklisted(claims.ID) {
		return nil, ErrTokenBlacklisted
	}

	return claims, nil
}

// ValidateToken 验证Token是否有效
func (s *AuthService) ValidateToken(tokenString string) (bool, string, uint) {
	claims, err := s.ValidateAndParse(tokenString)
	if err != nil {
		return false, "", 0
	}

	return true, claims.Username, claims.UserID
}

// GetTokenExpireTime 获取Token过期时间
func (s *AuthService) GetTokenExpireTime(tokenString string) (time.Time, error) {
	claims, err := s.ParseToken(tokenString)
	if err != nil {
		return time.Time{}, err
	}
	return claims.ExpiresAt.Time, nil
}

// RecordLoginAttempt 记录登录尝试
func (s *AuthService) RecordLoginAttempt(username string, success bool, clientIP string, userAgent string) {
	s.attemptsMutex.Lock()
	defer s.attemptsMutex.Unlock()

	now := time.Now()
	attempt, exists := s.loginAttempts[username]

	if !exists {
		attempt = &LoginAttempt{}
		s.loginAttempts[username] = attempt
	}

	// 检查是否在临时锁定期间
	if now.Before(attempt.LockoutUntil) {
		return
	}

	if success {
		// 登录成功，重置尝试次数
		attempt.Count = 0
		attempt.LastAttempt = now

		// 重置数据库中的失败计数
		if s.userRepo != nil {
			if user, err := s.userRepo.GetByUsername(username); err == nil {
				user.FailedLoginCount = 0
				s.userRepo.Update(user)
			}
		}
	} else {
		// 登录失败，增加尝试次数
		attempt.Count++
		attempt.LastAttempt = now

		// 达到最大尝试次数，临时锁定
		if attempt.Count >= s.settings.MaxLoginAttempts && attempt.Count < s.settings.MaxPermanentLock {
			attempt.LockoutUntil = now.Add(s.settings.LockoutDuration)
		}

		// 达到永久锁定阈值，永久禁用账户
		if attempt.Count >= s.settings.MaxPermanentLock && s.userRepo != nil {
			if user, err := s.userRepo.GetByUsername(username); err == nil {
				user.FailedLoginCount = attempt.Count
				user.Locked = true
				nowTime := now
				user.LockedAt = &nowTime
				user.LockReason = fmt.Sprintf("连续登录失败%d次，账户被永久锁定", attempt.Count)
				user.Enabled = false
				s.userRepo.Update(user)

				// 记录审计日志
				if s.auditService != nil {
					s.auditService.LogUserEnable("system", username, clientIP, userAgent, false, true, user.LockReason)
				}
			}
		}

		// 更新数据库中的失败计数
		if s.userRepo != nil {
			if user, err := s.userRepo.GetByUsername(username); err == nil {
				user.FailedLoginCount = attempt.Count
				s.userRepo.Update(user)
			}
		}
	}
}

// IsLockedOut 检查用户是否被锁定
func (s *AuthService) IsLockedOut(username string) (bool, time.Time) {
	s.attemptsMutex.RLock()
	defer s.attemptsMutex.RUnlock()

	attempt, exists := s.loginAttempts[username]
	if !exists {
		return false, time.Time{}
	}

	now := time.Now()
	if now.Before(attempt.LockoutUntil) {
		return true, attempt.LockoutUntil
	}

	// 如果锁定已过期，重置锁定状态
	attempt.LockoutUntil = time.Time{}
	return false, time.Time{}
}

// GetRemainingAttempts 获取剩余登录尝试次数
func (s *AuthService) GetRemainingAttempts(username string) int {
	s.attemptsMutex.RLock()
	defer s.attemptsMutex.RUnlock()

	attempt, exists := s.loginAttempts[username]
	if !exists {
		return s.settings.MaxLoginAttempts
	}

	remaining := s.settings.MaxLoginAttempts - attempt.Count
	if remaining < 0 {
		remaining = 0
	}
	return remaining
}

// IsPermanentlyLocked 检查用户是否被永久锁定
func (s *AuthService) IsPermanentlyLocked(username string) (bool, string) {
	if s.userRepo == nil {
		return false, ""
	}

	user, err := s.userRepo.GetByUsername(username)
	if err != nil {
		return false, ""
	}

	if user.Locked {
		return true, user.LockReason
	}
	return false, ""
}

// UnlockUser 解锁用户
func (s *AuthService) UnlockUser(username string, operator string, clientIP string, userAgent string) error {
	if s.userRepo == nil {
		return fmt.Errorf("user repository not available")
	}

	user, err := s.userRepo.GetByUsername(username)
	if err != nil {
		return err
	}

	user.Locked = false
	user.LockedAt = nil
	user.LockReason = ""
	user.Enabled = true
	user.FailedLoginCount = 0

	if err := s.userRepo.Update(user); err != nil {
		return err
	}

	// 清除内存中的尝试记录
	s.attemptsMutex.Lock()
	delete(s.loginAttempts, username)
	s.attemptsMutex.Unlock()

	// 记录审计日志
	if s.auditService != nil {
		s.auditService.LogUserEnable(operator, username, clientIP, userAgent, true, true, "")
	}

	return nil
}
