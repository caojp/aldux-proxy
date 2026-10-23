package service

import (
	"aldux-proxy/manager/internal/model"
	"aldux-proxy/manager/internal/repository"
	"errors"
	"fmt"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// UserService 用户服务
type UserService struct {
	userRepo repository.UserRepositoryInterface
	connRepo repository.ConnectionRepositoryInterface
	nodeRepo repository.NodeRepositoryInterface
}

// NewUserService 创建用户服务
func NewUserService(
	userRepo repository.UserRepositoryInterface,
	connRepo repository.ConnectionRepositoryInterface,
	nodeRepo repository.NodeRepositoryInterface,
) *UserService {
	return &UserService{
		userRepo: userRepo,
		connRepo: connRepo,
		nodeRepo: nodeRepo,
	}
}

// CreateUser 创建用户（默认角色）
func (s *UserService) CreateUser(username, password string, trafficTotal int64, expiresAt time.Time) (*model.User, error) {
	return s.CreateUserWithRole(username, password, model.RoleUser, trafficTotal, expiresAt)
}

// CreateUserWithRole 创建用户（指定角色）
func (s *UserService) CreateUserWithRole(username, password, role string, trafficTotal int64, expiresAt time.Time) (*model.User, error) {
	// 检查用户名是否存在
	existing, err := s.userRepo.GetByUsername(username)
	if err == nil && existing != nil {
		return nil, errors.New("用户名已存在")
	}

	// 验证角色有效性
	if role != model.RoleAdmin && role != model.RoleUser && role != model.RoleViewer {
		role = model.RoleUser // 默认角色
	}

	// 密码哈希
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("密码加密失败: %w", err)
	}

	user := &model.User{
		Username:     username,
		PasswordHash: string(passwordHash),
		Role:         role,
		TrafficTotal: trafficTotal,
		TrafficUsed:  0,
		Enabled:      true,
		ExpiresAt:    expiresAt,
	}

	if err := s.userRepo.Create(user); err != nil {
		return nil, fmt.Errorf("创建用户失败: %w", err)
	}

	return user, nil
}

// UpdateUser 更新用户
func (s *UserService) UpdateUser(user *model.User) error {
	return s.userRepo.Update(user)
}

// DeleteUser 删除用户
func (s *UserService) DeleteUser(id uint) error {
	return s.userRepo.Delete(id)
}

// GetUserByUsername 根据用户名获取用户
func (s *UserService) GetUserByUsername(username string) (*model.User, error) {
	return s.userRepo.GetByUsername(username)
}

// GetUserByID 根据ID获取用户
func (s *UserService) GetUserByID(id uint) (*model.User, error) {
	return s.userRepo.GetByID(id)
}

// ListUsers 获取用户列表
func (s *UserService) ListUsers(page, pageSize int) ([]*model.User, int64, error) {
	return s.userRepo.List(page, pageSize)
}

// VerifyPassword 验证密码
func (s *UserService) VerifyPassword(username, password string) (*model.User, error) {
	user, err := s.userRepo.GetByUsername(username)
	if err != nil {
		return nil, errors.New("用户不存在")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, errors.New("密码错误")
	}

	if !user.Enabled {
		return nil, errors.New("用户已被禁用")
	}

	if user.IsExpired() {
		return nil, errors.New("用户账号已过期")
	}

	return user, nil
}

// ChangePassword 修改密码
func (s *UserService) ChangePassword(username, oldPassword, newPassword string) error {
	user, err := s.userRepo.GetByUsername(username)
	if err != nil {
		return errors.New("用户不存在")
	}

	// 验证旧密码
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(oldPassword)); err != nil {
		return errors.New("旧密码错误")
	}

	// 生成新密码哈希
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("密码加密失败: %w", err)
	}

	user.PasswordHash = string(passwordHash)
	return s.userRepo.Update(user)
}

// SetPasswordByID 管理员重置指定用户的密码（不校验旧密码）。
// 返回新密码哈希，供调用方与本请求的其他字段一次保存。
func (s *UserService) SetPasswordByID(userID uint, newPassword string) (string, error) {
	user, err := s.userRepo.GetByID(userID)
	if err != nil {
		return "", errors.New("用户不存在")
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("密码加密失败: %w", err)
	}

	user.PasswordHash = string(passwordHash)
	if err := s.userRepo.Update(user); err != nil {
		return "", fmt.Errorf("保存密码失败: %w", err)
	}
	return string(passwordHash), nil
}

// AddTraffic 增加用户流量
func (s *UserService) AddTraffic(username string, bytesUpload, bytesDownload int64) error {
	user, err := s.userRepo.GetByUsername(username)
	if err != nil {
		return err
	}

	user.TrafficUsed += bytesUpload + bytesDownload
	return s.userRepo.Update(user)
}

// CheckUserStatus 检查用户状态
func (s *UserService) CheckUserStatus(username string) (bool, bool, bool, int64, int64, int64, string) {
	user, err := s.userRepo.GetByUsername(username)
	if err != nil {
		return false, true, false, 0, 0, 0, "用户不存在"
	}

	expired := user.IsExpired()
	trafficExceeded := user.IsTrafficExceeded()
	enabled := user.Enabled

	message := ""
	if !enabled {
		message = "用户已被禁用"
	} else if expired {
		message = "用户账号已过期"
	} else if trafficExceeded {
		message = "用户流量已超额"
	}

	return enabled, expired, trafficExceeded, user.TrafficUsed, user.TrafficTotal, user.ExpiresAt.Unix(), message
}

// KickUser 踢出用户（关闭所有连接）
func (s *UserService) KickUser(username, reason string) (int64, error) {
	// 获取用户的所有活跃连接
	connections, err := s.connRepo.GetActiveByUsername(username)
	if err != nil {
		return 0, err
	}

	kickedCount := int64(0)
	for _, conn := range connections {
		// 标记连接为不活跃
		conn.IsActive = false
		now := time.Now()
		conn.DisconnectTime = &now
		if err := s.connRepo.Update(conn); err == nil {
			kickedCount++
		}
	}

	return kickedCount, nil
}

// GetUserConnections 获取用户的活跃连接
func (s *UserService) GetUserConnections(username string) ([]*model.UserConnection, error) {
	return s.connRepo.GetActiveByUsername(username)
}

// GetOnlineUsers 获取在线用户列表
func (s *UserService) GetOnlineUsers() ([]string, error) {
	return s.connRepo.GetOnlineUsernames()
}

// SetUserEnabled 设置用户启用/禁用
func (s *UserService) SetUserEnabled(username string, enabled bool) error {
	user, err := s.userRepo.GetByUsername(username)
	if err != nil {
		return err
	}

	user.Enabled = enabled
	return s.userRepo.Update(user)
}

// ExtendUser 延长用户有效期
func (s *UserService) ExtendUser(username string, additionalDays int) error {
	user, err := s.userRepo.GetByUsername(username)
	if err != nil {
		return err
	}

	// 如果当前已过期，从现在开始计算；否则在现有基础上延长
	if user.ExpiresAt.Before(time.Now()) {
		user.ExpiresAt = time.Now().AddDate(0, 0, additionalDays)
	} else {
		user.ExpiresAt = user.ExpiresAt.AddDate(0, 0, additionalDays)
	}

	return s.userRepo.Update(user)
}

// AddTrafficQuota 增加用户流量配额
func (s *UserService) AddTrafficQuota(username string, additionalBytes int64) error {
	user, err := s.userRepo.GetByUsername(username)
	if err != nil {
		return err
	}

	user.TrafficTotal += additionalBytes
	return s.userRepo.Update(user)
}
