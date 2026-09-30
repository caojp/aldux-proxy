package service

import (
	"aldux-proxy/manager/internal/model"
	"aldux-proxy/manager/internal/repository"
	"errors"
	"time"

	"gorm.io/gorm"
)

// SessionService 会话服务
type SessionService struct {
	sessionRepo     repository.SessionRepositoryInterface
	cleanupInterval time.Duration
	stopCleanup     chan struct{}
}

// NewSessionService 创建会话服务
func NewSessionService(sessionRepo repository.SessionRepositoryInterface) *SessionService {
	return &SessionService{
		sessionRepo:     sessionRepo,
		cleanupInterval: 1 * time.Hour, // 默认每小时清理一次
		stopCleanup:     make(chan struct{}),
	}
}

// CreateSession 创建会话
func (s *SessionService) CreateSession(userID uint, username, tokenID, fingerprint, ipAddress, userAgent string, expiresAt time.Time) (*model.UserSession, error) {
	session := &model.UserSession{
		UserID:      userID,
		Username:    username,
		TokenID:     tokenID,
		Fingerprint: fingerprint,
		IPAddress:   ipAddress,
		UserAgent:   userAgent,
		ExpiresAt:   expiresAt,
	}

	err := s.sessionRepo.Create(session)
	if err != nil {
		return nil, err
	}

	return session, nil
}

// UpdateSessionActivity 更新会话最后活跃时间
func (s *SessionService) UpdateSessionActivity(tokenID string) error {
	session, err := s.sessionRepo.GetByTokenID(tokenID)
	if err != nil {
		return err
	}

	return s.sessionRepo.Update(session)
}

// GetUserSessions 获取用户所有会话
func (s *SessionService) GetUserSessions(userID uint) ([]*model.UserSession, error) {
	return s.sessionRepo.GetByUser(userID)
}

// GetSessionByID 根据主键获取会话
func (s *SessionService) GetSessionByID(id uint) (*model.UserSession, error) {
	return s.sessionRepo.GetByID(id)
}

// GetSessionByTokenID 根据TokenID获取会话
func (s *SessionService) GetSessionByTokenID(tokenID string) (*model.UserSession, error) {
	return s.sessionRepo.GetByTokenID(tokenID)
}

// RevokeSessionOwnedBy 撤销归属于 userID 的会话。
// 会话不存在时返回 ErrSessionNotFound，不属于该用户时返回 ErrSessionNotOwned，
// 由 API 层转换为 404，避免越权撤销他人会话。
func (s *SessionService) RevokeSessionOwnedBy(userID, sessionID uint) error {
	session, err := s.sessionRepo.GetByID(sessionID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrSessionNotFound
		}
		return err
	}
	if session.UserID != userID {
		return ErrSessionNotFound // 不泄露"存在但不属于你"
	}
	return s.sessionRepo.Delete(sessionID)
}

// RevokeSession 撤销会话
func (s *SessionService) RevokeSession(id uint) error {
	return s.sessionRepo.Delete(id)
}

// RevokeSessionByTokenID 根据TokenID撤销会话
func (s *SessionService) RevokeSessionByTokenID(tokenID string) error {
	return s.sessionRepo.DeleteByTokenID(tokenID)
}

// RevokeAllUserSessions 撤销用户所有会话
func (s *SessionService) RevokeAllUserSessions(userID uint) error {
	return s.sessionRepo.DeleteByUser(userID)
}

// ListSessions 获取会话列表
func (s *SessionService) ListSessions(page, pageSize int) ([]*model.UserSession, int64, error) {
	return s.sessionRepo.List(page, pageSize)
}

// CleanupExpiredSessions 清理过期会话
func (s *SessionService) CleanupExpiredSessions() error {
	return s.sessionRepo.CleanupExpired()
}

// StartCleanup 启动定期清理过期会话的任务
func (s *SessionService) StartCleanup() {
	ticker := time.NewTicker(s.cleanupInterval)
	go func() {
		for {
			select {
			case <-ticker.C:
				_ = s.CleanupExpiredSessions()
			case <-s.stopCleanup:
				ticker.Stop()
				return
			}
		}
	}()
}

// StopCleanup 停止定期清理任务
func (s *SessionService) StopCleanup() {
	close(s.stopCleanup)
}
