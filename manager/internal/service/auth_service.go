package service

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v4"
)

const (
	MinJWTSecretLength = 32
	MaxLoginAttempts   = 5
	LockoutDuration    = 15 * time.Minute
	BlacklistCleanupInterval = 1 * time.Hour
)

// AuthService 认证服务
type AuthService struct {
	jwtSecret     []byte
	jwtExpireTime time.Duration
	auditService  *AuditService

	tokenBlacklist   map[string]time.Time
	blacklistMutex   sync.RWMutex

	loginAttempts   map[string]*LoginAttempt
	attemptsMutex   sync.RWMutex
}

// LoginAttempt 登录尝试记录
type LoginAttempt struct {
	Count        int
	LockoutUntil time.Time
	LastAttempt  time.Time
}

// NewAuthService 创建认证服务
func NewAuthService(jwtSecret string, jwtExpireHours int, auditService *AuditService) (*AuthService, error) {
	// 验证密钥长度
	if len(jwtSecret) < MinJWTSecretLength {
		return nil, fmt.Errorf("JWT secret must be at least %d characters long", MinJWTSecretLength)
	}

	as := &AuthService{
		jwtSecret:      []byte(jwtSecret),
		jwtExpireTime:  time.Duration(jwtExpireHours) * time.Hour,
		auditService:   auditService,
		tokenBlacklist: make(map[string]time.Time),
		loginAttempts:  make(map[string]*LoginAttempt),
	}

	// 启动黑名单清理goroutine
	go as.startBlacklistCleanup()

	return as, nil
}

// startBlacklistCleanup 定期清理过期的黑名单Token
func (s *AuthService) startBlacklistCleanup() {
	ticker := time.NewTicker(BlacklistCleanupInterval)
	defer ticker.Stop()

	for range ticker.C {
		s.cleanupBlacklist()
	}
}

// cleanupBlacklist 清理过期的黑名单Token
func (s *AuthService) cleanupBlacklist() {
	s.blacklistMutex.Lock()
	defer s.blacklistMutex.Unlock()

	now := time.Now()
	for tokenID, expireTime := range s.tokenBlacklist {
		if now.After(expireTime) {
			delete(s.tokenBlacklist, tokenID)
		}
	}
}

// AddToBlacklist 将Token加入黑名单
func (s *AuthService) AddToBlacklist(tokenString string) error {
	claims, err := s.ParseToken(tokenString)
	if err != nil {
		return err
	}

	s.blacklistMutex.Lock()
	defer s.blacklistMutex.Unlock()

	s.tokenBlacklist[claims.ID] = claims.ExpiresAt.Time
	return nil
}

// IsBlacklisted 检查Token是否在黑名单中
func (s *AuthService) IsBlacklisted(tokenID string) bool {
	s.blacklistMutex.RLock()
	defer s.blacklistMutex.RUnlock()

	expireTime, exists := s.tokenBlacklist[tokenID]
	if !exists {
		return false
	}

	// 如果Token已过期，自动从黑名单移除
	if time.Now().After(expireTime) {
		delete(s.tokenBlacklist, tokenID)
		return false
	}

	return true
}

// Claims JWT声明
type Claims struct {
	UserID      uint   `json:"user_id"`
	Username    string `json:"username"`
	Fingerprint string `json:"fp"`
	ClientIP    string `json:"ip"`
	jwt.RegisteredClaims
}

// GenerateToken 生成JWT Token
func (s *AuthService) GenerateToken(userID uint, username string, clientIP string) (string, string, time.Time, error) {
	expireTime := time.Now().Add(s.jwtExpireTime)
	now := time.Now()

	// 生成Token指纹（基于IP和时间）
	tokenFingerprint := generateTokenFingerprint(username, clientIP, now)

	claims := &Claims{
		UserID:      userID,
		Username:    username,
		Fingerprint: tokenFingerprint,
		ClientIP:    clientIP,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expireTime),
			IssuedAt:  jwt.NewNumericDate(now),
			Issuer:    "aldux-proxy-manager",
			ID:        generateTokenID(),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(s.jwtSecret)
	if err != nil {
		return "", "", time.Time{}, err
	}

	return tokenString, tokenFingerprint, expireTime, nil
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
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return s.jwtSecret, nil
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
func (s *AuthService) RefreshToken(tokenString string) (string, time.Time, error) {
	claims, err := s.ParseToken(tokenString)
	if err != nil {
		return "", time.Time{}, err
	}

	// 检查是否需要刷新 (剩余时间小于一半时才刷新)
	remainingTime := time.Until(claims.ExpiresAt.Time)
	if remainingTime > s.jwtExpireTime/2 {
		return tokenString, claims.ExpiresAt.Time, nil
	}

	// 生成新Token
	newToken, _, expiresAt, err := s.GenerateToken(claims.UserID, claims.Username, claims.ClientIP)
	if err != nil {
		return "", time.Time{}, err
	}
	return newToken, expiresAt, nil
}

// ValidateToken 验证Token是否有效
func (s *AuthService) ValidateToken(tokenString string) (bool, string, uint) {
	claims, err := s.ParseToken(tokenString)
	if err != nil {
		return false, "", 0
	}

	// 检查Token是否在黑名单中
	if s.IsBlacklisted(claims.ID) {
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
func (s *AuthService) RecordLoginAttempt(username string, success bool) {
	s.attemptsMutex.Lock()
	defer s.attemptsMutex.Unlock()

	now := time.Now()
	attempt, exists := s.loginAttempts[username]

	if !exists {
		attempt = &LoginAttempt{}
		s.loginAttempts[username] = attempt
	}

	// 检查是否在锁定期间
	if now.Before(attempt.LockoutUntil) {
		return
	}

	if success {
		// 登录成功，重置尝试次数
		attempt.Count = 0
		attempt.LastAttempt = now
	} else {
		// 登录失败，增加尝试次数
		attempt.Count++
		attempt.LastAttempt = now

		// 如果达到最大尝试次数，锁定账户
		if attempt.Count >= MaxLoginAttempts {
			attempt.LockoutUntil = now.Add(LockoutDuration)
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
		return MaxLoginAttempts
	}

	remaining := MaxLoginAttempts - attempt.Count
	if remaining < 0 {
		remaining = 0
	}
	return remaining
}
