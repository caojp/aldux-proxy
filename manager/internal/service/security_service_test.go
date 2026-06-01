package service

import (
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
