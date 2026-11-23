package repository

import (
	"aldux-proxy/manager/internal/model"
	"errors"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// Database 数据库封装
type Database struct {
	db *gorm.DB
}

// NewDatabase 创建数据库连接
func NewDatabase(driver, dsn string) (*Database, error) {
	var db *gorm.DB
	var err error

	switch driver {
	case "mysql":
		db, err = gorm.Open(mysql.Open(dsn), &gorm.Config{})
	case "sqlite":
		db, err = gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	default:
		return nil, errors.New("unsupported database driver")
	}

	if err != nil {
		return nil, err
	}

	// 自动迁移表结构
	err = db.AutoMigrate(
		&model.User{},
		&model.Node{},
		&model.UserConnection{},
		&model.TrafficLog{},
		&model.ErrorLog{},
		&model.SystemConfig{},
		&model.LoginLog{},
		&model.AuditLog{},
		&model.UserSession{},
		&model.UserPreference{},
		&model.Feedback{},
		&model.FeedbackMessage{},
		&model.FeedbackAttachment{},
	)
	if err != nil {
		return nil, err
	}

	return &Database{db: db}, nil
}

// GetDB 获取原始DB连接
func (d *Database) GetDB() *gorm.DB {
	return d.db
}

// Close 关闭数据库连接
func (d *Database) Close() error {
	sqlDB, err := d.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// UserRepository 用户仓库
type UserRepository struct {
	db *gorm.DB
}

// NewUserRepository 创建用户仓库
func NewUserRepository(db *gorm.DB) *UserRepository {
	return &UserRepository{db: db}
}

// Create 创建用户
func (r *UserRepository) Create(user *model.User) error {
	now := time.Now()
	user.CreatedAt = now
	user.UpdatedAt = now
	return r.db.Create(user).Error
}

// Update 更新用户
func (r *UserRepository) Update(user *model.User) error {
	user.UpdatedAt = time.Now()
	return r.db.Save(user).Error
}

// Delete 删除用户
func (r *UserRepository) Delete(id uint) error {
	return r.db.Delete(&model.User{}, id).Error
}

// GetByID 根据ID获取用户
func (r *UserRepository) GetByID(id uint) (*model.User, error) {
	return findOne[model.User](r.db.Where("id = ?", id))
}

// GetByUsername 根据用户名获取用户
func (r *UserRepository) GetByUsername(username string) (*model.User, error) {
	return findOne[model.User](r.db.Where("username = ?", username))
}

// List 获取用户列表
func (r *UserRepository) List(page, pageSize int) ([]*model.User, int64, error) {
	return Paginate[*model.User](r.db, &model.User{}, ListOptions{Page: page, PageSize: pageSize})
}

// ListExpiringSoon 查询在 window 时间内即将过期的启用用户（用于到期提醒邮件）。
// 条件：账户启用、过期时间在未来、且在提醒窗口内。
func (r *UserRepository) ListExpiringSoon(window time.Duration) ([]*model.User, error) {
	now := time.Now()
	deadline := now.Add(window)
	var users []*model.User
	err := r.db.
		Where("enabled = ? AND expires_at > ? AND expires_at <= ?", true, now, deadline).
		Find(&users).Error
	return users, err
}

// NodeRepository 节点仓库
type NodeRepository struct {
	db *gorm.DB
}

// NewNodeRepository 创建节点仓库
func NewNodeRepository(db *gorm.DB) *NodeRepository {
	return &NodeRepository{db: db}
}

// Create 创建节点
func (r *NodeRepository) Create(node *model.Node) error {
	now := time.Now()
	node.CreatedAt = now
	node.UpdatedAt = now
	return r.db.Create(node).Error
}

// Update 更新节点
func (r *NodeRepository) Update(node *model.Node) error {
	node.UpdatedAt = time.Now()
	return r.db.Save(node).Error
}

// Delete 删除节点
func (r *NodeRepository) Delete(id string) error {
	return r.db.Where("id = ?", id).Delete(&model.Node{}).Error
}

// GetByID 根据ID获取节点
func (r *NodeRepository) GetByID(id string) (*model.Node, error) {
	return findOne[model.Node](r.db.Where("id = ?", id))
}

// GetByName 根据名称获取节点
func (r *NodeRepository) GetByName(name string) (*model.Node, error) {
	return findOne[model.Node](r.db.Where("name = ?", name))
}

// onlineNodeScope 在线判定：状态为 online 且心跳在 5 分钟内
func onlineNodeScope(q *gorm.DB) *gorm.DB {
	return q.Where("status = ? AND last_heartbeat > ?", "online", time.Now().Add(-5*time.Minute))
}

// GetOnlineCount 获取在线节点数量
func (r *NodeRepository) GetOnlineCount() (int64, error) {
	var count int64
	err := onlineNodeScope(r.db.Model(&model.Node{})).Count(&count).Error
	return count, err
}

// GetOnlineNodes 获取所有在线节点
func (r *NodeRepository) GetOnlineNodes() ([]*model.Node, error) {
	var nodes []*model.Node
	err := onlineNodeScope(r.db.Model(&model.Node{})).Find(&nodes).Error
	return nodes, err
}

// GetAll 获取所有节点
func (r *NodeRepository) GetAll() ([]*model.Node, error) {
	var nodes []*model.Node
	err := r.db.Find(&nodes).Error
	return nodes, err
}

// UpdateTraffic 更新节点流量
func (r *NodeRepository) UpdateTraffic(nodeID string, upload, download int64) error {
	return r.db.Model(&model.Node{}).Where("id = ?", nodeID).Updates(map[string]interface{}{
		"total_upload":   gorm.Expr("total_upload + ?", upload),
		"total_download": gorm.Expr("total_download + ?", download),
		"updated_at":     time.Now(),
	}).Error
}

// List 获取节点列表
func (r *NodeRepository) List(page, pageSize int) ([]*model.Node, int64, error) {
	return Paginate[*model.Node](r.db, &model.Node{}, ListOptions{Page: page, PageSize: pageSize})
}

// UpdateHeartbeat 更新节点心跳
func (r *NodeRepository) UpdateHeartbeat(nodeID string, cpuUsage, memoryUsage, networkRX, networkTX int64, loadAverage float64, activeConnections int64) error {
	return r.db.Model(&model.Node{}).Where("id = ?", nodeID).Updates(map[string]interface{}{
		"cpu_usage":          cpuUsage,
		"memory_usage":       memoryUsage,
		"network_rx":         networkRX,
		"network_tx":         networkTX,
		"load_average":       loadAverage,
		"active_connections": activeConnections,
		"last_heartbeat":     time.Now(),
		"updated_at":         time.Now(),
	}).Error
}

// SetNodeStatus 设置节点状态
func (r *NodeRepository) SetNodeStatus(nodeID, status string) error {
	return r.db.Model(&model.Node{}).Where("id = ?", nodeID).Updates(map[string]interface{}{
		"status":     status,
		"updated_at": time.Now(),
	}).Error
}

// ConnectionRepository 连接仓库
type ConnectionRepository struct {
	db *gorm.DB
}

// NewConnectionRepository 创建连接仓库
func NewConnectionRepository(db *gorm.DB) *ConnectionRepository {
	return &ConnectionRepository{db: db}
}

// Create 创建连接记录
func (r *ConnectionRepository) Create(conn *model.UserConnection) error {
	now := time.Now()
	conn.CreatedAt = now
	conn.UpdatedAt = now
	return r.db.Create(conn).Error
}

// Update 更新连接记录
func (r *ConnectionRepository) Update(conn *model.UserConnection) error {
	conn.UpdatedAt = time.Now()
	return r.db.Save(conn).Error
}

// GetByConnectionID 根据连接ID获取
func (r *ConnectionRepository) GetByConnectionID(connectionID string) (*model.UserConnection, error) {
	return findOne[model.UserConnection](r.db.Where("connection_id = ?", connectionID))
}

// GetActiveByUsername 获取用户的活跃连接
func (r *ConnectionRepository) GetActiveByUsername(username string) ([]*model.UserConnection, error) {
	var connections []*model.UserConnection
	err := r.db.Where("username = ? AND is_active = ?", username, true).Find(&connections).Error
	return connections, err
}

// GetOnlineUsernames 获取所有在线用户名
func (r *ConnectionRepository) GetOnlineUsernames() ([]string, error) {
	var usernames []string
	err := r.db.Model(&model.UserConnection{}).
		Where("is_active = ?", true).
		Distinct("username").
		Pluck("username", &usernames).Error
	return usernames, err
}

// UpdateTraffic 更新连接流量
func (r *ConnectionRepository) UpdateTraffic(connectionID string, bytesUpload, bytesDownload int64) error {
	return r.db.Model(&model.UserConnection{}).
		Where("connection_id = ?", connectionID).
		Updates(map[string]interface{}{
			"bytes_upload":   gorm.Expr("bytes_upload + ?", bytesUpload),
			"bytes_download": gorm.Expr("bytes_download + ?", bytesDownload),
			"updated_at":     time.Now(),
		}).Error
}

// Delete 删除连接记录
func (r *ConnectionRepository) Delete(id uint) error {
	return r.db.Delete(&model.UserConnection{}, id).Error
}

// DeleteByUser 删除用户的所有连接
func (r *ConnectionRepository) DeleteByUser(userID uint) error {
	return r.db.Where("user_id = ?", userID).Delete(&model.UserConnection{}).Error
}

// GetByUser 获取用户的所有连接
func (r *ConnectionRepository) GetByUser(userID uint) ([]*model.UserConnection, error) {
	var connections []*model.UserConnection
	err := r.db.Where("user_id = ?", userID).Find(&connections).Error
	return connections, err
}

// GetCountByUser 获取用户的连接数
func (r *ConnectionRepository) GetCountByUser(userID uint) (int64, error) {
	var count int64
	err := r.db.Model(&model.UserConnection{}).Where("user_id = ?", userID).Count(&count).Error
	return count, err
}

// List 获取连接列表
func (r *ConnectionRepository) List(page, pageSize int) ([]*model.UserConnection, int64, error) {
	return Paginate[*model.UserConnection](r.db, &model.UserConnection{}, ListOptions{
		Page:     page,
		PageSize: pageSize,
		Order:    "created_at DESC",
	})
}

// CloseConnection 关闭连接
func (r *ConnectionRepository) CloseConnection(connectionID string) error {
	now := time.Now()
	return r.db.Model(&model.UserConnection{}).
		Where("connection_id = ?", connectionID).
		Updates(map[string]interface{}{
			"is_active":       false,
			"disconnect_time": now,
			"updated_at":      now,
		}).Error
}

// TrafficLogRepository 流量日志仓库
type TrafficLogRepository struct {
	db *gorm.DB
}

// NewTrafficLogRepository 创建流量日志仓库
func NewTrafficLogRepository(db *gorm.DB) *TrafficLogRepository {
	return &TrafficLogRepository{db: db}
}

// Create 创建流量日志
func (r *TrafficLogRepository) Create(log *model.TrafficLog) error {
	log.CreatedAt = time.Now()
	return r.db.Create(log).Error
}

// sumTraffic 按指定列汇总某个对象在时间段内的上下行流量。
// GetUserTraffic / GetNodeTraffic 只有过滤列不同，收敛到这一个实现。
// scope 由调用方以编译期常量传入，不来自外部输入。
func (r *TrafficLogRepository) sumTraffic(scope string, value any, start, end time.Time) (int64, int64, error) {
	type trafficSum struct {
		TotalUpload   int64
		TotalDownload int64
	}
	var result trafficSum

	err := r.db.Model(&model.TrafficLog{}).
		Select("SUM(bytes_upload) as total_upload, SUM(bytes_download) as total_download").
		Where(scope+" = ? AND period_start >= ? AND period_end <= ?", value, start, end).
		Scan(&result).Error

	return result.TotalUpload, result.TotalDownload, err
}

// GetUserTraffic 获取用户指定时间段的流量
func (r *TrafficLogRepository) GetUserTraffic(userID uint, start, end time.Time) (int64, int64, error) {
	return r.sumTraffic("user_id", userID, start, end)
}

// GetNodeTraffic 获取节点指定时间段的流量
func (r *TrafficLogRepository) GetNodeTraffic(nodeID string, start, end time.Time) (int64, int64, error) {
	return r.sumTraffic("node_id", nodeID, start, end)
}

// TrafficTrendPoint 一天内的上下行流量汇总（按自然日分组）。
type TrafficTrendPoint struct {
	Date     string `gorm:"column:day" json:"date"` // YYYY-MM-DD
	Upload   int64  `gorm:"column:upload" json:"upload"`
	Download int64  `gorm:"column:download" json:"download"`
}

// GetTrafficTrend 汇总 start 之后按天分组的上下行流量（不含当天之后的空天）。
func (r *TrafficLogRepository) GetTrafficTrend(start time.Time, limit int) ([]TrafficTrendPoint, error) {
	var points []TrafficTrendPoint
	err := r.db.Model(&model.TrafficLog{}).
		Select("DATE(period_start) as day, SUM(bytes_upload) as upload, SUM(bytes_download) as download").
		Where("period_start >= ?", start).
		Group("DATE(period_start)").
		Order("day ASC").
		Limit(limit).
		Scan(&points).Error
	return points, err
}

// ErrorLogRepository 错误日志仓库
type ErrorLogRepository struct {
	db *gorm.DB
}

// NewErrorLogRepository 创建错误日志仓库
func NewErrorLogRepository(db *gorm.DB) *ErrorLogRepository {
	return &ErrorLogRepository{db: db}
}

// Create 创建错误日志
func (r *ErrorLogRepository) Create(log *model.ErrorLog) error {
	log.CreatedAt = time.Now()
	return r.db.Create(log).Error
}

// BatchCreate 批量创建错误日志
func (r *ErrorLogRepository) BatchCreate(logs []*model.ErrorLog) error {
	if len(logs) == 0 {
		return nil
	}
	return r.db.Create(logs).Error
}

// List 获取错误日志列表
func (r *ErrorLogRepository) List(page, pageSize int, level, username, nodeID, keyword string) ([]*model.ErrorLog, int64, error) {
	filter := func(q *gorm.DB) *gorm.DB {
		if level != "" {
			q = q.Where("level = ?", level)
		}
		if username != "" {
			q = q.Where("username = ?", username)
		}
		if nodeID != "" {
			q = q.Where("node_id = ?", nodeID)
		}
		if keyword != "" {
			like := "%" + keyword + "%"
			// 恢复 LIKE 检索：ngram FULLTEXT 索引在此数据规模下构建会打满服务器，
			// 性能保障改由日志保留清理任务（每日清理 90 天前数据）承担。
			q = q.Where("message LIKE ? OR username LIKE ? OR node_id LIKE ?", like, like, like)
		}
		return q
	}

	return Paginate[*model.ErrorLog](r.db, &model.ErrorLog{}, ListOptions{
		Page:     page,
		PageSize: pageSize,
		Order:    "timestamp DESC",
		Filter:   filter,
	})
}

// CleanupOld 删除 before 之前（含）的错误日志，返回删除条数。
func (r *ErrorLogRepository) CleanupOld(before time.Time) (int64, error) {
	res := r.db.Where("timestamp < ?", before).Delete(&model.ErrorLog{})
	return res.RowsAffected, res.Error
}

// GetRecentErrors 获取最近的错误
func (r *ErrorLogRepository) GetRecentErrors(limit int) ([]*model.ErrorLog, error) {
	var logs []*model.ErrorLog
	err := r.db.Order("timestamp DESC").Limit(limit).Find(&logs).Error
	return logs, err
}

// LoginLogRepository 登录日志仓库
type LoginLogRepository struct {
	db *gorm.DB
}

// NewLoginLogRepository 创建登录日志仓库
func NewLoginLogRepository(db *gorm.DB) *LoginLogRepository {
	return &LoginLogRepository{db: db}
}

// Create 创建登录日志
func (r *LoginLogRepository) Create(log *model.LoginLog) error {
	return r.db.Create(log).Error
}

// GetRecent 获取最近登录记录（供仪表盘展示，失败不阻塞主流程）。
func (r *LoginLogRepository) GetRecent(limit int) ([]model.LoginLog, error) {
	var logs []model.LoginLog
	err := r.db.Order("timestamp DESC").Limit(limit).Find(&logs).Error
	return logs, err
}

// CleanupOld 删除 before 之前（含）的登录日志，返回删除条数。
func (r *LoginLogRepository) CleanupOld(before time.Time) (int64, error) {
	res := r.db.Where("timestamp < ?", before).Delete(&model.LoginLog{})
	return res.RowsAffected, res.Error
}

// SystemConfigRepository 系统配置仓库
type SystemConfigRepository struct {
	db *gorm.DB
}

// NewSystemConfigRepository 创建系统配置仓库
func NewSystemConfigRepository(db *gorm.DB) *SystemConfigRepository {
	return &SystemConfigRepository{db: db}
}

// Get 获取配置值
func (r *SystemConfigRepository) Get(key string) (string, error) {
	config, err := findOne[model.SystemConfig](r.db.Where("`key` = ?", key))
	if err != nil {
		return "", err
	}
	return config.Value, nil
}

// Set 设置配置值
func (r *SystemConfigRepository) Set(key, value string) error {
	var config model.SystemConfig
	err := r.db.Where("`key` = ?", key).First(&config).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			// 创建新配置
			return r.db.Create(&model.SystemConfig{
				Key:       key,
				Value:     value,
				UpdatedAt: time.Now(),
			}).Error
		}
		return err
	}
	// 更新现有配置
	config.Value = value
	config.UpdatedAt = time.Now()
	return r.db.Save(&config).Error
}

// GetAll 获取所有配置
func (r *SystemConfigRepository) GetAll() (map[string]string, error) {
	var configs []model.SystemConfig
	err := r.db.Find(&configs).Error
	if err != nil {
		return nil, err
	}
	result := make(map[string]string)
	for _, config := range configs {
		result[config.Key] = config.Value
	}
	return result, nil
}

// SessionRepository 会话仓库
type SessionRepository struct {
	db *gorm.DB
}

// NewSessionRepository 创建会话仓库
func NewSessionRepository(db *gorm.DB) *SessionRepository {
	return &SessionRepository{db: db}
}

// Create 创建会话
func (r *SessionRepository) Create(session *model.UserSession) error {
	now := time.Now()
	session.CreatedAt = now
	session.LastActive = now
	return r.db.Create(session).Error
}

// Update 更新会话
func (r *SessionRepository) Update(session *model.UserSession) error {
	session.LastActive = time.Now()
	return r.db.Save(session).Error
}

// Delete 删除会话
func (r *SessionRepository) Delete(id uint) error {
	return r.db.Delete(&model.UserSession{}, id).Error
}

// DeleteByTokenID 根据TokenID删除会话
func (r *SessionRepository) DeleteByTokenID(tokenID string) error {
	return r.db.Where("token_id = ?", tokenID).Delete(&model.UserSession{}).Error
}

// DeleteByUser 删除用户所有会话
func (r *SessionRepository) DeleteByUser(userID uint) error {
	return r.db.Where("user_id = ?", userID).Delete(&model.UserSession{}).Error
}

// GetByID 根据主键获取会话
func (r *SessionRepository) GetByID(id uint) (*model.UserSession, error) {
	return findOne[model.UserSession](r.db.Where("id = ?", id))
}

// GetByTokenID 根据TokenID获取会话
func (r *SessionRepository) GetByTokenID(tokenID string) (*model.UserSession, error) {
	return findOne[model.UserSession](r.db.Where("token_id = ?", tokenID))
}

// GetByUser 获取用户所有会话
func (r *SessionRepository) GetByUser(userID uint) ([]*model.UserSession, error) {
	var sessions []*model.UserSession
	err := r.db.Where("user_id = ?", userID).Order("last_active DESC").Find(&sessions).Error
	return sessions, err
}

// List 获取会话列表
func (r *SessionRepository) List(page, pageSize int) ([]*model.UserSession, int64, error) {
	return Paginate[*model.UserSession](r.db, &model.UserSession{}, ListOptions{
		Page:     page,
		PageSize: pageSize,
		Order:    "last_active DESC",
	})
}

// CleanupExpired 清理过期会话
func (r *SessionRepository) CleanupExpired() error {
	return r.db.Where("expires_at < ?", time.Now()).Delete(&model.UserSession{}).Error
}

// UserPreferenceRepository 用户偏好设置仓库
type UserPreferenceRepository struct {
	db *gorm.DB
}

// NewUserPreferenceRepository 创建用户偏好设置仓库
func NewUserPreferenceRepository(db *gorm.DB) *UserPreferenceRepository {
	return &UserPreferenceRepository{db: db}
}

// defaultPreference 尚未落库时的默认偏好设置（全部关闭 / 未指定节点）
func defaultPreference(userID uint) *model.UserPreference {
	return &model.UserPreference{UserID: userID}
}

// preferenceUpdateColumns 允许通过 map 更新的列，防止外部写入任意字段
var preferenceUpdateColumns = map[string]bool{
	"remember_password": true,
	"auto_login":        true,
	"auto_connect":      true,
	"preferred_node":    true,
}

// applyPreferenceUpdates 把 map 形式的更新应用到偏好设置对象上，
// 供"记录不存在时按同样的入参建一条"复用。
func applyPreferenceUpdates(pref *model.UserPreference, updates map[string]interface{}) {
	if v, ok := updates["remember_password"].(bool); ok {
		pref.RememberPassword = v
	}
	if v, ok := updates["auto_login"].(bool); ok {
		pref.AutoLogin = v
	}
	if v, ok := updates["auto_connect"].(bool); ok {
		pref.AutoConnect = v
	}
	if v, ok := updates["preferred_node"].(string); ok {
		pref.PreferredNode = v
	}
}

// GetByUser 根据用户ID获取偏好设置；没有记录时返回默认值而不是 ErrRecordNotFound
func (r *UserPreferenceRepository) GetByUser(userID uint) (*model.UserPreference, error) {
	pref, err := findOne[model.UserPreference](r.db.Where("user_id = ?", userID))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return defaultPreference(userID), nil
		}
		return nil, err
	}
	return pref, nil
}

// Upsert 创建或更新用户偏好设置
func (r *UserPreferenceRepository) Upsert(pref *model.UserPreference) error {
	now := time.Now()

	existing, err := findOne[model.UserPreference](r.db.Where("user_id = ?", pref.UserID))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			pref.CreatedAt = now
			pref.UpdatedAt = now
			return r.db.Create(pref).Error
		}
		return err
	}

	// 更新现有记录，保留原有主键与创建时间
	pref.ID = existing.ID
	pref.CreatedAt = existing.CreatedAt
	pref.UpdatedAt = now
	return r.db.Save(pref).Error
}

// Update 按列更新偏好设置；记录不存在时按同样的入参新建一条。
//
// 注意：不会修改调用方传入的 map —— 原实现直接往里塞 updated_at 属于隐式副作用。
func (r *UserPreferenceRepository) Update(userID uint, updates map[string]interface{}) error {
	now := time.Now()

	columns := make(map[string]interface{}, len(updates)+1)
	for k, v := range updates {
		if preferenceUpdateColumns[k] {
			columns[k] = v
		}
	}
	columns["updated_at"] = now

	result := r.db.Model(&model.UserPreference{}).Where("user_id = ?", userID).Updates(columns)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected > 0 {
		return nil
	}

	pref := defaultPreference(userID)
	applyPreferenceUpdates(pref, columns)
	pref.CreatedAt = now
	pref.UpdatedAt = now
	return r.db.Create(pref).Error
}

// FeedbackRepository 用户反馈仓库
type FeedbackRepository struct {
	db *gorm.DB
}

// NewFeedbackRepository 创建反馈仓库
func NewFeedbackRepository(db *gorm.DB) *FeedbackRepository {
	return &FeedbackRepository{db: db}
}

// attachmentMetaColumns 只取附件元信息，避免列表/详情把 BLOB 内容读进内存。
const attachmentMetaColumns = "id, feedback_id, message_id, file_name, content_type, file_size, created_at"

// Create 创建反馈
func (r *FeedbackRepository) Create(feedback *model.Feedback) error {
	now := time.Now()
	feedback.CreatedAt = now
	feedback.UpdatedAt = now
	if feedback.Status == "" {
		feedback.Status = model.FeedbackStatusOpen
	}
	return r.db.Create(feedback).Error
}

// GetByID 根据 ID 获取反馈
func (r *FeedbackRepository) GetByID(id uint) (*model.Feedback, error) {
	return findOne[model.Feedback](r.db.Where("id = ?", id))
}

// ListByUser 获取某个用户自己的反馈
func (r *FeedbackRepository) ListByUser(userID uint, page, pageSize int) ([]*model.Feedback, int64, error) {
	return Paginate[*model.Feedback](r.db, &model.Feedback{}, ListOptions{
		Page:     page,
		PageSize: pageSize,
		Order:    "updated_at DESC",
		Filter: func(q *gorm.DB) *gorm.DB {
			return q.Where("user_id = ?", userID)
		},
	})
}

// ListAll 管理员获取全部反馈，支持状态与关键词过滤。
func (r *FeedbackRepository) ListAll(page, pageSize int, status, keyword string) ([]*model.Feedback, int64, error) {
	return Paginate[*model.Feedback](r.db, &model.Feedback{}, ListOptions{
		Page:     page,
		PageSize: pageSize,
		Order:    "updated_at DESC",
		Filter: func(q *gorm.DB) *gorm.DB {
			if status != "" {
				q = q.Where("status = ?", status)
			}
			if keyword != "" {
				like := "%" + keyword + "%"
				q = q.Where("username LIKE ? OR title LIKE ? OR description LIKE ?", like, like, like)
			}
			return q
		},
	})
}

// AddMessage 追加一条反馈消息
func (r *FeedbackRepository) AddMessage(message *model.FeedbackMessage) error {
	message.CreatedAt = time.Now()
	return r.db.Create(message).Error
}

// ListMessages 获取反馈的全部消息（按时间正序）
func (r *FeedbackRepository) ListMessages(feedbackID uint) ([]*model.FeedbackMessage, error) {
	var messages []*model.FeedbackMessage
	err := r.db.Where("feedback_id = ?", feedbackID).Order("created_at ASC, id ASC").Find(&messages).Error
	return messages, err
}

// AddAttachment 保存一个附件
func (r *FeedbackRepository) AddAttachment(att *model.FeedbackAttachment) error {
	att.CreatedAt = time.Now()
	return r.db.Create(att).Error
}

// ListAttachmentMeta 获取反馈的附件元信息（不含内容）
func (r *FeedbackRepository) ListAttachmentMeta(feedbackID uint) ([]*model.FeedbackAttachment, error) {
	var attachments []*model.FeedbackAttachment
	err := r.db.Select(attachmentMetaColumns).
		Where("feedback_id = ?", feedbackID).
		Order("id ASC").
		Find(&attachments).Error
	return attachments, err
}

// GetAttachment 获取附件（含内容），用于下载
func (r *FeedbackRepository) GetAttachment(id uint) (*model.FeedbackAttachment, error) {
	return findOne[model.FeedbackAttachment](r.db.Where("id = ?", id))
}

// UpdateStatus 更新反馈状态
func (r *FeedbackRepository) UpdateStatus(id uint, status string) error {
	return r.db.Model(&model.Feedback{}).Where("id = ?", id).Updates(map[string]interface{}{
		"status":     status,
		"updated_at": time.Now(),
	}).Error
}

// Touch 更新最近回复时间与状态（回复后调用）
func (r *FeedbackRepository) Touch(id uint, status string) error {
	now := time.Now()
	return r.db.Model(&model.Feedback{}).Where("id = ?", id).Updates(map[string]interface{}{
		"status":        status,
		"last_reply_at": now,
		"updated_at":    now,
	}).Error
}
