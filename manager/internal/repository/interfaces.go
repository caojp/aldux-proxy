package repository

import (
	"aldux-proxy/manager/internal/model"
	"time"
)

// UserRepositoryInterface 用户仓库接口
type UserRepositoryInterface interface {
	Create(user *model.User) error
	Update(user *model.User) error
	Delete(id uint) error
	GetByUsername(username string) (*model.User, error)
	GetByID(id uint) (*model.User, error)
	List(page, pageSize int) ([]*model.User, int64, error)
	// ListExpiringSoon 查询在 window 时间内即将过期的启用用户（到期提醒邮件用）
	ListExpiringSoon(window time.Duration) ([]*model.User, error)
}

// ConnectionRepositoryInterface 连接仓库接口
type ConnectionRepositoryInterface interface {
	Create(conn *model.UserConnection) error
	Update(conn *model.UserConnection) error
	Delete(id uint) error
	DeleteByUser(userID uint) error
	GetByUser(userID uint) ([]*model.UserConnection, error)
	GetActiveByUsername(username string) ([]*model.UserConnection, error)
	GetCountByUser(userID uint) (int64, error)
	GetOnlineUsernames() ([]string, error)
	List(page, pageSize int) ([]*model.UserConnection, int64, error)
	UpdateTraffic(connectionID string, upload, download int64) error
	CloseConnection(connectionID string) error
}

// NodeRepositoryInterface 节点仓库接口
type NodeRepositoryInterface interface {
	Create(node *model.Node) error
	Update(node *model.Node) error
	Delete(id string) error
	GetByID(id string) (*model.Node, error)
	GetByName(name string) (*model.Node, error)
	List(page, pageSize int) ([]*model.Node, int64, error)
	GetOnlineCount() (int64, error)
	UpdateHeartbeat(nodeID string, cpuUsage, memoryUsage, networkRX, networkTX int64, loadAverage float64, activeConnections int64) error
	UpdateTraffic(nodeID string, upload, download int64) error
	GetAll() ([]*model.Node, error)
	GetOnlineNodes() ([]*model.Node, error)
	SetNodeStatus(nodeID string, status string) error
}

// SystemConfigRepositoryInterface 系统配置仓库接口
type SystemConfigRepositoryInterface interface {
	Get(key string) (string, error)
	Set(key, value string) error
	GetAll() (map[string]string, error)
}

// ErrorLogRepositoryInterface 错误日志仓库接口
type ErrorLogRepositoryInterface interface {
	Create(log *model.ErrorLog) error
	BatchCreate(logs []*model.ErrorLog) error
	List(page, pageSize int, level, username, nodeID, keyword string) ([]*model.ErrorLog, int64, error)
	GetRecentErrors(limit int) ([]*model.ErrorLog, error)
	CleanupOld(before time.Time) (int64, error)
}

// TrafficLogRepositoryInterface 流量日志仓库接口
type TrafficLogRepositoryInterface interface {
	Create(log *model.TrafficLog) error
	GetUserTraffic(userID uint, startTime, endTime time.Time) (int64, int64, error)
	GetNodeTraffic(nodeID string, startTime, endTime time.Time) (int64, int64, error)
	GetTrafficTrend(start time.Time, limit int) ([]TrafficTrendPoint, error)
}

// LoginLogRepositoryInterface 登录日志仓库接口
type LoginLogRepositoryInterface interface {
	Create(log *model.LoginLog) error
	GetRecent(limit int) ([]model.LoginLog, error)
	CleanupOld(before time.Time) (int64, error)
}

// SessionRepositoryInterface 会话仓库接口
type SessionRepositoryInterface interface {
	Create(session *model.UserSession) error
	Update(session *model.UserSession) error
	Delete(id uint) error
	DeleteByTokenID(tokenID string) error
	DeleteByUser(userID uint) error
	GetByID(id uint) (*model.UserSession, error)
	GetByTokenID(tokenID string) (*model.UserSession, error)
	GetByUser(userID uint) ([]*model.UserSession, error)
	List(page, pageSize int) ([]*model.UserSession, int64, error)
	CleanupExpired() error
}

// UserPreferenceRepositoryInterface 用户偏好设置仓库接口。
// API 层此前直接依赖具体类型 *UserPreferenceRepository，补上接口以消除 DIP 违规。
type UserPreferenceRepositoryInterface interface {
	GetByUser(userID uint) (*model.UserPreference, error)
	Upsert(pref *model.UserPreference) error
	Update(userID uint, updates map[string]interface{}) error
}
