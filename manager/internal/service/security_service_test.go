package service

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"gorm.io/gorm"
)

// MockSystemConfigRepository 模拟系统配置仓库
type MockSystemConfigRepository struct {
	mock.Mock
}

func (m *MockSystemConfigRepository) Get(key string) (string, error) {
	args := m.Called(key)
	return args.String(0), args.Error(1)
}

func (m *MockSystemConfigRepository) Set(key, value string) error {
	args := m.Called(key, value)
	return args.Error(0)
}

func (m *MockSystemConfigRepository) GetAll() (map[string]string, error) {
	args := m.Called()
	return args.Get(0).(map[string]string), args.Error(1)
}

func TestDefaultSecurityConfig(t *testing.T) {
	config := DefaultSecurityConfig()

	assert.NotNil(t, config)
	assert.Equal(t, 24, config.JWTExpireHours)
	assert.Equal(t, 5, config.MaxLoginAttempts)
	assert.Equal(t, 15, config.LockoutMinutes)
	assert.Equal(t, 30, config.SessionTimeoutMinutes)
	assert.True(t, config.RequireStrongPassword)
	assert.False(t, config.IPWhitelistEnabled)
	assert.Empty(t, config.IPWhitelist)
}

func TestSecurityService_GetConfig_Default(t *testing.T) {
	mockRepo := new(MockSystemConfigRepository)
	mockRepo.On("Get", "security_config").Return("", gorm.ErrRecordNotFound)

	service := NewSecurityService(mockRepo)
	config, err := service.GetConfig()

	assert.NoError(t, err)
	assert.NotNil(t, config)
	assert.Equal(t, 24, config.JWTExpireHours)
	mockRepo.AssertExpectations(t)
}

func TestSecurityService_UpdateConfig_Validation(t *testing.T) {
	mockRepo := new(MockSystemConfigRepository)
	mockRepo.On("Set", "security_config", mock.Anything).Return(nil)

	service := NewSecurityService(mockRepo)

	// 测试无效值的修正
	config := &SecurityConfig{
		JWTExpireHours:        0,
		MaxLoginAttempts:      0,
		LockoutMinutes:        0,
		SessionTimeoutMinutes: 0,
	}

	err := service.UpdateConfig(config)

	assert.NoError(t, err)
	assert.Equal(t, 24, config.JWTExpireHours)
	assert.Equal(t, 5, config.MaxLoginAttempts)
	assert.Equal(t, 15, config.LockoutMinutes)
	assert.Equal(t, 30, config.SessionTimeoutMinutes)
	mockRepo.AssertExpectations(t)
}

func TestSecurityService_ValidatePassword_Default_Strong(t *testing.T) {
	mockRepo := new(MockSystemConfigRepository)
	mockRepo.On("Get", "security_config").Return("", gorm.ErrRecordNotFound)

	service := NewSecurityService(mockRepo)

	tests := []struct {
		name     string
		password string
		want     bool
	}{
		{"empty password", "", false},
		{"too short", "Pass1!", false},
		{"valid strong password", "Password1!", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := service.ValidatePassword(tt.password)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSecurityService_IsIPWhitelisted_Disabled(t *testing.T) {
	mockRepo := new(MockSystemConfigRepository)
	mockRepo.On("Get", "security_config").Return("", gorm.ErrRecordNotFound)

	service := NewSecurityService(mockRepo)

	// 白名单未启用时，所有IP都应该被允许
	assert.True(t, service.IsIPWhitelisted("192.168.1.1"))
	assert.True(t, service.IsIPWhitelisted("10.0.0.1"))
}

func TestSecurityService_GetJWTExpireDuration(t *testing.T) {
	mockRepo := new(MockSystemConfigRepository)
	mockRepo.On("Get", "security_config").Return("", gorm.ErrRecordNotFound)

	service := NewSecurityService(mockRepo)
	duration := service.GetJWTExpireDuration()

	assert.Equal(t, 24, int(duration.Hours()))
}

func TestSecurityService_GetLockoutDuration(t *testing.T) {
	mockRepo := new(MockSystemConfigRepository)
	mockRepo.On("Get", "security_config").Return("", gorm.ErrRecordNotFound)

	service := NewSecurityService(mockRepo)
	duration := service.GetLockoutDuration()

	assert.Equal(t, 15, int(duration.Minutes()))
}

func TestSecurityService_GetMaxLoginAttempts(t *testing.T) {
	mockRepo := new(MockSystemConfigRepository)
	mockRepo.On("Get", "security_config").Return("", gorm.ErrRecordNotFound)

	service := NewSecurityService(mockRepo)
	attempts := service.GetMaxLoginAttempts()

	assert.Equal(t, 5, attempts)
}

func TestSecurityService_strongPasswordValidation(t *testing.T) {
	mockRepo := new(MockSystemConfigRepository)
	service := NewSecurityService(mockRepo)

	tests := []struct {
		name     string
		password string
		want     bool
	}{
		{"too short", "Pass1!", false},
		{"no uppercase", "password1!", false},
		{"no lowercase", "PASSWORD1!", false},
		{"no number", "Password!", false},
		{"no special", "Password1", false},
		{"valid strong password", "Password1!", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := service.strongPasswordValidation(tt.password)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestPasswordLengthConstants 固化密码长度下限这一契约。
// 此前 6 与 8 硬编码在三处，此处确保常量值不被误改。
func TestPasswordLengthConstants(t *testing.T) {
	assert.Equal(t, 6, MinPasswordLength)
	assert.Equal(t, 8, MinStrongPasswordLength)
	assert.Less(t, MinPasswordLength, MinStrongPasswordLength)
}

// TestSecurityService_ValidatePassword_WeakPolicy 未启用强密码策略时只校验长度，
// 且长度下限应为 MinPasswordLength 而非强密码的 MinStrongPasswordLength。
func TestSecurityService_ValidatePassword_WeakPolicy(t *testing.T) {
	mockRepo := new(MockSystemConfigRepository)
	mockRepo.On("Get", "security_config").
		Return(`{"require_strong_password": false}`, nil)

	service := NewSecurityService(mockRepo)

	// 恰好 MinPasswordLength 位：通过（且不含大小写/数字/特殊字符要求）
	ok, msg := service.ValidatePassword(strings.Repeat("a", MinPasswordLength))
	assert.True(t, ok, "弱策略下 %d 位纯小写密码应通过", MinPasswordLength)
	assert.Empty(t, msg)

	// 少一位：拒绝，且提示中出现该长度
	ok, msg = service.ValidatePassword(strings.Repeat("a", MinPasswordLength-1))
	assert.False(t, ok)
	assert.Contains(t, msg, strconv.Itoa(MinPasswordLength))
}

// TestSecurityService_ValidatePassword_StrongPolicyBoundary 强策略下长度下限为 MinStrongPasswordLength。
func TestSecurityService_ValidatePassword_StrongPolicyBoundary(t *testing.T) {
	mockRepo := new(MockSystemConfigRepository)
	mockRepo.On("Get", "security_config").
		Return(`{"require_strong_password": true}`, nil)

	service := NewSecurityService(mockRepo)

	// 恰好 MinStrongPasswordLength 位且满足复杂度：通过
	strong := strings.Repeat("a", MinStrongPasswordLength-3) + "A1!"
	ok, _ := service.ValidatePassword(strong)
	assert.True(t, ok, "%d 位且满足复杂度应通过", MinStrongPasswordLength)

	// 少一位：即使满足复杂度也应因长度被拒
	short := strings.Repeat("a", MinStrongPasswordLength-4) + "A1!"
	ok, msg := service.ValidatePassword(short)
	assert.False(t, ok)
	assert.Contains(t, msg, strconv.Itoa(MinStrongPasswordLength))
}
