package service

import (
	"aldux-proxy/manager/internal/model"
	"aldux-proxy/manager/internal/repository"
	"aldux-proxy/pkg/auth"
	"crypto/sha256"
	"encoding/json"
	"fmt"
)

// TOTPService TOTP服务
type TOTPService struct {
	userRepo    repository.UserRepositoryInterface
	auth        *auth.TOTPAuthenticator
	issuer      string
}

// NewTOTPService 创建TOTP服务
func NewTOTPService(userRepo repository.UserRepositoryInterface, issuer string) *TOTPService {
	return &TOTPService{
		userRepo: userRepo,
		auth:     auth.NewTOTPAuthenticator(),
		issuer:   issuer,
	}
}

// GenerateTOTPSecret 生成TOTP密钥（用于设置TOTP）
func (s *TOTPService) GenerateTOTPSecret(userID uint, username string) (secret string, otpURL string, qrCode string, err error) {
	user, err := s.userRepo.GetByID(userID)
	if err != nil {
		return "", "", "", fmt.Errorf("用户不存在: %w", err)
	}

	// 生成新密钥
	secret, err = s.auth.GenerateSecret()
	if err != nil {
		return "", "", "", fmt.Errorf("生成密钥失败: %w", err)
	}

	// 生成OTP URL
	otpURL, err = s.auth.GenerateOTPURL(secret, username, s.issuer)
	if err != nil {
		return "", "", "", fmt.Errorf("生成OTP URL失败: %w", err)
	}

	// 临时存储密钥到用户记录（未验证状态）
	user.TOTPSecret = secret
	user.TOTPVerified = false
	err = s.userRepo.Update(user)
	if err != nil {
		return "", "", "", fmt.Errorf("保存密钥失败: %w", err)
	}

	return secret, otpURL, "", nil
}

// VerifyTOTPSetup 验证TOTP设置并启用
func (s *TOTPService) VerifyTOTPSetup(userID uint, code string) (recoveryCodes []string, err error) {
	user, err := s.userRepo.GetByID(userID)
	if err != nil {
		return nil, fmt.Errorf("用户不存在: %w", err)
	}

	if user.TOTPSecret == "" {
		return nil, fmt.Errorf("未生成TOTP密钥")
	}

	// 验证TOTP码
	valid, err := s.auth.VerifyCodeWithDrift(user.TOTPSecret, code, 1)
	if err != nil || !valid {
		return nil, fmt.Errorf("TOTP验证码无效")
	}

	// 生成恢复码
	recoveryCodes, err = s.auth.GenerateRecoveryCodes(10)
	if err != nil {
		return nil, fmt.Errorf("生成恢复码失败: %w", err)
	}

	// 哈希存储恢复码
	hashedCodes := make([]string, len(recoveryCodes))
	for i, code := range recoveryCodes {
		hashedCodes[i] = hashRecoveryCode(code)
	}

	// 保存恢复码并启用TOTP
	recoveryCodesJSON, _ := json.Marshal(hashedCodes)
	user.RecoveryCodes = string(recoveryCodesJSON)
	user.TOTPEnabled = true
	user.TOTPVerified = true

	err = s.userRepo.Update(user)
	if err != nil {
		return nil, fmt.Errorf("更新用户失败: %w", err)
	}

	return recoveryCodes, nil
}

// DisableTOTP 禁用TOTP
func (s *TOTPService) DisableTOTP(userID uint) error {
	user, err := s.userRepo.GetByID(userID)
	if err != nil {
		return fmt.Errorf("用户不存在: %w", err)
	}

	user.TOTPEnabled = false
	user.TOTPVerified = false
	user.TOTPSecret = ""
	user.RecoveryCodes = ""

	return s.userRepo.Update(user)
}

// VerifyTOTPCode 验证TOTP码（登录时使用）
func (s *TOTPService) VerifyTOTPCode(user *model.User, code string) bool {
	if !user.TOTPEnabled || user.TOTPSecret == "" {
		return true // TOTP未启用，直接通过
	}

	// 检查是否是恢复码
	if s.verifyRecoveryCode(user, code) {
		return true
	}

	// 验证TOTP码
	valid, _ := s.auth.VerifyCodeWithDrift(user.TOTPSecret, code, 1)
	return valid
}

// verifyRecoveryCode 验证恢复码
func (s *TOTPService) verifyRecoveryCode(user *model.User, code string) bool {
	if user.RecoveryCodes == "" {
		return false
	}

	var hashedCodes []string
	err := json.Unmarshal([]byte(user.RecoveryCodes), &hashedCodes)
	if err != nil {
		return false
	}

	codeHash := hashRecoveryCode(code)
	for i, hash := range hashedCodes {
		if hash == codeHash {
			// 移除已使用的恢复码
			hashedCodes = append(hashedCodes[:i], hashedCodes[i+1:]...)
			newCodesJSON, _ := json.Marshal(hashedCodes)
			user.RecoveryCodes = string(newCodesJSON)
			_ = s.userRepo.Update(user)
			return true
		}
	}

	return false
}

// GetTOTPStatus 获取用户TOTP状态
func (s *TOTPService) GetTOTPStatus(userID uint) (enabled bool, verified bool, err error) {
	user, err := s.userRepo.GetByID(userID)
	if err != nil {
		return false, false, fmt.Errorf("用户不存在: %w", err)
	}
	return user.TOTPEnabled, user.TOTPVerified, nil
}

// hashRecoveryCode 哈希恢复码
func hashRecoveryCode(code string) string {
	hash := sha256.Sum256([]byte(code))
	return fmt.Sprintf("%x", hash)
}
