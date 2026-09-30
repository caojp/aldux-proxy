package auth

import (
	"crypto/rand"
	"encoding/base32"
	"fmt"
	"time"

	"github.com/pquerna/otp/totp"
)

type TOTPAuthenticator struct{}

func NewTOTPAuthenticator() *TOTPAuthenticator {
	return &TOTPAuthenticator{}
}

func (t *TOTPAuthenticator) GenerateSecret() (string, error) {
	secret := make([]byte, 16)
	_, err := rand.Read(secret)
	if err != nil {
		return "", fmt.Errorf("生成密钥失败: %w", err)
	}
	return base32.StdEncoding.EncodeToString(secret), nil
}

func (t *TOTPAuthenticator) GenerateOTPURL(secret, username, issuer string) (string, error) {
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      issuer,
		AccountName: username,
		Secret:      []byte(secret),
	})
	if err != nil {
		return "", fmt.Errorf("生成URL失败: %w", err)
	}
	return key.String(), nil
}

func (t *TOTPAuthenticator) VerifyCode(secret, code string) (bool, error) {
	valid := totp.Validate(code, secret)
	return valid, nil
}

func (t *TOTPAuthenticator) VerifyCodeWithDrift(secret, code string, allowedDrift int) (bool, error) {
	if allowedDrift <= 0 {
		return t.VerifyCode(secret, code)
	}

	now := time.Now().UTC()
	for i := -allowedDrift; i <= allowedDrift; i++ {
		codeAtTime, err := totp.GenerateCode(secret, now.Add(time.Duration(i)*30*time.Second))
		if err != nil {
			continue
		}
		if codeAtTime == code {
			return true, nil
		}
	}
	return false, nil
}

func (t *TOTPAuthenticator) GenerateCode(secret string) (string, error) {
	return totp.GenerateCode(secret, time.Now().UTC())
}

type UserTOTPConfig struct {
	Enabled bool   `json:"enabled"`
	Secret  string `json:"secret"`
}

func (t *TOTPAuthenticator) GenerateRecoveryCodes(count int) ([]string, error) {
	if count <= 0 {
		return []string{}, nil
	}
	codes := make([]string, 0, count)
	for i := 0; i < count; i++ {
		code, err := generateRecoveryCode()
		if err != nil {
			return nil, err
		}
		codes = append(codes, code)
	}
	return codes, nil
}

func generateRecoveryCode() (string, error) {
	b := make([]byte, 8)
	_, err := rand.Read(b)
	if err != nil {
		return "", err
	}
	return base32.StdEncoding.EncodeToString(b), nil
}
