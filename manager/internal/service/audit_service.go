package service

import (
	"aldux-proxy/manager/internal/model"
	"encoding/json"
	"time"

	"gorm.io/gorm"
)

type AuditService struct {
	db *gorm.DB
}

func NewAuditService(db *gorm.DB) *AuditService {
	return &AuditService{db: db}
}

// LogRequest 记录HTTP请求的上下文信息
type LogRequest struct {
	Username  string
	Operator  string
	IPAddress string
	UserAgent string
}

// Log 创建审计日志
func (s *AuditService) Log(action, resource, resourceID string, oldValue, newValue interface{}, req LogRequest, status bool, reason string) error {
	var oldJSON, newJSON string

	if oldValue != nil {
		if oldBytes, err := json.Marshal(oldValue); err == nil {
			oldJSON = string(oldBytes)
		}
	}

	if newValue != nil {
		if newBytes, err := json.Marshal(newValue); err == nil {
			newJSON = string(newBytes)
		}
	}

	log := &model.AuditLog{
		Username:   req.Username,
		Operator:   req.Operator,
		Action:     action,
		Resource:   resource,
		ResourceID: resourceID,
		IPAddress:  req.IPAddress,
		UserAgent:  req.UserAgent,
		OldValue:   oldJSON,
		NewValue:   newJSON,
		Status:     status,
		Reason:     reason,
		Timestamp:  time.Now(),
	}

	return s.db.Create(log).Error
}

// LogLogin 记录登录日志
func (s *AuditService) LogLogin(username, ip, userAgent string, success bool, reason string) error {
	return s.Log(model.AuditActionLogin, "user", username, nil, nil, LogRequest{
		Username:  username,
		IPAddress: ip,
		UserAgent: userAgent,
	}, success, reason)
}

// LogLogout 记录登出日志
func (s *AuditService) LogLogout(username, ip, userAgent string) error {
	return s.Log(model.AuditActionLogout, "user", username, nil, nil, LogRequest{
		Username:  username,
		IPAddress: ip,
		UserAgent: userAgent,
	}, true, "")
}

// LogTokenRefresh 记录Token刷新
func (s *AuditService) LogTokenRefresh(username, ip, userAgent string, success bool, reason string) error {
	return s.Log(model.AuditActionTokenRefresh, "user", username, nil, nil, LogRequest{
		Username:  username,
		IPAddress: ip,
		UserAgent: userAgent,
	}, success, reason)
}

// LogUserCreate 记录用户创建
func (s *AuditService) LogUserCreate(operator, username, ip, userAgent string, newUser interface{}, success bool, reason string) error {
	return s.Log(model.AuditActionUserCreate, "user", username, nil, newUser, LogRequest{
		Operator:  operator,
		IPAddress: ip,
		UserAgent: userAgent,
	}, success, reason)
}

// LogUserUpdate 记录用户更新
func (s *AuditService) LogUserUpdate(operator, username, ip, userAgent string, oldUser, newUser interface{}, success bool, reason string) error {
	return s.Log(model.AuditActionUserUpdate, "user", username, oldUser, newUser, LogRequest{
		Operator:  operator,
		IPAddress: ip,
		UserAgent: userAgent,
	}, success, reason)
}

// LogUserDelete 记录用户删除
func (s *AuditService) LogUserDelete(operator, username, ip, userAgent string, oldUser interface{}, success bool, reason string) error {
	return s.Log(model.AuditActionUserDelete, "user", username, oldUser, nil, LogRequest{
		Operator:  operator,
		IPAddress: ip,
		UserAgent: userAgent,
	}, success, reason)
}

// LogUserEnable 记录用户启用/禁用
func (s *AuditService) LogUserEnable(operator, username, ip, userAgent string, enabled bool, success bool, reason string) error {
	action := model.AuditActionUserEnable
	if !enabled {
		action = model.AuditActionUserDisable
	}
	return s.Log(action, "user", username, nil, map[string]bool{"enabled": enabled}, LogRequest{
		Operator:  operator,
		IPAddress: ip,
		UserAgent: userAgent,
	}, success, reason)
}

// LogNodeCreate 记录节点创建
func (s *AuditService) LogNodeCreate(operator, nodeID, nodeName, ip, userAgent string, newNode interface{}, success bool, reason string) error {
	return s.Log(model.AuditActionNodeCreate, "node", nodeID, nil, newNode, LogRequest{
		Operator:  operator,
		IPAddress: ip,
		UserAgent: userAgent,
	}, success, reason)
}

// LogNodeUpdate 记录节点更新
func (s *AuditService) LogNodeUpdate(operator, nodeID, nodeName, ip, userAgent string, oldNode, newNode interface{}, success bool, reason string) error {
	return s.Log(model.AuditActionNodeUpdate, "node", nodeID, oldNode, newNode, LogRequest{
		Operator:  operator,
		IPAddress: ip,
		UserAgent: userAgent,
	}, success, reason)
}

// LogNodeDelete 记录节点删除
func (s *AuditService) LogNodeDelete(operator, nodeID, nodeName, ip, userAgent string, oldNode interface{}, success bool, reason string) error {
	return s.Log(model.AuditActionNodeDelete, "node", nodeID, oldNode, nil, LogRequest{
		Operator:  operator,
		IPAddress: ip,
		UserAgent: userAgent,
	}, success, reason)
}

// LogNodeStatusChange 记录节点状态变更
func (s *AuditService) LogNodeStatusChange(nodeID, nodeName, ip string, online bool, reason string) error {
	action := model.AuditActionNodeOnline
	if !online {
		action = model.AuditActionNodeOffline
	}
	return s.Log(action, "node", nodeID, nil, map[string]interface{}{
		"name":   nodeName,
		"online": online,
		"reason": reason,
	}, LogRequest{
		IPAddress: ip,
	}, true, reason)
}

// LogPasswordChange 记录密码修改
func (s *AuditService) LogPasswordChange(username, ip, userAgent string, success bool, reason string) error {
	return s.Log(model.AuditActionPasswordChange, "user", username, nil, nil, LogRequest{
		Username:  username,
		IPAddress: ip,
		UserAgent: userAgent,
	}, success, reason)
}

// LogSystemConfig 记录系统配置变更
func (s *AuditService) LogSystemConfig(operator, key, ip, userAgent string, oldValue, newValue interface{}, success bool, reason string) error {
	return s.Log(model.AuditActionSystemConfig, "config", key, oldValue, newValue, LogRequest{
		Operator:  operator,
		IPAddress: ip,
		UserAgent: userAgent,
	}, success, reason)
}

// Query 查询审计日志
func (s *AuditService) Query(username, action, resource, keyword string, startTime, endTime time.Time, page, pageSize int) ([]*model.AuditLog, int64, error) {
	var logs []*model.AuditLog
	var total int64

	query := s.db.Model(&model.AuditLog{})

	if username != "" {
		query = query.Where("username = ? OR operator = ?", username, username)
	}
	if action != "" {
		query = query.Where("action = ?", action)
	}
	if resource != "" {
		query = query.Where("resource = ?", resource)
	}
	if keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("username LIKE ? OR operator LIKE ? OR action LIKE ? OR resource LIKE ? OR ip_address LIKE ?",
			like, like, like, like, like)
	}
	if !startTime.IsZero() {
		query = query.Where("timestamp >= ?", startTime)
	}
	if !endTime.IsZero() {
		query = query.Where("timestamp <= ?", endTime)
	}

	query.Count(&total)

	offset := (page - 1) * pageSize
	err := query.Order("timestamp DESC").Offset(offset).Limit(pageSize).Find(&logs).Error

	return logs, total, err
}

// CleanupOldLogs 清理旧的审计日志
func (s *AuditService) CleanupOldLogs(retentionDays int) error {
	cutoff := time.Now().AddDate(0, 0, -retentionDays)
	return s.db.Where("timestamp < ?", cutoff).Delete(&model.AuditLog{}).Error
}
