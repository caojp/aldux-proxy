package model

import (
	"time"
)

// User - 用户模型
type User struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	Username     string    `gorm:"uniqueIndex;size:64;not null" json:"username"`
	PasswordHash string    `gorm:"size:255;not null" json:"-"`
	Email        string    `gorm:"size:128" json:"email"`
	TrafficTotal int64     `gorm:"default:0" json:"traffic_total"` // 总流量配额 (字节)
	TrafficUsed  int64     `gorm:"default:0" json:"traffic_used"`  // 已用流量 (字节)
	Enabled      bool      `gorm:"default:true" json:"enabled"`
	ExpiresAt    time.Time `json:"expires_at"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// TableName 指定表名
func (User) TableName() string {
	return "users"
}

// IsExpired 检查用户是否过期
func (u *User) IsExpired() bool {
	if u.ExpiresAt.IsZero() {
		return false
	}
	return time.Now().After(u.ExpiresAt)
}

// IsTrafficExceeded 检查流量是否超额
func (u *User) IsTrafficExceeded() bool {
	if u.TrafficTotal <= 0 {
		return false
	}
	return u.TrafficUsed >= u.TrafficTotal
}

// CanConnect 检查用户是否可以连接
func (u *User) CanConnect() bool {
	if !u.Enabled {
		return false
	}
	if u.IsExpired() {
		return false
	}
	if u.IsTrafficExceeded() {
		return false
	}
	return true
}

// CanConnectMessage 检查用户是否可以连接并返回原因消息
func (u *User) CanConnectMessage() (bool, string) {
	if !u.Enabled {
		return false, "user disabled"
	}
	if u.IsExpired() {
		return false, "user expired"
	}
	if u.IsTrafficExceeded() {
		return false, "traffic exceeded"
	}
	return true, ""
}

// Node - 节点模型
type Node struct {
	ID              string    `gorm:"primaryKey;size:64" json:"id"`
	Name            string    `gorm:"size:128;not null" json:"name"`
	Address         string    `gorm:"size:128;not null" json:"address"`
	Port            int       `gorm:"not null" json:"port"`
	Location        string    `gorm:"size:64" json:"location"`
	NodeSecret      string    `gorm:"size:255" json:"-"`
	MaxConnections  int64     `gorm:"default:1000" json:"max_connections"`
	MaxBandwidth    int64     `gorm:"default:0" json:"max_bandwidth"` // 0 表示不限制
	Status          string    `gorm:"size:32;default:'offline'" json:"status"` // online, offline, maintenance
	CPUUsage        int64     `gorm:"default:0" json:"cpu_usage"`
	MemoryUsage     int64     `gorm:"default:0" json:"memory_usage"`
	NetworkRX       int64     `gorm:"default:0" json:"network_rx"`
	NetworkTX       int64     `gorm:"default:0" json:"network_tx"`
	LoadAverage     float64   `gorm:"default:0" json:"load_average"`
	ActiveConnections int64   `gorm:"default:0" json:"active_connections"`
	LastHeartbeat   time.Time `json:"last_heartbeat"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
	Metadata        string    `gorm:"type:text" json:"metadata,omitempty"`
}

// TableName 指定表名
func (Node) TableName() string {
	return "nodes"
}

// IsOnline 检查节点是否在线
func (n *Node) IsOnline() bool {
	if n.Status != "online" {
		return false
	}
	// 最后心跳在5分钟内
	return time.Since(n.LastHeartbeat) < 5*time.Minute
}

// UserConnection - 用户连接记录
type UserConnection struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	ConnectionID string    `gorm:"uniqueIndex;size:64;not null" json:"connection_id"`
	Username     string    `gorm:"index;size:64;not null" json:"username"`
	NodeID       string    `gorm:"index;size:64;not null" json:"node_id"`
	RemoteAddr   string    `gorm:"size:64" json:"remote_addr"`
	BytesUpload  int64     `gorm:"default:0" json:"bytes_upload"`
	BytesDownload int64    `gorm:"default:0" json:"bytes_download"`
	ConnectTime  time.Time `json:"connect_time"`
	DisconnectTime *time.Time `json:"disconnect_time,omitempty"`
	IsActive     bool      `gorm:"default:true" json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// TableName 指定表名
func (UserConnection) TableName() string {
	return "user_connections"
}

// TrafficLog - 流量日志
type TrafficLog struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	Username     string    `gorm:"index;size:64;not null" json:"username"`
	NodeID       string    `gorm:"index;size:64;not null" json:"node_id"`
	BytesUpload  int64     `gorm:"default:0" json:"bytes_upload"`
	BytesDownload int64    `gorm:"default:0" json:"bytes_download"`
	PeriodStart  time.Time `gorm:"index" json:"period_start"`
	PeriodEnd    time.Time `json:"period_end"`
	CreatedAt    time.Time `json:"created_at"`
}

// TableName 指定表名
func (TrafficLog) TableName() string {
	return "traffic_logs"
}

// ErrorLog - 错误日志汇总
type ErrorLog struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Level       string    `gorm:"index;size:16;not null" json:"level"`
	Message     string    `gorm:"type:text;not null" json:"message"`
	Username    string    `gorm:"index;size:64" json:"username,omitempty"`
	NodeID      string    `gorm:"index;size:64" json:"node_id,omitempty"`
	ConnectionID string   `gorm:"size:64" json:"connection_id,omitempty"`
	Module      string    `gorm:"size:64" json:"module,omitempty"`
	Metadata    string    `gorm:"type:text" json:"metadata,omitempty"`
	Timestamp   time.Time `gorm:"index" json:"timestamp"`
	CreatedAt   time.Time `json:"created_at"`
}

// TableName 指定表名
func (ErrorLog) TableName() string {
	return "error_logs"
}

// SystemConfig - 系统配置
type SystemConfig struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Key       string    `gorm:"uniqueIndex;size:128;not null" json:"key"`
	Value     string    `gorm:"type:text" json:"value"`
	UpdatedAt time.Time `json:"updated_at"`
}

// TableName 指定表名
func (SystemConfig) TableName() string {
	return "system_configs"
}

// LoginLog - 登录日志
type LoginLog struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Username  string    `gorm:"index;size:64;not null" json:"username"`
	IPAddress string    `gorm:"size:64" json:"ip_address"`
	UserAgent string    `gorm:"size:512" json:"user_agent"`
	Success   bool      `gorm:"default:false" json:"success"`
	Reason    string    `gorm:"size:256" json:"reason,omitempty"`
	Timestamp time.Time `gorm:"index" json:"timestamp"`
}

// TableName 指定表名
func (LoginLog) TableName() string {
	return "login_logs"
}

// AuditLog - 审计日志
type AuditLog struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Username    string    `gorm:"index;size:64" json:"username,omitempty"`
	Operator    string    `gorm:"size:64" json:"operator,omitempty"`
	Action      string    `gorm:"index;size:64;not null" json:"action"`
	Resource    string    `gorm:"size:64" json:"resource,omitempty"`
	ResourceID  string    `gorm:"size:64" json:"resource_id,omitempty"`
	IPAddress   string    `gorm:"size:64" json:"ip_address"`
	UserAgent   string    `gorm:"size:512" json:"user_agent"`
	OldValue    string    `gorm:"type:text" json:"old_value,omitempty"`
	NewValue    string    `gorm:"type:text" json:"new_value,omitempty"`
	Status      bool      `gorm:"default:true" json:"status"`
	Reason      string    `gorm:"size:256" json:"reason,omitempty"`
	Timestamp   time.Time `gorm:"index" json:"timestamp"`
}

// TableName 指定表名
func (AuditLog) TableName() string {
	return "audit_logs"
}

// 审计操作类型常量
const (
	AuditActionLogin         = "login"
	AuditActionLogout        = "logout"
	AuditActionTokenRefresh  = "token_refresh"
	AuditActionUserCreate    = "user_create"
	AuditActionUserUpdate    = "user_update"
	AuditActionUserDelete    = "user_delete"
	AuditActionUserEnable    = "user_enable"
	AuditActionUserDisable   = "user_disable"
	AuditActionNodeCreate    = "node_create"
	AuditActionNodeUpdate    = "node_update"
	AuditActionNodeDelete    = "node_delete"
	AuditActionNodeOnline    = "node_online"
	AuditActionNodeOffline   = "node_offline"
	AuditActionPasswordChange = "password_change"
	AuditActionPasswordReset = "password_reset"
	AuditActionSystemConfig  = "system_config"
)

