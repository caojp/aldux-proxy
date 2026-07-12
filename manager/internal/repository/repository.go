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
	var user model.User
	err := r.db.First(&user, id).Error
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// GetByUsername 根据用户名获取用户
func (r *UserRepository) GetByUsername(username string) (*model.User, error) {
	var user model.User
	err := r.db.Where("username = ?", username).First(&user).Error
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// List 获取用户列表
func (r *UserRepository) List(page, pageSize int) ([]*model.User, int64, error) {
	var users []*model.User
	var total int64

	offset := (page - 1) * pageSize

	err := r.db.Model(&model.User{}).Count(&total).Error
	if err != nil {
		return nil, 0, err
	}

	err = r.db.Offset(offset).Limit(pageSize).Find(&users).Error
	if err != nil {
		return nil, 0, err
	}

	return users, total, nil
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
	var node model.Node
	err := r.db.First(&node, "id = ?", id).Error
	if err != nil {
		return nil, err
	}
	return &node, nil
}

// GetByName 根据名称获取节点
func (r *NodeRepository) GetByName(name string) (*model.Node, error) {
	var node model.Node
	err := r.db.Where("name = ?", name).First(&node).Error
	if err != nil {
		return nil, err
	}
	return &node, nil
}

// GetOnlineCount 获取在线节点数量
func (r *NodeRepository) GetOnlineCount() (int64, error) {
	var count int64
	fiveMinutesAgo := time.Now().Add(-5 * time.Minute)
	err := r.db.Model(&model.Node{}).Where("status = ? AND last_heartbeat > ?", "online", fiveMinutesAgo).Count(&count).Error
	return count, err
}

// GetOnlineNodes 获取所有在线节点
func (r *NodeRepository) GetOnlineNodes() ([]*model.Node, error) {
	var nodes []*model.Node
	fiveMinutesAgo := time.Now().Add(-5 * time.Minute)
	err := r.db.Where("status = ? AND last_heartbeat > ?", "online", fiveMinutesAgo).Find(&nodes).Error
	return nodes, err
}

// GetAll 获取所有节点
func (r *NodeRepository) GetAll() ([]*model.Node, error) {
	var nodes []*model.Node
	err := r.db.Find(&nodes).Error
	return nodes, err
}

// UpdateStatus 更新节点状态
func (r *NodeRepository) UpdateStatus(nodeID string, status string) error {
	return r.db.Model(&model.Node{}).Where("id = ?", nodeID).Updates(map[string]interface{}{
		"status":     status,
		"updated_at": time.Now(),
	}).Error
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
	var nodes []*model.Node
	var total int64

	offset := (page - 1) * pageSize

	err := r.db.Model(&model.Node{}).Count(&total).Error
	if err != nil {
		return nil, 0, err
	}

	err = r.db.Offset(offset).Limit(pageSize).Find(&nodes).Error
	if err != nil {
		return nil, 0, err
	}

	return nodes, total, nil
}

// UpdateHeartbeat 更新节点心跳
func (r *NodeRepository) UpdateHeartbeat(nodeID string, cpuUsage, memoryUsage, networkRX, networkTX int64, loadAverage float64, activeConnections int64) error {
	return r.db.Model(&model.Node{}).Where("id = ?", nodeID).Updates(map[string]interface{}{
		"cpu_usage":         cpuUsage,
		"memory_usage":      memoryUsage,
		"network_rx":        networkRX,
		"network_tx":        networkTX,
		"load_average":      loadAverage,
		"active_connections": activeConnections,
		"last_heartbeat":    time.Now(),
		"updated_at":        time.Now(),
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
	var conn model.UserConnection
	err := r.db.Where("connection_id = ?", connectionID).First(&conn).Error
	if err != nil {
		return nil, err
	}
	return &conn, nil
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
	var connections []*model.UserConnection
	var total int64

	offset := (page - 1) * pageSize

	err := r.db.Model(&model.UserConnection{}).Count(&total).Error
	if err != nil {
		return nil, 0, err
	}

	err = r.db.Offset(offset).Limit(pageSize).Order("created_at DESC").Find(&connections).Error
	if err != nil {
		return nil, 0, err
	}

	return connections, total, nil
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

// GetUserTraffic 获取用户指定时间段的流量
func (r *TrafficLogRepository) GetUserTraffic(userID uint, start, end time.Time) (int64, int64, error) {
	type Result struct {
		TotalUpload   int64
		TotalDownload int64
	}
	var result Result

	err := r.db.Model(&model.TrafficLog{}).
		Select("SUM(bytes_upload) as total_upload, SUM(bytes_download) as total_download").
		Where("user_id = ? AND period_start >= ? AND period_end <= ?", userID, start, end).
		Scan(&result).Error

	return result.TotalUpload, result.TotalDownload, err
}

// GetNodeTraffic 获取节点指定时间段的流量
func (r *TrafficLogRepository) GetNodeTraffic(nodeID string, start, end time.Time) (int64, int64, error) {
	type Result struct {
		TotalUpload   int64
		TotalDownload int64
	}
	var result Result

	err := r.db.Model(&model.TrafficLog{}).
		Select("SUM(bytes_upload) as total_upload, SUM(bytes_download) as total_download").
		Where("node_id = ? AND period_start >= ? AND period_end <= ?", nodeID, start, end).
		Scan(&result).Error

	return result.TotalUpload, result.TotalDownload, err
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
func (r *ErrorLogRepository) List(page, pageSize int, level, username, nodeID string) ([]*model.ErrorLog, int64, error) {
	var logs []*model.ErrorLog
	var total int64

	query := r.db.Model(&model.ErrorLog{})

	if level != "" {
		query = query.Where("level = ?", level)
	}
	if username != "" {
		query = query.Where("username = ?", username)
	}
	if nodeID != "" {
		query = query.Where("node_id = ?", nodeID)
	}

	err := query.Count(&total).Error
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	err = query.Order("timestamp DESC").Offset(offset).Limit(pageSize).Find(&logs).Error
	if err != nil {
		return nil, 0, err
	}

	return logs, total, nil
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
	var config model.SystemConfig
	err := r.db.Where("`key` = ?", key).First(&config).Error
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

// GetByTokenID 根据TokenID获取会话
func (r *SessionRepository) GetByTokenID(tokenID string) (*model.UserSession, error) {
	var session model.UserSession
	err := r.db.Where("token_id = ?", tokenID).First(&session).Error
	if err != nil {
		return nil, err
	}
	return &session, nil
}

// GetByUser 获取用户所有会话
func (r *SessionRepository) GetByUser(userID uint) ([]*model.UserSession, error) {
	var sessions []*model.UserSession
	err := r.db.Where("user_id = ?", userID).Order("last_active DESC").Find(&sessions).Error
	return sessions, err
}

// List 获取会话列表
func (r *SessionRepository) List(page, pageSize int) ([]*model.UserSession, int64, error) {
	var sessions []*model.UserSession
	var total int64

	offset := (page - 1) * pageSize

	err := r.db.Model(&model.UserSession{}).Count(&total).Error
	if err != nil {
		return nil, 0, err
	}

	err = r.db.Order("last_active DESC").Offset(offset).Limit(pageSize).Find(&sessions).Error
	if err != nil {
		return nil, 0, err
	}

	return sessions, total, nil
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

// GetByUser 根据用户ID获取偏好设置
func (r *UserPreferenceRepository) GetByUser(userID uint) (*model.UserPreference, error) {
	var pref model.UserPreference
	err := r.db.Where("user_id = ?", userID).First(&pref).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			// 返回默认设置
			return &model.UserPreference{
				UserID:         userID,
				RememberPassword: false,
				AutoLogin:      false,
				AutoConnect:    false,
				PreferredNode:  "",
			}, nil
		}
		return nil, err
	}
	return &pref, nil
}

// Upsert 创建或更新用户偏好设置
func (r *UserPreferenceRepository) Upsert(pref *model.UserPreference) error {
	now := time.Now()
	
	var existing model.UserPreference
	err := r.db.Where("user_id = ?", pref.UserID).First(&existing).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			// 创建新记录
			pref.CreatedAt = now
			pref.UpdatedAt = now
			return r.db.Create(pref).Error
		}
		return err
	}
	
	// 更新现有记录
	pref.ID = existing.ID
	pref.CreatedAt = existing.CreatedAt
	pref.UpdatedAt = now
	return r.db.Save(pref).Error
}

// Update 更新偏好设置
func (r *UserPreferenceRepository) Update(userID uint, updates map[string]interface{}) error {
	now := time.Now()
	updates["updated_at"] = now
	
	result := r.db.Model(&model.UserPreference{}).Where("user_id = ?", userID).Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	
	// 如果没有记录被更新，创建新记录
	if result.RowsAffected == 0 {
		pref := &model.UserPreference{
			UserID:         userID,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		
		// 应用更新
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
		
		return r.db.Create(pref).Error
	}
	
	return nil
}
