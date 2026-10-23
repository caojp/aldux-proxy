package session

import (
	"fmt"
	"sync"
	"time"

	"aldux-proxy/node/internal/config"
)

// SessionManager 会话管理器
//
// 同时维护两张索引：sessions 按连接 ID 查找，byUser 按用户名列出其全部连接。
// 任何摘除操作都必须同步两张表，因此统一走 detachLocked。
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

	now := time.Now()
	session := &config.UserSession{
		Username:     username,
		ConnectionID: connectionID,
		RemoteAddr:   remoteAddr,
		ConnectTime:  now,
		LastActive:   now,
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

	sm.detachLocked(connectionID)
}

// detachLocked 把会话从两张索引中摘除，连接 ID 不存在时不做任何事。
// 调用方必须已持有写锁。
func (sm *SessionManager) detachLocked(connectionID string) {
	session, exists := sm.sessions[connectionID]
	if !exists {
		return
	}

	session.IsActive = false
	delete(sm.sessions, connectionID)

	userSessions := sm.byUser[session.Username]
	for i, s := range userSessions {
		if s.ConnectionID == connectionID {
			userSessions = append(userSessions[:i], userSessions[i+1:]...)
			break
		}
	}

	// 用户已无连接时移除索引项，避免 byUser 随历史用户数无限增长
	if len(userSessions) == 0 {
		delete(sm.byUser, session.Username)
	} else {
		sm.byUser[session.Username] = userSessions
	}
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
	connectionIDs := make([]string, 0, len(userSessions))

	for _, session := range userSessions {
		connectionIDs = append(connectionIDs, session.ConnectionID)
	}

	for _, connectionID := range connectionIDs {
		sm.detachLocked(connectionID)
	}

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

// ResetAllTraffic 清零所有会话流量。
// 在流量上报成功后调用：本次上报的是「上一周期累计值」，清零后下一次上报
// 即为「周期增量」，与 manager 端连接表/用户流量的累加语义对齐，避免重复累加。
func (sm *SessionManager) ResetAllTraffic() {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	for _, session := range sm.sessions {
		session.BytesUpload = 0
		session.BytesDownload = 0
	}
}

// CleanupInactiveSessions 清理不活跃的会话
func (sm *SessionManager) CleanupInactiveSessions(timeout time.Duration) int {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	now := time.Now()
	expired := make([]string, 0)

	// 先收集再摘除，避免在遍历 sessions 的同时改写它
	for connectionID, session := range sm.sessions {
		if now.Sub(session.LastActive) > timeout {
			expired = append(expired, connectionID)
		}
	}

	for _, connectionID := range expired {
		sm.detachLocked(connectionID)
	}

	return len(expired)
}

// SetMaxConnsPerUser 设置每个用户最大连接数
func (sm *SessionManager) SetMaxConnsPerUser(max int64) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.maxConnsPerUser = max
}
