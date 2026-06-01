package session

import (
	"aldux-proxy/node/internal/config"
	"fmt"
	"sync"
	"time"
)

// SessionManager 会话管理器
type SessionManager struct {
	sessions map[string]*config.UserSession
	byUser   map[string][]*config.UserSession
	mu       sync.RWMutex

	maxConnsPerUser int64
}

// NewSessionManager 创建会话管理器
func NewSessionManager(maxConnsPerUser int64) *SessionManager {
	return &SessionManager{
		sessions:        make(map[string]*config.UserSession),
		byUser:          make(map[string][]*config.UserSession),
		maxConnsPerUser: maxConnsPerUser,
	}
}

// AddSession 添加会话
func (sm *SessionManager) AddSession(username, connectionID, remoteAddr string) error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	userSessions := sm.byUser[username]
	if int64(len(userSessions)) >= sm.maxConnsPerUser {
		return fmt.Errorf("max connections per user exceeded: %d", sm.maxConnsPerUser)
	}

	session := &config.UserSession{
		Username:     username,
		ConnectionID: connectionID,
		RemoteAddr:   remoteAddr,
		ConnectTime:  time.Now(),
		LastActive:   time.Now(),
		IsActive:     true,
	}

	sm.sessions[connectionID] = session
	sm.byUser[username] = append(userSessions, session)

	return nil
}

// RemoveSession 移除会话
func (sm *SessionManager) RemoveSession(connectionID string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	session, exists := sm.sessions[connectionID]
	if !exists {
		return
	}

	session.IsActive = false

	userSessions := sm.byUser[session.Username]
	for i, s := range userSessions {
		if s.ConnectionID == connectionID {
			sm.byUser[session.Username] = append(userSessions[:i], userSessions[i+1:]...)
			break
		}
	}

	delete(sm.sessions, connectionID)
}

// GetSession 获取会话
func (sm *SessionManager) GetSession(connectionID string) (*config.UserSession, bool) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	session, exists := sm.sessions[connectionID]
	return session, exists
}

// GetUserSessions 获取用户的所有会话
func (sm *SessionManager) GetUserSessions(username string) []*config.UserSession {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	sessions := make([]*config.UserSession, len(sm.byUser[username]))
	copy(sessions, sm.byUser[username])
	return sessions
}

// UpdateTraffic 更新流量
func (sm *SessionManager) UpdateTraffic(connectionID string, upload, download int64) {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	if session, exists := sm.sessions[connectionID]; exists {
		session.BytesUpload += upload
		session.BytesDownload += download
		session.LastActive = time.Now()
	}
}

// KickUser 踢出用户的所有连接
func (sm *SessionManager) KickUser(username string) []string {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	userSessions := sm.byUser[username]
	connectionIDs := make([]string, len(userSessions))

	for i, session := range userSessions {
		connectionIDs[i] = session.ConnectionID
		session.IsActive = false
		delete(sm.sessions, session.ConnectionID)
	}

	delete(sm.byUser, username)

	return connectionIDs
}

// GetActiveCount 获取活跃连接数
func (sm *SessionManager) GetActiveCount() int64 {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	return int64(len(sm.sessions))
}

// GetAllSessions 获取所有会话
func (sm *SessionManager) GetAllSessions() []*config.UserSession {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	sessions := make([]*config.UserSession, 0, len(sm.sessions))
	for _, session := range sm.sessions {
		sessions = append(sessions, session)
	}
	return sessions
}

// GetTotalTraffic 获取总流量
func (sm *SessionManager) GetTotalTraffic() (int64, int64) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	var totalUpload, totalDownload int64
	for _, session := range sm.sessions {
		totalUpload += session.BytesUpload
		totalDownload += session.BytesDownload
	}
	return totalUpload, totalDownload
}

// CleanupInactiveSessions 清理不活跃的会话
func (sm *SessionManager) CleanupInactiveSessions(timeout time.Duration) int {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	now := time.Now()
	cleanedCount := 0

	for connID, session := range sm.sessions {
		if now.Sub(session.LastActive) > timeout {
			session.IsActive = false
			delete(sm.sessions, connID)

			userSessions := sm.byUser[session.Username]
			for i, s := range userSessions {
				if s.ConnectionID == connID {
					sm.byUser[session.Username] = append(userSessions[:i], userSessions[i+1:]...)
					break
				}
			}

			cleanedCount++
		}
	}

	return cleanedCount
}

// SetMaxConnsPerUser 设置每个用户最大连接数
func (sm *SessionManager) SetMaxConnsPerUser(max int64) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.maxConnsPerUser = max
}
