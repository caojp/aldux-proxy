package model

import (
	"time"
)

// 角色常量
const (
	RoleAdmin  = "admin"  // 管理员 - 所有权限
	RoleUser   = "user"   // 普通用户 - 只能使用代理
	RoleViewer = "viewer" // 查看者 - 只能查看信息
)

// 权限常量
const (
	PermUserManage     = "user:manage"     // 用户管理
	PermNodeManage     = "node:manage"     // 节点管理
	PermConfigManage   = "config:manage"   // 配置管理
	PermSystemConfig   = "system:config"   // 系统配置管理
	PermAuditView      = "audit:view"      // 审计日志查看
	PermLogView        = "log:view"        // 日志查看
	PermProxyUse       = "proxy:use"       // 使用代理
	PermStatsView      = "stats:view"      // 查看统计
	PermFeedbackManage = "feedback:manage" // 反馈管理
)

// 角色权限映射
var rolePermissions = map[string][]string{
	RoleAdmin: {
		PermUserManage,
		PermNodeManage,
		PermConfigManage,
		PermSystemConfig,
		PermAuditView,
		PermLogView,
		PermProxyUse,
		PermStatsView,
		PermFeedbackManage,
	},
	RoleUser: {
		PermProxyUse,
		PermStatsView,
	},
	RoleViewer: {
		PermStatsView,
		PermLogView,
		PermAuditView,
	},
}

// GetRolePermissions 获取角色的权限列表
func GetRolePermissions(role string) []string {
	if perms, ok := rolePermissions[role]; ok {
		return perms
	}
	return rolePermissions[RoleUser] // 默认普通用户权限
}

// HasPermission 检查角色是否拥有指定权限
func HasPermission(role, permission string) bool {
	perms := GetRolePermissions(role)
	for _, p := range perms {
		if p == permission {
			return true
		}
	}
	return false
}

// User - 用户模型
type User struct {
	ID               uint       `gorm:"primaryKey" json:"id"`
	Username         string     `gorm:"uniqueIndex;size:64;not null" json:"username"`
	PasswordHash     string     `gorm:"size:255;not null" json:"-"`
	Email            string     `gorm:"size:128" json:"email"`
	Role             string     `gorm:"size:32;default:'user'" json:"role"` // admin, user, viewer
	TrafficTotal     int64      `gorm:"default:0" json:"traffic_total"`     // 总流量配额 (字节)
	TrafficUsed      int64      `gorm:"default:0" json:"traffic_used"`      // 已用流量 (字节)
	Enabled          bool       `gorm:"default:true" json:"enabled"`
	FailedLoginCount int        `gorm:"default:0" json:"-"`          // 登录失败次数
	Locked           bool       `gorm:"default:false" json:"locked"` // 是否被永久锁定
	LockedAt         *time.Time `json:"-"`                           // 锁定时间
	LockReason       string     `gorm:"size:256" json:"-"`           // 锁定原因
	// TOTP 双因素认证
	TOTPEnabled  bool   `gorm:"default:false" json:"totp_enabled"`
	TOTPSecret   string `gorm:"size:64" json:"-"`       // TOTP密钥（加密存储）
	TOTPVerified bool   `gorm:"default:false" json:"-"` // 是否已验证TOTP设置
	// 恢复码（用于TOTP失效时恢复账户）
	RecoveryCodes string    `gorm:"size:512" json:"-"` // JSON格式存储的恢复码哈希
	ExpiresAt     time.Time `json:"expires_at"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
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
// TrafficUsed 单位：字节；TrafficTotal 单位：GB（管理员配置）。统一换算为字节比较。
func (u *User) IsTrafficExceeded() bool {
	if u.TrafficTotal <= 0 {
		return false
	}
	return u.TrafficUsed >= u.TrafficTotal*1024*1024*1024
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
	ID                string    `gorm:"primaryKey;size:64" json:"id"`
	Name              string    `gorm:"size:128;not null" json:"name"`
	Address           string    `gorm:"size:128;not null" json:"address"`
	Port              int       `gorm:"not null" json:"port"`
	Location          string    `gorm:"size:64" json:"location"`
	NodeSecret        string    `gorm:"size:255" json:"-"`
	MaxConnections    int64     `gorm:"default:1000" json:"max_connections"`
	MaxBandwidth      int64     `gorm:"default:0" json:"max_bandwidth"`          // 0 表示不限制
	Status            string    `gorm:"size:32;default:'offline'" json:"status"` // online, offline, maintenance
	CPUUsage          int64     `gorm:"default:0" json:"cpu_usage"`
	MemoryUsage       int64     `gorm:"default:0" json:"memory_usage"`
	NetworkRX         int64     `gorm:"default:0" json:"network_rx"`
	NetworkTX         int64     `gorm:"default:0" json:"network_tx"`
	LoadAverage       float64   `gorm:"default:0" json:"load_average"`
	ActiveConnections int64     `gorm:"default:0" json:"active_connections"`
	LastHeartbeat     time.Time `json:"last_heartbeat"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
	Metadata          string    `gorm:"type:text" json:"metadata,omitempty"`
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
	ID             uint       `gorm:"primaryKey" json:"id"`
	ConnectionID   string     `gorm:"uniqueIndex;size:64;not null" json:"connection_id"`
	Username       string     `gorm:"index;size:64;not null" json:"username"`
	NodeID         string     `gorm:"index;size:64;not null" json:"node_id"`
	RemoteAddr     string     `gorm:"size:64" json:"remote_addr"`
	BytesUpload    int64      `gorm:"default:0" json:"bytes_upload"`
	BytesDownload  int64      `gorm:"default:0" json:"bytes_download"`
	ConnectTime    time.Time  `json:"connect_time"`
	DisconnectTime *time.Time `json:"disconnect_time,omitempty"`
	IsActive       bool       `gorm:"default:true" json:"is_active"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// TableName 指定表名
func (UserConnection) TableName() string {
	return "user_connections"
}

// TrafficLog - 流量日志
type TrafficLog struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	Username      string    `gorm:"index;size:64;not null" json:"username"`
	NodeID        string    `gorm:"index;size:64;not null" json:"node_id"`
	BytesUpload   int64     `gorm:"default:0" json:"bytes_upload"`
	BytesDownload int64     `gorm:"default:0" json:"bytes_download"`
	PeriodStart   time.Time `gorm:"index" json:"period_start"`
	PeriodEnd     time.Time `json:"period_end"`
	CreatedAt     time.Time `json:"created_at"`
}

// TableName 指定表名
func (TrafficLog) TableName() string {
	return "traffic_logs"
}

// ErrorLog - 错误日志汇总
type ErrorLog struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	Level        string    `gorm:"index;size:16;not null" json:"level"`
	Message      string    `gorm:"type:text;not null" json:"message"`
	Username     string    `gorm:"index;size:64" json:"username,omitempty"`
	NodeID       string    `gorm:"index;size:64" json:"node_id,omitempty"`
	ConnectionID string    `gorm:"size:64" json:"connection_id,omitempty"`
	Module       string    `gorm:"size:64" json:"module,omitempty"`
	Metadata     string    `gorm:"type:text" json:"metadata,omitempty"`
	Timestamp    time.Time `gorm:"index" json:"timestamp"`
	CreatedAt    time.Time `json:"created_at"`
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
	ID         uint      `gorm:"primaryKey" json:"id"`
	Username   string    `gorm:"index;size:64" json:"username,omitempty"`
	Operator   string    `gorm:"size:64" json:"operator,omitempty"`
	Action     string    `gorm:"index;size:64;not null" json:"action"`
	Resource   string    `gorm:"size:64" json:"resource,omitempty"`
	ResourceID string    `gorm:"size:64" json:"resource_id,omitempty"`
	IPAddress  string    `gorm:"size:64" json:"ip_address"`
	UserAgent  string    `gorm:"size:512" json:"user_agent"`
	OldValue   string    `gorm:"type:text" json:"old_value,omitempty"`
	NewValue   string    `gorm:"type:text" json:"new_value,omitempty"`
	Status     bool      `gorm:"default:true" json:"status"`
	Reason     string    `gorm:"size:256" json:"reason,omitempty"`
	Timestamp  time.Time `gorm:"index" json:"timestamp"`
}

// TableName 指定表名
func (AuditLog) TableName() string {
	return "audit_logs"
}

// 审计操作类型常量
const (
	AuditActionLogin          = "login"
	AuditActionLogout         = "logout"
	AuditActionTokenRefresh   = "token_refresh"
	AuditActionUserCreate     = "user_create"
	AuditActionUserUpdate     = "user_update"
	AuditActionUserDelete     = "user_delete"
	AuditActionUserEnable     = "user_enable"
	AuditActionUserDisable    = "user_disable"
	AuditActionNodeCreate     = "node_create"
	AuditActionNodeUpdate     = "node_update"
	AuditActionNodeDelete     = "node_delete"
	AuditActionNodeOnline     = "node_online"
	AuditActionNodeOffline    = "node_offline"
	AuditActionPasswordChange = "password_change"
	AuditActionPasswordReset  = "password_reset"
	AuditActionSystemConfig   = "system_config"
)

// UserSession - 用户会话模型
type UserSession struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	UserID      uint      `gorm:"index;not null" json:"user_id"`
	Username    string    `gorm:"index;size:64;not null" json:"username"`
	TokenID     string    `gorm:"uniqueIndex;size:64;not null" json:"token_id"`
	IPAddress   string    `gorm:"size:64" json:"ip_address"`
	UserAgent   string    `gorm:"size:512" json:"user_agent"`
	Fingerprint string    `gorm:"size:64" json:"fingerprint"`
	LastActive  time.Time `gorm:"index" json:"last_active"`
	ExpiresAt   time.Time `gorm:"index" json:"expires_at"`
	CreatedAt   time.Time `json:"created_at"`
}

// TableName 指定表名
func (UserSession) TableName() string {
	return "user_sessions"
}

// IsExpired 检查会话是否过期
func (s *UserSession) IsExpired() bool {
	return time.Now().After(s.ExpiresAt)
}

// UserPreference - 用户偏好设置
type UserPreference struct {
	ID               uint      `gorm:"primaryKey" json:"id"`
	UserID           uint      `gorm:"uniqueIndex;not null" json:"user_id"`
	RememberPassword bool      `gorm:"default:false" json:"remember_password"`
	AutoLogin        bool      `gorm:"default:false" json:"auto_login"`
	AutoConnect      bool      `gorm:"default:false" json:"auto_connect"`
	PreferredNode    string    `gorm:"size:64" json:"preferred_node"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// TableName 指定表名
func (UserPreference) TableName() string {
	return "user_preferences"
}

// 反馈状态常量
const (
	FeedbackStatusOpen    = "open"    // 待处理（用户最新发言）
	FeedbackStatusReplied = "replied" // 已回复（管理员最新发言）
	FeedbackStatusClosed  = "closed"  // 已关闭
)

// 反馈消息发送方角色
const (
	FeedbackSenderUser  = "user"
	FeedbackSenderAdmin = "admin"
)

// Feedback - 用户反馈（工单）主体
type Feedback struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	UserID      uint      `gorm:"index;not null" json:"user_id"`
	Username    string    `gorm:"index;size:64;not null" json:"username"`
	Title       string    `gorm:"size:128" json:"title"`
	Description string    `gorm:"type:text" json:"description"`
	Status      string    `gorm:"index;size:16;default:'open'" json:"status"`
	LastReplyAt time.Time `json:"last_reply_at"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// TableName 指定表名
func (Feedback) TableName() string {
	return "feedbacks"
}

// FeedbackMessage - 反馈消息（用户提问 / 管理员回复）
type FeedbackMessage struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	FeedbackID uint      `gorm:"index;not null" json:"feedback_id"`
	SenderRole string    `gorm:"size:16;not null" json:"sender_role"` // user / admin
	SenderID   uint      `json:"sender_id"`
	SenderName string    `gorm:"size:64" json:"sender_name"`
	Content    string    `gorm:"type:text" json:"content"`
	CreatedAt  time.Time `json:"created_at"`
}

// TableName 指定表名
func (FeedbackMessage) TableName() string {
	return "feedback_messages"
}

// FeedbackAttachment - 反馈附件（图片/视频/文件，内容直接存数据库）
type FeedbackAttachment struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	FeedbackID  uint      `gorm:"index;not null" json:"feedback_id"`
	MessageID   uint      `gorm:"index;not null" json:"message_id"`
	FileName    string    `gorm:"size:255;not null" json:"file_name"`
	ContentType string    `gorm:"size:128" json:"content_type"`
	FileSize    int64     `json:"file_size"`
	Data        []byte    `gorm:"type:longblob" json:"-"`
	CreatedAt   time.Time `json:"created_at"`
}

// TableName 指定表名
func (FeedbackAttachment) TableName() string {
	return "feedback_attachments"
}
