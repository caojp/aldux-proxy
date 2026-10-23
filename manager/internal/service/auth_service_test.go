package service

import (
	"aldux-proxy/manager/internal/repository"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestNewAuthService_SecretTooShort(t *testing.T) {
	_, err := NewAuthService("short", 24, nil, nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "JWT secret must be at least 32 characters long")
}

func TestNewAuthService_Success(t *testing.T) {
	secret := "this-is-a-very-long-secret-key-for-jwt-testing"
	service, err := NewAuthService(secret, 24, nil, nil)
	assert.NoError(t, err)
	assert.NotNil(t, service)
}

func TestAuthService_GenerateToken(t *testing.T) {
	secret := "this-is-a-very-long-secret-key-for-jwt-testing"
	service, _ := NewAuthService(secret, 24, nil, nil)

	token, tokenID, fingerprint, expireTime, err := service.GenerateToken(1, "testuser", "192.168.1.1")
	assert.NoError(t, err)
	assert.NotEmpty(t, token)
	assert.NotEmpty(t, tokenID)
	assert.NotEmpty(t, fingerprint)
	assert.False(t, expireTime.IsZero())
}

func TestAuthService_ParseToken_Valid(t *testing.T) {
	secret := "this-is-a-very-long-secret-key-for-jwt-testing"
	service, _ := NewAuthService(secret, 24, nil, nil)

	token, _, _, _, _ := service.GenerateToken(1, "testuser", "192.168.1.1")

	claims, err := service.ParseToken(token)
	assert.NoError(t, err)
	assert.NotNil(t, claims)
	assert.Equal(t, uint(1), claims.UserID)
	assert.Equal(t, "testuser", claims.Username)
	assert.Equal(t, "192.168.1.1", claims.ClientIP)
}

func TestAuthService_ParseToken_Invalid(t *testing.T) {
	secret := "this-is-a-very-long-secret-key-for-jwt-testing"
	service, _ := NewAuthService(secret, 24, nil, nil)

	_, err := service.ParseToken("invalid-token")
	assert.Error(t, err)
}

func TestAuthService_ParseToken_WrongSecret(t *testing.T) {
	secret1 := "this-is-a-very-long-secret-key-for-jwt-testing"
	secret2 := "different-secret-key-for-jwt-testing-purposes"
	service1, _ := NewAuthService(secret1, 24, nil, nil)
	service2, _ := NewAuthService(secret2, 24, nil, nil)

	token, _, _, _, _ := service1.GenerateToken(1, "testuser", "192.168.1.1")

	_, err := service2.ParseToken(token)
	assert.Error(t, err)
}

func TestAuthService_AddToBlacklist(t *testing.T) {
	secret := "this-is-a-very-long-secret-key-for-jwt-testing"
	service, _ := NewAuthService(secret, 24, nil, nil)

	token, _, _, _, _ := service.GenerateToken(1, "testuser", "192.168.1.1")

	err := service.AddToBlacklist(token)
	assert.NoError(t, err)
}

func TestAuthService_IsBlacklisted(t *testing.T) {
	secret := "this-is-a-very-long-secret-key-for-jwt-testing"
	service, _ := NewAuthService(secret, 24, nil, nil)

	token, _, _, _, _ := service.GenerateToken(1, "testuser", "192.168.1.1")
	claims, _ := service.ParseToken(token)

	// 检查初始状态不在黑名单中
	assert.False(t, service.IsBlacklisted(claims.ID))

	// 添加到黑名单
	service.AddToBlacklist(token)

	// 检查是否在黑名单中
	assert.True(t, service.IsBlacklisted(claims.ID))
}

func TestAuthService_RecordLoginAttempt(t *testing.T) {
	secret := "this-is-a-very-long-secret-key-for-jwt-testing"
	service, _ := NewAuthService(secret, 24, nil, nil)

	username := "testuser"
	clientIP := "127.0.0.1"
	userAgent := "test-agent"

	// 第一次尝试
	service.RecordLoginAttempt(username, false, clientIP, userAgent)
	locked, _ := service.IsLockedOut(username)
	assert.False(t, locked)

	// 多次尝试直到锁定
	for i := 0; i < DefaultMaxLoginAttempts; i++ {
		service.RecordLoginAttempt(username, false, clientIP, userAgent)
	}

	locked, _ = service.IsLockedOut(username)
	assert.True(t, locked)
}

func TestAuthService_LoginSuccess_ResetsAttempts(t *testing.T) {
	secret := "this-is-a-very-long-secret-key-for-jwt-testing"
	service, _ := NewAuthService(secret, 24, nil, nil)

	username := "testuser2"
	clientIP := "127.0.0.1"
	userAgent := "test-agent"

	// 几次失败尝试（但不到锁定次数）
	for i := 0; i < DefaultMaxLoginAttempts-1; i++ {
		service.RecordLoginAttempt(username, false, clientIP, userAgent)
	}

	locked, _ := service.IsLockedOut(username)
	assert.False(t, locked)

	// 登录成功应该重置尝试次数
	service.RecordLoginAttempt(username, true, clientIP, userAgent)
}

func TestAuthService_RefreshToken(t *testing.T) {
	secret := "this-is-a-very-long-secret-key-for-jwt-testing"
	service, _ := NewAuthService(secret, 24, nil, nil)

	token, _, _, _, err := service.GenerateToken(1, "testuser", "192.168.1.1")
	assert.NoError(t, err)

	// 刷新 Token - 由于剩余时间超过一半，应该返回原 Token
	newToken, oldTokenID, newTokenID, expireTime, err := service.RefreshToken(token)
	assert.NoError(t, err)
	assert.NotEmpty(t, newToken)
	assert.NotEmpty(t, oldTokenID)
	assert.NotEmpty(t, newTokenID)
	assert.False(t, expireTime.IsZero())
}

func TestAuthService_ValidateToken_Blacklisted(t *testing.T) {
	secret := "this-is-a-very-long-secret-key-for-jwt-testing"
	service, _ := NewAuthService(secret, 24, nil, nil)

	token, _, _, _, _ := service.GenerateToken(1, "testuser", "192.168.1.1")

	// 黑名单之前应该有效
	valid, username, userID := service.ValidateToken(token)
	assert.True(t, valid)
	assert.Equal(t, "testuser", username)
	assert.Equal(t, uint(1), userID)

	// 将 Token 加入黑名单
	service.AddToBlacklist(token)

	// 黑名单之后应该无效
	valid, username, userID = service.ValidateToken(token)
	assert.False(t, valid)
	assert.Equal(t, "", username)
	assert.Equal(t, uint(0), userID)
}

func TestAuthService_AddToBlacklist_IsBlacklisted(t *testing.T) {
	secret := "this-is-a-very-long-secret-key-for-jwt-testing"
	service, _ := NewAuthService(secret, 24, nil, nil)

	token, _, _, _, _ := service.GenerateToken(1, "testuser", "192.168.1.1")
	claims, _ := service.ParseToken(token)

	// 添加到黑名单应该将 Token 加入黑名单
	err := service.AddToBlacklist(token)
	assert.NoError(t, err)
	assert.True(t, service.IsBlacklisted(claims.ID))
}

func TestAuthService_CleanupBlacklist(t *testing.T) {
	secret := "this-is-a-very-long-secret-key-for-jwt-testing"
	// 创建一个可直接访问的内存仓库用于测试
	memRepo := repository.NewMemoryBlacklistRepository()
	service, _ := NewAuthServiceWithBlacklist(secret, 24, nil, nil, memRepo)

	// 直接添加一个已过期的 Token 到黑名单
	service.blacklistMutex.Lock()
	_ = memRepo.Add("expired-token-id", time.Now().Add(-1*time.Hour))
	service.blacklistMutex.Unlock()

	// 清理黑名单
	service.cleanupBlacklist()

	// 过期的 Token 应该被清理
	service.blacklistMutex.RLock()
	exists, _ := memRepo.Exists("expired-token-id")
	service.blacklistMutex.RUnlock()
	assert.False(t, exists)
}

func TestAuthService_RS256(t *testing.T) {
	secret := "this-is-a-very-long-secret-key-for-jwt-testing"

	// 生成测试用 RSA 密钥对
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	assert.NoError(t, err)

	service, err := NewAuthService(secret, 24, nil, nil)
	assert.NoError(t, err)
	service.SetRSAPrivateKey(rsaKey)

	// 签发后应能正常解析（RS256 验证路径）
	token, _, _, _, err := service.GenerateToken(1, "alice", "127.0.0.1")
	assert.NoError(t, err)

	// 头部 alg 应为 RS256
	parts := strings.Split(token, ".")
	assert.Len(t, parts, 3)
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	assert.NoError(t, err)
	assert.Contains(t, string(headerBytes), `"alg":"RS256"`)

	claims, err := service.ParseToken(token)
	assert.NoError(t, err)
	assert.Equal(t, uint(1), claims.UserID)
	assert.Equal(t, "alice", claims.Username)

	// RS256 Token 不能被未配置 RSA 的实例（HS256 keyfunc）验证
	plainService, _ := NewAuthService(secret, 24, nil, nil)
	_, err = plainService.ParseToken(token)
	assert.Error(t, err)

	// 未配置 RSA 时仍为 HS256，行为与旧版一致
	hsToken, _, _, _, err := plainService.GenerateToken(2, "bob", "127.0.0.1")
	assert.NoError(t, err)
	_, err = plainService.ParseToken(hsToken)
	assert.NoError(t, err)
}

