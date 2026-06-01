package auth

import (
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
)

func TestNewTOTPAuthenticator(t *testing.T) {
	auth := NewTOTPAuthenticator()
	assert.NotNil(t, auth)
}

func TestTOTPAuthenticator_GenerateSecret(t *testing.T) {
	auth := NewTOTPAuthenticator()

	secret, err := auth.GenerateSecret()
	assert.NoError(t, err)
	assert.NotEmpty(t, secret)

	secret2, err := auth.GenerateSecret()
	assert.NoError(t, err)
	assert.NotEmpty(t, secret2)

	assert.NotEqual(t, secret, secret2, "两次生成的密钥应该不同")
}

func TestTOTPAuthenticator_GenerateSecret_Length(t *testing.T) {
	auth := NewTOTPAuthenticator()

	secret, err := auth.GenerateSecret()
	assert.NoError(t, err)

	assert.GreaterOrEqual(t, len(secret), 26, "Base32编码的16字节密钥至少26个字符")
}

func TestTOTPAuthenticator_GenerateOTPURL(t *testing.T) {
	auth := NewTOTPAuthenticator()

	secret, err := auth.GenerateSecret()
	assert.NoError(t, err)

	url, err := auth.GenerateOTPURL(secret, "testuser", "Aldux Proxy")
	assert.NoError(t, err)
	assert.NotEmpty(t, url)
	assert.Contains(t, url, "otpauth://totp/")
	assert.Contains(t, url, "testuser")
	assert.Contains(t, url, "Aldux%20Proxy")
}

func TestTOTPAuthenticator_GenerateOTPURL_EmptySecret(t *testing.T) {
	auth := NewTOTPAuthenticator()

	url, err := auth.GenerateOTPURL("", "testuser", "Aldux Proxy")
	assert.NoError(t, err)
	assert.NotEmpty(t, url)
}

func TestTOTPAuthenticator_VerifyCode(t *testing.T) {
	auth := NewTOTPAuthenticator()

	secret, err := auth.GenerateSecret()
	assert.NoError(t, err)

	code, err := auth.GenerateCode(secret)
	assert.NoError(t, err)
	assert.NotEmpty(t, code)

	valid, err := auth.VerifyCode(secret, code)
	assert.NoError(t, err)
	assert.True(t, valid, "生成的验证码应该有效")
}

func TestTOTPAuthenticator_GenerateCode(t *testing.T) {
	auth := NewTOTPAuthenticator()

	secret, err := auth.GenerateSecret()
	assert.NoError(t, err)

	code1, err := auth.GenerateCode(secret)
	assert.NoError(t, err)
	assert.Len(t, code1, 6, "验证码应该是6位数字")
}

func TestTOTPAuthenticator_VerifyCode_InvalidCode(t *testing.T) {
	auth := NewTOTPAuthenticator()

	secret, err := auth.GenerateSecret()
	assert.NoError(t, err)

	valid, err := auth.VerifyCode(secret, "000000")
	assert.NoError(t, err)
	assert.False(t, valid, "无效的验证码应该返回false")
}

func TestTOTPAuthenticator_VerifyCodeWithDrift(t *testing.T) {
	auth := NewTOTPAuthenticator()

	secret, err := auth.GenerateSecret()
	assert.NoError(t, err)

	code, err := auth.GenerateCode(secret)
	assert.NoError(t, err)

	valid, err := auth.VerifyCodeWithDrift(secret, code, 1)
	assert.NoError(t, err)
	assert.True(t, valid)
}

func TestTOTPAuthenticator_VerifyCodeWithDrift_ZeroDrift(t *testing.T) {
	auth := NewTOTPAuthenticator()

	secret, err := auth.GenerateSecret()
	assert.NoError(t, err)

	code, err := auth.GenerateCode(secret)
	assert.NoError(t, err)

	valid, err := auth.VerifyCodeWithDrift(secret, code, 0)
	assert.NoError(t, err)
	assert.True(t, valid)
}

func TestTOTPAuthenticator_VerifyCodeWithDrift_PastCode(t *testing.T) {
	auth := NewTOTPAuthenticator()

	secret := "JBSWY3DPEHPK3PXP"

	pastTime := time.Now().Add(-30 * time.Second)
	code, err := totp.GenerateCode(secret, pastTime)
	assert.NoError(t, err)

	valid, err := auth.VerifyCodeWithDrift(secret, code, 1)
	assert.NoError(t, err)
	assert.True(t, valid, "允许1个时间窗口漂移的验证码应该有效")
}

func TestTOTPAuthenticator_GenerateRecoveryCodes(t *testing.T) {
	auth := NewTOTPAuthenticator()

	codes, err := auth.GenerateRecoveryCodes(5)
	assert.NoError(t, err)
	assert.Len(t, codes, 5)

	for _, code := range codes {
		assert.NotEmpty(t, code)
	}
}

func TestTOTPAuthenticator_GenerateRecoveryCodes_Unique(t *testing.T) {
	auth := NewTOTPAuthenticator()

	codes, err := auth.GenerateRecoveryCodes(10)
	assert.NoError(t, err)

	codeMap := make(map[string]bool)
	for _, code := range codes {
		assert.False(t, codeMap[code], "恢复码应该唯一")
		codeMap[code] = true
	}
}

func TestTOTPAuthenticator_GenerateRecoveryCodes_ZeroCount(t *testing.T) {
	auth := NewTOTPAuthenticator()

	codes, err := auth.GenerateRecoveryCodes(0)
	assert.NoError(t, err)
	assert.Len(t, codes, 0)
}

func TestTOTPAuthenticator_GenerateRecoveryCodes_NegativeCount(t *testing.T) {
	auth := NewTOTPAuthenticator()

	codes, err := auth.GenerateRecoveryCodes(-1)
	assert.NoError(t, err)
	assert.Len(t, codes, 0)
}

func TestGenerateRecoveryCode(t *testing.T) {
	code1, err := generateRecoveryCode()
	assert.NoError(t, err)
	assert.NotEmpty(t, code1)

	code2, err := generateRecoveryCode()
	assert.NoError(t, err)
	assert.NotEmpty(t, code2)

	assert.NotEqual(t, code1, code2)
}

func TestTOTPAuthenticator_FullWorkflow(t *testing.T) {
	auth := NewTOTPAuthenticator()

	secret, err := auth.GenerateSecret()
	assert.NoError(t, err)

	url, err := auth.GenerateOTPURL(secret, "user@example.com", "TestApp")
	assert.NoError(t, err)
	assert.Contains(t, url, "otpauth://totp/")

	code, err := auth.GenerateCode(secret)
	assert.NoError(t, err)

	valid, err := auth.VerifyCode(secret, code)
	assert.NoError(t, err)
	assert.True(t, valid)

	recoveryCodes, err := auth.GenerateRecoveryCodes(10)
	assert.NoError(t, err)
	assert.Len(t, recoveryCodes, 10)
}

func TestTOTPAuthenticator_VerifyCode_WrongSecret(t *testing.T) {
	auth := NewTOTPAuthenticator()

	secret1, _ := auth.GenerateSecret()
	secret2, _ := auth.GenerateSecret()

	code, err := auth.GenerateCode(secret1)
	assert.NoError(t, err)

	valid, err := auth.VerifyCode(secret2, code)
	assert.NoError(t, err)
	assert.False(t, valid)
}

func TestUserTOTPConfig(t *testing.T) {
	config := UserTOTPConfig{
		Enabled: true,
		Secret:  "testsecret",
	}

	assert.True(t, config.Enabled)
	assert.Equal(t, "testsecret", config.Secret)

	config2 := UserTOTPConfig{
		Enabled: false,
		Secret:  "",
	}

	assert.False(t, config2.Enabled)
	assert.Empty(t, config2.Secret)
}
