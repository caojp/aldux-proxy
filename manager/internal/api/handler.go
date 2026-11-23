package api

import (
	"aldux-proxy/manager/internal/model"
	"aldux-proxy/manager/internal/repository"
	"aldux-proxy/manager/internal/service"
	"aldux-proxy/pkg/utils"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// APIHandler HTTP API处理器
type APIHandler struct {
	userService        *service.UserService
	nodeService        *service.NodeService
	authService        *service.AuthService
	auditService       *service.AuditService
	metricsService     *service.MetricsService
	securityService    *service.SecurityService
	sessionService     *service.SessionService
	totpService        *service.TOTPService
	errorLogRepo       repository.ErrorLogRepositoryInterface
	trafficLogRepo     repository.TrafficLogRepositoryInterface
	loginLogRepo       repository.LoginLogRepositoryInterface
	rateLimiter        *utils.APIRateLimiter
	userPreferenceRepo repository.UserPreferenceRepositoryInterface
	feedbackRepo       *repository.FeedbackRepository

	// configReloader 配置热加载函数，由 main 包注入（nil 时 /config/reload 返回 501）。
	// 返回体为 { reloaded: [], restartRequired: [], errors: [] } 结构。
	configReloader func() map[string]interface{}
}

// SetConfigReloader 注入配置热加载函数（启动期调用一次）。
func (h *APIHandler) SetConfigReloader(fn func() map[string]interface{}) {
	h.configReloader = fn
}

// HandleConfigReload 热加载配置：重新读取配置文件并应用可热更项（管理员）。
// 不可热更的项（JWT / gRPC / 数据库等）在返回体中标注，需重启生效。
func (h *APIHandler) HandleConfigReload(w http.ResponseWriter, r *http.Request) {
	if h.configReloader == nil {
		writeJSON(w, http.StatusNotImplemented, Response{
			Success: false,
			Message: "config reload not available",
		})
		return
	}
	writeJSON(w, http.StatusOK, Response{
		Success: true,
		Data:    h.configReloader(),
	})
}

// HandlerDeps 是 APIHandler 的依赖集合。
//
// 用命名结构体替代 11 个位置参数：新增依赖不必再改动调用点的实参顺序，
// 调用处也能自解释"传的是什么"（对照开闭原则与可读性）。
// 仓库依赖一律声明为接口，HTTP 层只依赖抽象（依赖倒置）。
type HandlerDeps struct {
	UserService        *service.UserService
	NodeService        *service.NodeService
	AuthService        *service.AuthService
	AuditService       *service.AuditService
	MetricsService     *service.MetricsService
	SecurityService    *service.SecurityService
	SessionService     *service.SessionService
	TOTPService        *service.TOTPService
	ErrorLogRepo       repository.ErrorLogRepositoryInterface
	TrafficLogRepo     repository.TrafficLogRepositoryInterface
	LoginLogRepo       repository.LoginLogRepositoryInterface
	RateLimiter        *utils.APIRateLimiter
	UserPreferenceRepo repository.UserPreferenceRepositoryInterface
	FeedbackRepo       *repository.FeedbackRepository
}

// NewAPIHandler 创建API处理器
func NewAPIHandler(deps HandlerDeps) *APIHandler {
	return &APIHandler{
		userService:        deps.UserService,
		nodeService:        deps.NodeService,
		authService:        deps.AuthService,
		auditService:       deps.AuditService,
		metricsService:     deps.MetricsService,
		securityService:    deps.SecurityService,
		sessionService:     deps.SessionService,
		totpService:        deps.TOTPService,
		errorLogRepo:       deps.ErrorLogRepo,
		trafficLogRepo:     deps.TrafficLogRepo,
		loginLogRepo:       deps.LoginLogRepo,
		rateLimiter:        deps.RateLimiter,
		userPreferenceRepo: deps.UserPreferenceRepo,
		feedbackRepo:       deps.FeedbackRepo,
	}
}

// Response 通用响应结构
type Response struct {
	Success bool        `json:"success"`
	Message string      `json:"message,omitempty"`
	Data    interface{} `json:"data,omitempty"`
}

// LoginRequest 登录请求
type LoginRequest struct {
	Username       string `json:"username"`
	Password       string `json:"password"`
	CaptchaID      string `json:"captcha_id"`
	CaptchaSliderX int    `json:"captcha_slider_x"`
	CaptchaToken   string `json:"captcha_token"` // 滑块验证token
	TOTPCode       string `json:"totp_code"`     // TOTP双因素验证码
	Client         string `json:"client"`        // 登录来源: web 管理端 / desktop 桌面客户端（空视为 web）
}

// LoginResponse 登录响应
type LoginResponse struct {
	Token     string      `json:"token"`
	ExpiresAt int64       `json:"expires_at"`
	UserInfo  interface{} `json:"user_info"`
	Nodes     interface{} `json:"nodes"`
}

// MenuItem 菜单项
type MenuItem struct {
	Path       string `json:"path"`
	Label      string `json:"label"`
	Icon       string `json:"icon"`
	Permission string `json:"permission,omitempty"`
}

// MenuGroup 菜单分组
type MenuGroup struct {
	Group string     `json:"group"`
	Items []MenuItem `json:"items"`
}

// allMenus 所有菜单项定义（permission 为空表示所有登录用户可见）
var allMenus = []MenuGroup{
	{
		Group: "主菜单",
		Items: []MenuItem{
			{Path: "/dashboard", Label: "仪表盘", Icon: "dashboard", Permission: model.PermStatsView},
			{Path: "/users", Label: "用户管理", Icon: "users", Permission: model.PermUserManage},
			{Path: "/nodes", Label: "节点管理", Icon: "server", Permission: model.PermNodeManage},
			{Path: "/feedback", Label: "反馈管理", Icon: "message-square", Permission: model.PermFeedbackManage},
		},
	},
	{
		Group: "日志",
		Items: []MenuItem{
			{Path: "/logs/audit", Label: "审计日志", Icon: "file-text", Permission: model.PermAuditView},
			{Path: "/logs/errors", Label: "错误日志", Icon: "alert-triangle", Permission: model.PermLogView},
		},
	},
	{
		Group: "设置",
		Items: []MenuItem{
			{Path: "/settings/rate-limit", Label: "限流配置", Icon: "gauge", Permission: model.PermSystemConfig},
			{Path: "/settings/security", Label: "安全设置", Icon: "shield", Permission: model.PermSystemConfig},
			{Path: "/sessions", Label: "会话管理", Icon: "monitor"},
			{Path: "/totp", Label: "双因素认证", Icon: "key"},
			{Path: "/notifications", Label: "通知消息", Icon: "bell"},
			{Path: "/profile", Label: "个人中心", Icon: "user"},
		},
	},
}

// GetUserMenus 根据用户权限返回可见菜单
func (h *APIHandler) GetUserMenus(w http.ResponseWriter, r *http.Request) {
	userRole := r.Header.Get("X-User-Role")

	// 根据用户角色过滤菜单
	var visibleMenus []MenuGroup
	for _, group := range allMenus {
		var visibleItems []MenuItem
		for _, item := range group.Items {
			if item.Permission == "" || model.HasPermission(userRole, item.Permission) {
				visibleItems = append(visibleItems, item)
			}
		}
		if len(visibleItems) > 0 {
			visibleMenus = append(visibleMenus, MenuGroup{
				Group: group.Group,
				Items: visibleItems,
			})
		}
	}

	h.writeSuccess(w, visibleMenus)
}

// Notification 通知项
type Notification struct {
	ID        int    `json:"id"`
	Title     string `json:"title"`
	Message   string `json:"message"`
	Type      string `json:"type"` // info, warning, error, success
	CreatedAt string `json:"created_at"`
	Read      bool   `json:"read"`
}

// HealthCheck 健康检查
func (h *APIHandler) HealthCheck(w http.ResponseWriter, r *http.Request) {
	// 保持裸 JSON 形状（不带 success/data 包装），供负载均衡与监控探针直接消费。
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":    "healthy",
		"timestamp": time.Now().Unix(),
		"service":   "aldux-proxy-manager",
	})
}

// Login 用户登录。
// 编排顺序：验证码 → 账户锁定 → 密码 → 账户状态 → 双因素 → 发令牌。
// 每一步的判定细节见 login.go。
func (h *APIHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if !h.decodeJSON(w, r, &req, "Invalid request") {
		return
	}

	ctx := loginCtx{
		h:         h,
		username:  req.Username,
		clientIP:  getClientIP(r),
		userAgent: r.UserAgent(),
	}

	if !h.verifyCaptcha(w, &req, ctx) {
		return
	}
	if !h.checkAccountLock(w, req.Username, ctx) {
		return
	}

	user, err := h.userService.VerifyPassword(req.Username, req.Password)
	if err != nil {
		h.rejectBadCredentials(w, &req, ctx)
		return
	}

	if !user.Enabled {
		ctx.reject(w, "account disabled", "账户已被禁用，请联系管理员", http.StatusForbidden)
		return
	}

	// 管理端登录角色校验：普通用户仅用于桌面客户端
	if !h.checkAdminWebAccess(w, &req, user, ctx) {
		return
	}

	if !h.verifyTOTP(w, user, req.TOTPCode, ctx) {
		return
	}

	// 记录成功的登录尝试
	h.authService.RecordLoginAttempt(req.Username, true, ctx.clientIP, ctx.userAgent)
	ctx.audit(true, "")
	h.recordLoginMetric(true)

	// 写登录日志（供仪表盘「最近登录」展示，失败不阻塞登录）
	if h.loginLogRepo != nil {
		_ = h.loginLogRepo.Create(&model.LoginLog{
			Username:  req.Username,
			IPAddress: ctx.clientIP,
			UserAgent: ctx.userAgent,
			Success:   true,
			Timestamp: time.Now(),
		})
	}

	token, expiresAt, err := h.issueLoginToken(user, ctx)
	if err != nil {
		h.writeError(w, "Failed to generate token", http.StatusInternalServerError)
		return
	}

	h.writeSuccess(w, LoginResponse{
		Token:     token,
		ExpiresAt: expiresAt.Unix(),
		UserInfo:  buildUserInfo(user),
		Nodes:     h.onlineNodes(),
	})
}

// GetSliderCaptcha 获取滑块验证码
func (h *APIHandler) GetSliderCaptcha(w http.ResponseWriter, r *http.Request) {
	captcha, err := utils.GenerateSliderCaptcha()
	if err != nil {
		h.writeError(w, "Failed to generate captcha", http.StatusInternalServerError)
		return
	}

	h.writeSuccess(w, captcha)
}

// VerifySliderCaptcha 验证滑块验证码
func (h *APIHandler) VerifySliderCaptcha(w http.ResponseWriter, r *http.Request) {
	var req utils.VerifyRequest
	if !h.decodeJSON(w, r, &req, "Invalid request") {
		return
	}

	verified, msg := utils.VerifySliderCaptcha(&req)
	if !verified {
		h.writeError(w, msg, http.StatusBadRequest)
		return
	}

	// 返回验证token，用于登录时验证
	h.writeSuccess(w, map[string]string{"verified": "true", "token": msg})
}

// Logout 用户登出
func (h *APIHandler) Logout(w http.ResponseWriter, r *http.Request) {
	token := bearerToken(r)
	if token == "" {
		h.writeError(w, "No token provided", http.StatusUnauthorized)
		return
	}

	username := ""
	tokenID := ""
	if claims, err := h.authService.ParseToken(token); err == nil {
		username = claims.Username
		tokenID = claims.ID
	}

	clientIP := getClientIP(r)
	userAgent := r.UserAgent()

	if err := h.authService.AddToBlacklist(token); err != nil {
		h.writeError(w, "Invalid token", http.StatusUnauthorized)
		return
	}

	// 删除会话记录
	if h.sessionService != nil && tokenID != "" {
		_ = h.sessionService.RevokeSessionByTokenID(tokenID)
	}

	if username != "" {
		h.auditService.LogLogout(username, clientIP, userAgent)
	}

	h.writeSuccess(w, map[string]string{"message": "logged out successfully"})
}

// RefreshToken 刷新Token
func (h *APIHandler) RefreshToken(w http.ResponseWriter, r *http.Request) {
	token := bearerToken(r)
	if token == "" {
		h.writeError(w, "No token provided", http.StatusUnauthorized)
		return
	}

	clientIP := getClientIP(r)
	userAgent := r.UserAgent()

	username := ""
	userID := uint(0)
	if claims, err := h.authService.ParseToken(token); err == nil {
		username = claims.Username
		userID = claims.UserID
	}

	newToken, oldTokenID, newTokenID, expiresAt, err := h.authService.RefreshToken(token)
	if err != nil {
		if username != "" {
			h.auditService.LogTokenRefresh(username, clientIP, userAgent, false, err.Error())
		}
		h.writeError(w, "Invalid token", http.StatusUnauthorized)
		return
	}

	// 将旧Token加入黑名单
	h.authService.AddToBlacklist(token)

	// 更新会话记录（token变化时）
	if h.sessionService != nil && oldTokenID != newTokenID && userID > 0 {
		// 删除旧会话，创建新会话
		_ = h.sessionService.RevokeSessionByTokenID(oldTokenID)
		_, _ = h.sessionService.CreateSession(
			userID,
			username,
			newTokenID,
			"",
			clientIP,
			userAgent,
			expiresAt,
		)
	}

	if username != "" {
		h.auditService.LogTokenRefresh(username, clientIP, userAgent, true, "")
	}

	h.writeSuccess(w, map[string]interface{}{
		"token":      newToken,
		"expires_at": expiresAt.Unix(),
	})
}

// ListUsers 获取用户列表
func (h *APIHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pagination(r, DefaultPageSize, MaxPageSize)

	users, total, err := h.userService.ListUsers(page, pageSize)
	if err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.writePage(w, users, total, page, pageSize, nil)
}

// HandleUser 处理用户CRUD
func (h *APIHandler) HandleUser(w http.ResponseWriter, r *http.Request) {
	// 从URL中提取用户ID
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/users/")
	if path == "" {
		// 创建用户
		if r.Method == http.MethodPost {
			h.CreateUser(w, r)
			return
		}
		h.writeError(w, "User ID required", http.StatusBadRequest)
		return
	}

	// 解析用户ID
	id, err := strconv.ParseUint(path, 10, 32)
	if err != nil {
		h.writeError(w, "Invalid user ID", http.StatusBadRequest)
		return
	}
	userID := uint(id)

	switch r.Method {
	case http.MethodGet:
		h.GetUser(w, userID)
	case http.MethodPut:
		h.UpdateUser(w, userID, r)
	case http.MethodDelete:
		h.DeleteUser(w, userID, r)
	default:
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// CreateUser 创建用户
func (h *APIHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username     string `json:"username"`
		Password     string `json:"password"`
		Role         string `json:"role"` // admin / user / viewer，空默认 user
		TrafficTotal int64  `json:"traffic_total"`
		ExpireDays   int    `json:"expire_days"`
	}

	if !h.decodeJSON(w, r, &req, "Invalid request") {
		return
	}

	if req.Username == "" || req.Password == "" {
		h.writeError(w, "Username and password required", http.StatusBadRequest)
		return
	}

	// 验证密码强度
	if h.securityService != nil {
		valid, msg := h.securityService.ValidatePassword(req.Password)
		if !valid {
			h.writeError(w, msg, http.StatusBadRequest)
			return
		}
	}

	actor := h.actor(r)

	expiresAt := time.Now().AddDate(0, 0, req.ExpireDays)
	user, err := h.userService.CreateUserWithRole(req.Username, req.Password, req.Role, req.TrafficTotal, expiresAt)
	if err != nil {
		h.auditService.LogUserCreate(actor.Operator, req.Username, actor.ClientIP, actor.UserAgent, nil, false, err.Error())
		h.writeError(w, err.Error(), http.StatusBadRequest)
		return
	}

	h.auditService.LogUserCreate(actor.Operator, req.Username, actor.ClientIP, actor.UserAgent, user, true, "")

	h.writeSuccess(w, user)
}

// GetUser 获取用户信息
func (h *APIHandler) GetUser(w http.ResponseWriter, userID uint) {
	user, err := h.userService.GetUserByID(userID)
	if err != nil {
		h.writeError(w, "User not found", http.StatusNotFound)
		return
	}
	h.writeSuccess(w, user)
}

// UpdateUser 更新用户
func (h *APIHandler) UpdateUser(w http.ResponseWriter, userID uint, r *http.Request) {
	user, err := h.userService.GetUserByID(userID)
	if err != nil {
		h.writeError(w, "User not found", http.StatusNotFound)
		return
	}

	oldUser := *user

	var updates map[string]interface{}
	if !h.decodeJSON(w, r, &updates, "Invalid request") {
		return
	}

	actor := h.actor(r)

	// 更新字段
	if trafficTotal, ok := updates["traffic_total"].(float64); ok {
		user.TrafficTotal = int64(trafficTotal)
	}
	if enabled, ok := updates["enabled"].(bool); ok {
		user.Enabled = enabled
	}
	if expireDays, ok := updates["expire_days"].(float64); ok {
		user.ExpiresAt = time.Now().AddDate(0, 0, int(expireDays))
	}
	if role, ok := updates["role"].(string); ok {
		switch role {
		case model.RoleAdmin, model.RoleUser, model.RoleViewer:
			user.Role = role
		default:
			h.writeError(w, "无效的角色类型", http.StatusBadRequest)
			return
		}
	}
	if newPassword, ok := updates["password"].(string); ok {
		// 管理员重置用户密码（不校验旧密码）
		if newPassword == "" {
			h.writeError(w, "新密码不能为空", http.StatusBadRequest)
			return
		}
		newHash, err := h.userService.SetPasswordByID(userID, newPassword)
		if err != nil {
			h.auditService.LogUserUpdate(actor.Operator, user.Username, actor.ClientIP, actor.UserAgent, oldUser, nil, false, err.Error())
			h.writeError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		// 把新哈希写回内存对象，与本次其他字段一起统一保存
		user.PasswordHash = newHash
	}

	if err := h.userService.UpdateUser(user); err != nil {
		h.auditService.LogUserUpdate(actor.Operator, user.Username, actor.ClientIP, actor.UserAgent, oldUser, nil, false, err.Error())
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.auditService.LogUserUpdate(actor.Operator, user.Username, actor.ClientIP, actor.UserAgent, oldUser, user, true, "")

	h.writeSuccess(w, user)
}

// DeleteUser 删除用户
func (h *APIHandler) DeleteUser(w http.ResponseWriter, userID uint, r *http.Request) {
	user, err := h.userService.GetUserByID(userID)
	if err != nil {
		h.writeError(w, "User not found", http.StatusNotFound)
		return
	}

	actor := h.actor(r)

	if err := h.userService.DeleteUser(userID); err != nil {
		h.auditService.LogUserDelete(actor.Operator, user.Username, actor.ClientIP, actor.UserAgent, user, false, err.Error())
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.auditService.LogUserDelete(actor.Operator, user.Username, actor.ClientIP, actor.UserAgent, user, true, "")

	h.writeSuccess(w, nil)
}

// GetProfile 获取当前用户信息
func (h *APIHandler) GetProfile(w http.ResponseWriter, r *http.Request) {
	username := h.getUsernameFromContext(r)
	if username == "" {
		h.writeError(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	user, err := h.userService.GetUserByUsername(username)
	if err != nil {
		h.writeError(w, "User not found", http.StatusNotFound)
		return
	}

	// 返回用户信息（隐藏敏感字段）。traffic_total 统一为字节（与 traffic_used 同单位），前端 formatBytes 显示。
	profile := map[string]interface{}{
		"id":            user.ID,
		"username":      user.Username,
		"email":         user.Email,
		"role":          user.Role,
		"traffic_total": user.TrafficTotal * 1024 * 1024 * 1024,
		"traffic_used":  user.TrafficUsed,
		"enabled":       user.Enabled,
		"expires_at":    user.ExpiresAt.Unix(),
		"created_at":    user.CreatedAt,
	}

	h.writeSuccess(w, profile)
}

// ChangePassword 修改密码
func (h *APIHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	username := h.getUsernameFromContext(r)
	if username == "" {
		h.writeError(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	clientIP := getClientIP(r)
	userAgent := r.UserAgent()

	var req struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}

	if !h.decodeJSON(w, r, &req, "Invalid request") {
		return
	}

	// 验证新密码强度
	if h.securityService != nil {
		valid, msg := h.securityService.ValidatePassword(req.NewPassword)
		if !valid {
			h.writeError(w, msg, http.StatusBadRequest)
			return
		}
	}

	if err := h.userService.ChangePassword(username, req.OldPassword, req.NewPassword); err != nil {
		h.auditService.LogPasswordChange(username, clientIP, userAgent, false, err.Error())
		h.writeError(w, err.Error(), http.StatusBadRequest)
		return
	}

	h.auditService.LogPasswordChange(username, clientIP, userAgent, true, "")

	h.writeSuccess(w, nil)
}

// KickUser 踢出用户
func (h *APIHandler) KickUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Reason   string `json:"reason"`
	}

	if !h.decodeJSON(w, r, &req, "Invalid request") {
		return
	}

	kickedCount, err := h.nodeService.KickUserFromAllNodes(req.Username, req.Reason)
	if err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.writeSuccess(w, map[string]interface{}{
		"kicked_connections": kickedCount,
	})
}

// ListNodes 获取节点列表
func (h *APIHandler) ListNodes(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pagination(r, DefaultPageSize, MaxPageSize)

	nodes, total, err := h.nodeService.ListNodes(page, pageSize)
	if err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.writePage(w, nodes, total, page, pageSize, nil)
}

// HandleNode 处理节点CRUD
func (h *APIHandler) HandleNode(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/nodes/")
	if path == "" {
		h.writeError(w, "Node ID required", http.StatusBadRequest)
		return
	}

	nodeID := path

	switch r.Method {
	case http.MethodGet:
		h.GetNode(w, nodeID)
	case http.MethodDelete:
		h.DeleteNode(w, nodeID)
	default:
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// GetNode 获取节点信息
func (h *APIHandler) GetNode(w http.ResponseWriter, nodeID string) {
	node, err := h.nodeService.GetNode(nodeID)
	if err != nil {
		h.writeError(w, "Node not found", http.StatusNotFound)
		return
	}
	h.writeSuccess(w, node)
}

// DeleteNode 删除节点
func (h *APIHandler) DeleteNode(w http.ResponseWriter, nodeID string) {
	if err := h.nodeService.DeleteNode(nodeID); err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	h.writeSuccess(w, nil)
}

// GetOnlineNodes 获取在线节点（管理员）
func (h *APIHandler) GetOnlineNodes(w http.ResponseWriter, r *http.Request) {
	nodes, err := h.nodeService.GetOnlineNodes()
	if err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.writeSuccess(w, nodes)
}

// GetUserNodes 获取用户可用节点（普通用户可用）
func (h *APIHandler) GetUserNodes(w http.ResponseWriter, r *http.Request) {
	nodes, err := h.nodeService.GetOnlineNodes()
	if err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.writeSuccess(w, nodes)
}

// GetErrorLogs 获取错误日志
func (h *APIHandler) GetErrorLogs(w http.ResponseWriter, r *http.Request) {
	if !h.requireEnabled(w, "Error log repository", h.errorLogRepo != nil) {
		return
	}

	level := r.URL.Query().Get("level")
	username := r.URL.Query().Get("username")
	nodeID := r.URL.Query().Get("node_id")
	keyword := r.URL.Query().Get("keyword")

	page, pageSize := pagination(r, DefaultLogPageSize, MaxPageSize)

	logs, total, err := h.errorLogRepo.List(page, pageSize, level, username, nodeID, keyword)
	if err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.writePage(w, logs, total, page, pageSize, nil)
}

// GetAuditLogs 获取审计日志
func (h *APIHandler) GetAuditLogs(w http.ResponseWriter, r *http.Request) {
	username := r.URL.Query().Get("username")
	action := r.URL.Query().Get("action")
	resource := r.URL.Query().Get("resource")
	keyword := r.URL.Query().Get("keyword")
	startTimeStr := r.URL.Query().Get("start_time")
	endTimeStr := r.URL.Query().Get("end_time")

	page, pageSize := pagination(r, DefaultLogPageSize, MaxPageSize)

	var startTime, endTime time.Time
	if startTimeStr != "" {
		if t, err := time.Parse(time.RFC3339, startTimeStr); err == nil {
			startTime = t
		}
	}
	if endTimeStr != "" {
		if t, err := time.Parse(time.RFC3339, endTimeStr); err == nil {
			endTime = t
		}
	}

	logs, total, err := h.auditService.Query(username, action, resource, keyword, startTime, endTime, page, pageSize)
	if err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.writePage(w, logs, total, page, pageSize, map[string]interface{}{
		"username": username,
		"action":   action,
		"resource": resource,
	})
}

// GetRecentErrors 获取最近错误
func (h *APIHandler) GetRecentErrors(w http.ResponseWriter, r *http.Request) {
	if !h.requireEnabled(w, "Error log repository", h.errorLogRepo != nil) {
		return
	}

	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit < 1 || limit > 100 {
		limit = 20
	}

	logs, err := h.errorLogRepo.GetRecentErrors(limit)
	if err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.writeSuccess(w, logs)
}

// GetDashboardStats 获取仪表盘统计
func (h *APIHandler) GetDashboardStats(w http.ResponseWriter, r *http.Request) {
	userRole := r.Header.Get("X-User-Role")
	userID := h.getUserIDFromContext(r)

	// 管理员/查看者：返回系统级统计
	if model.HasPermission(userRole, model.PermUserManage) || model.HasPermission(userRole, model.PermNodeManage) {
		// 获取在线用户
		onlineUsers, _ := h.userService.GetOnlineUsers()

		// 获取在线节点
		onlineNodes, _ := h.nodeService.GetOnlineNodes()

		// 获取总用户数
		_, totalUsers, _ := h.userService.ListUsers(1, 1)

		// 获取总节点数
		_, totalNodes, _ := h.nodeService.ListNodes(1, 1)

		// 近 7 天流量趋势（按天分组）
		trafficTrend := []repository.TrafficTrendPoint{}
		if h.trafficLogRepo != nil {
			if trend, err := h.trafficLogRepo.GetTrafficTrend(time.Now().AddDate(0, 0, -6), 7); err == nil {
				trafficTrend = trend
			}
		}

		// 最近登录记录（最近 8 条）
		recentLogins := []model.LoginLog{}
		if h.loginLogRepo != nil {
			if logs, err := h.loginLogRepo.GetRecent(8); err == nil {
				recentLogins = logs
			}
		}

		stats := map[string]interface{}{
			"online_users":  len(onlineUsers),
			"total_users":   totalUsers,
			"online_nodes":  len(onlineNodes),
			"total_nodes":   totalNodes,
			"server_time":   time.Now().Unix(),
			"is_admin":      true,
			"traffic_trend": trafficTrend,
			"recent_logins": recentLogins,
		}

		h.writeSuccess(w, stats)
		return
	}

	// 普通用户：返回个人统计信息
	user, err := h.userService.GetUserByID(userID)
	if err != nil {
		h.writeError(w, "User not found", http.StatusNotFound)
		return
	}

	// 获取用户活跃会话数
	activeSessions := 0
	if h.sessionService != nil {
		sessions, err := h.sessionService.GetUserSessions(userID)
		if err == nil {
			activeSessions = len(sessions)
		}
	}

	// 计算流量使用百分比（traffic_used 字节 / traffic_total GB 换算为字节）
	trafficPercent := 0
	if user.TrafficTotal > 0 {
		trafficPercent = int(float64(user.TrafficUsed) / (float64(user.TrafficTotal) * 1024 * 1024 * 1024) * 100)
	}

	stats := map[string]interface{}{
		"is_admin":          false,
		"traffic_total":     user.TrafficTotal * 1024 * 1024 * 1024, // 统一字节
		"traffic_used":      user.TrafficUsed,
		"traffic_remaining": user.TrafficTotal*1024*1024*1024 - user.TrafficUsed,
		"traffic_percent":   trafficPercent,
		"active_sessions":   activeSessions,
		"enabled":           user.Enabled,
		"expires_at":        user.ExpiresAt.Unix(),
		"totp_enabled":      user.TOTPEnabled,
		"server_time":       time.Now().Unix(),
	}

	h.writeSuccess(w, stats)
}

// AuthMiddleware 认证中间件
func (h *APIHandler) AuthMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r)
		if token == "" {
			h.writeError(w, "No token provided", http.StatusUnauthorized)
			return
		}

		claims, err := h.authService.ValidateAndParse(token)
		if err != nil {
			h.writeError(w, "Invalid token", http.StatusUnauthorized)
			return
		}
		username, userID := claims.Username, claims.UserID

		// 检查用户状态（是否被禁用、是否过期等）
		var userRole string
		if h.userService != nil {
			user, err := h.userService.GetUserByID(userID)
			if err != nil || !user.Enabled || user.IsExpired() {
				h.writeError(w, "Account is disabled or expired", http.StatusUnauthorized)
				return
			}
			userRole = user.Role
		}

		// 更新会话最后活跃时间（异步执行，不影响请求性能）
		if h.sessionService != nil && claims.ID != "" {
			tokenID := claims.ID
			go func() {
				_ = h.sessionService.UpdateSessionActivity(tokenID)
			}()
		}

		// 将用户名和角色存入上下文
		// 先删除客户端可能发送的敏感请求头，防止HTTP头注入攻击
		r.Header.Del("X-Username")
		r.Header.Del("X-User-Role")
		r.Header.Del("X-User-ID")
		r.Header.Set("X-Username", username)
		r.Header.Set("X-User-Role", userRole)
		r.Header.Set("X-User-ID", fmt.Sprintf("%d", userID))
		next(w, r)
	}
}

// requireAccess 生成权限中间件：先要求已认证，再用 check 判定是否放行。
// RequirePermission 等具体策略共用这一骨架，避免逐字重复的 401/403 分支。
func (h *APIHandler) requireAccess(check func(role string) bool) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			role := r.Header.Get("X-User-Role")
			if role == "" {
				h.writeError(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			if !check(role) {
				h.writeError(w, "Permission denied", http.StatusForbidden)
				return
			}
			next(w, r)
		}
	}
}

// RequirePermission 权限中间件 - 要求用户拥有指定权限
func (h *APIHandler) RequirePermission(permission string) func(http.HandlerFunc) http.HandlerFunc {
	return h.requireAccess(func(role string) bool {
		return model.HasPermission(role, permission)
	})
}

// RateLimitMiddleware 限流中间件
func (h *APIHandler) RateLimitMiddleware(next http.HandlerFunc, isAuthEndpoint bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h.rateLimiter == nil {
			next(w, r)
			return
		}

		clientIP := getClientIP(r)
		username := h.getUsernameFromContext(r)

		if !h.rateLimiter.AllowRequest(clientIP, username, isAuthEndpoint) {
			h.writeError(w, "Rate limit exceeded. Please try again later.", http.StatusTooManyRequests)
			return
		}

		next(w, r)
	}
}

// GetRateLimitStatus 获取限流状态
func (h *APIHandler) GetRateLimitStatus(w http.ResponseWriter, r *http.Request) {
	if !h.requireEnabled(w, "Rate limiter", h.rateLimiter != nil) {
		return
	}

	status := h.rateLimiter.GetLimitersStatus()
	h.writeSuccess(w, status)
}

// HandleRateLimitConfig 处理限流配置（GET/POST）
func (h *APIHandler) HandleRateLimitConfig(w http.ResponseWriter, r *http.Request) {
	if !h.requireEnabled(w, "Rate limiter", h.rateLimiter != nil) {
		return
	}

	switch r.Method {
	case http.MethodGet:
		h.getRateLimitConfig(w)
	case http.MethodPost, http.MethodPut:
		h.updateRateLimitConfig(w, r)
	default:
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// getRateLimitConfig 获取限流配置
func (h *APIHandler) getRateLimitConfig(w http.ResponseWriter) {
	status := h.rateLimiter.GetLimitersStatus()
	h.writeSuccess(w, status["config"])
}

// updateRateLimitConfig 更新限流配置
func (h *APIHandler) updateRateLimitConfig(w http.ResponseWriter, r *http.Request) {
	var config utils.RateLimitConfig
	if !h.decodeJSON(w, r, &config, "Invalid config") {
		return
	}

	h.rateLimiter.UpdateConfig(&config)
	h.writeSuccess(w, map[string]string{"message": "Rate limit config updated"})
}

// ResetRateLimit 重置限流（全部、指定IP或指定用户）
func (h *APIHandler) ResetRateLimit(w http.ResponseWriter, r *http.Request) {
	if !h.requireEnabled(w, "Rate limiter", h.rateLimiter != nil) {
		return
	}

	var req struct {
		Type     string `json:"type"` // all, ip, user
		IP       string `json:"ip"`
		Username string `json:"username"`
	}

	if !h.decodeJSON(w, r, &req, "Invalid request") {
		return
	}

	switch req.Type {
	case "all":
		h.rateLimiter.ResetAll()
	case "ip":
		if req.IP == "" {
			h.writeError(w, "IP address required", http.StatusBadRequest)
			return
		}
		h.rateLimiter.ResetIPLimiter(req.IP)
	case "user":
		if req.Username == "" {
			h.writeError(w, "Username required", http.StatusBadRequest)
			return
		}
		h.rateLimiter.ResetUserLimiter(req.Username)
	default:
		h.writeError(w, "Invalid reset type", http.StatusBadRequest)
		return
	}

	h.writeSuccess(w, map[string]string{"message": "Rate limiter reset successfully"})
}

// getUsernameFromContext 从上下文中获取用户名
func (h *APIHandler) getUsernameFromContext(r *http.Request) string {
	return r.Header.Get("X-Username")
}

// getUserIDFromContext 从上下文中获取用户ID
func (h *APIHandler) getUserIDFromContext(r *http.Request) uint {
	idStr := r.Header.Get("X-User-ID")
	if idStr == "" {
		return 0
	}
	id, _ := strconv.ParseUint(idStr, 10, 32)
	return uint(id)
}

// GetMySessions 获取当前用户的所有会话
func (h *APIHandler) GetMySessions(w http.ResponseWriter, r *http.Request) {
	if !h.requireEnabled(w, "Session service", h.sessionService != nil) {
		return
	}

	userID, ok := h.requireUserID(w, r)
	if !ok {
		return
	}

	sessions, err := h.sessionService.GetUserSessions(userID)
	if err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.writeSuccess(w, sessions)
}

// RevokeMySession 撤销当前用户的指定会话
func (h *APIHandler) RevokeMySession(w http.ResponseWriter, r *http.Request) {
	if !h.requireEnabled(w, "Session service", h.sessionService != nil) {
		return
	}

	userID, ok := h.requireUserID(w, r)
	if !ok {
		return
	}

	var req struct {
		SessionID uint `json:"session_id"`
	}

	if !h.decodeJSON(w, r, &req, "Invalid request") {
		return
	}

	if req.SessionID == 0 {
		h.writeError(w, "session_id is required", http.StatusBadRequest)
		return
	}

	// 仅允许撤销归属于当前用户的会话
	if err := h.sessionService.RevokeSessionOwnedBy(userID, req.SessionID); err != nil {
		if errors.Is(err, service.ErrSessionNotFound) {
			h.writeError(w, "Session not found", http.StatusNotFound)
			return
		}
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.writeSuccess(w, map[string]string{"message": "Session revoked successfully"})
}

// RevokeAllMySessions 撤销当前用户的所有会话
func (h *APIHandler) RevokeAllMySessions(w http.ResponseWriter, r *http.Request) {
	if !h.requireEnabled(w, "Session service", h.sessionService != nil) {
		return
	}

	userID, ok := h.requireUserID(w, r)
	if !ok {
		return
	}

	if err := h.sessionService.RevokeAllUserSessions(userID); err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.writeSuccess(w, map[string]string{"message": "All sessions revoked successfully"})
}

// ListAllSessions 获取所有会话列表（管理员）
func (h *APIHandler) ListAllSessions(w http.ResponseWriter, r *http.Request) {
	if !h.requireEnabled(w, "Session service", h.sessionService != nil) {
		return
	}

	page, pageSize := pagination(r, DefaultPageSize, MaxPageSize)

	sessions, total, err := h.sessionService.ListSessions(page, pageSize)
	if err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.writePage(w, sessions, total, page, pageSize, nil)
}

// writeJSON 是所有 JSON 响应的唯一出口（统一 Content-Type、状态码与编码）。
func writeJSON(w http.ResponseWriter, code int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(payload)
}

// writeSuccess 写入成功响应
func (h *APIHandler) writeSuccess(w http.ResponseWriter, data interface{}) {
	writeJSON(w, http.StatusOK, Response{
		Success: true,
		Data:    data,
	})
}

// writeError 写入错误响应
func (h *APIHandler) writeError(w http.ResponseWriter, message string, code int) {
	writeJSON(w, code, Response{
		Success: false,
		Message: message,
	})
	fmt.Printf("API Error [%d]: %s\n", code, message)
}

var trustedProxies = map[string]bool{
	"127.0.0.1": true,
	"::1":       true,
}

func isTrustedProxy(ip string) bool {
	return trustedProxies[ip]
}

// getClientIP 获取客户端IP（防止IP欺骗）
func getClientIP(r *http.Request) string {
	// 首先获取直接连接的IP
	directIP, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		directIP = r.RemoteAddr
	}

	// 如果直接连接的不是可信代理，直接返回RemoteAddr（防止IP欺骗）
	if !isTrustedProxy(directIP) {
		return directIP
	}

	// 只有可信代理的XFF头才可信
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		if len(parts) > 0 {
			return strings.TrimSpace(parts[0])
		}
	}

	// 检查X-Real-IP头
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return xri
	}

	return directIP
}

// HandleSecurityConfig 处理安全配置（GET/POST）
func (h *APIHandler) HandleSecurityConfig(w http.ResponseWriter, r *http.Request) {
	if !h.requireEnabled(w, "Security service", h.securityService != nil) {
		return
	}

	switch r.Method {
	case http.MethodGet:
		h.getSecurityConfig(w, r)
	case http.MethodPost, http.MethodPut:
		h.updateSecurityConfig(w, r)
	default:
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// getSecurityConfig 获取安全配置
func (h *APIHandler) getSecurityConfig(w http.ResponseWriter, r *http.Request) {
	config, err := h.securityService.GetConfig()
	if err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	h.writeSuccess(w, config)
}

// updateSecurityConfig 更新安全配置
func (h *APIHandler) updateSecurityConfig(w http.ResponseWriter, r *http.Request) {
	var config service.SecurityConfig
	if !h.decodeJSON(w, r, &config, "Invalid request") {
		return
	}

	if err := h.securityService.UpdateConfig(&config); err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// 记录审计日志
	h.logSystemConfig(r, "security_config", &config)

	h.writeSuccess(w, map[string]string{"message": "Security config updated successfully"})
}

// GetTOTPStatus 获取TOTP状态
func (h *APIHandler) GetTOTPStatus(w http.ResponseWriter, r *http.Request) {
	if !h.requireEnabled(w, "TOTP service", h.totpService != nil) {
		return
	}

	userID, ok := h.requireUserID(w, r)
	if !ok {
		return
	}

	enabled, verified, err := h.totpService.GetTOTPStatus(userID)
	if err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.writeSuccess(w, map[string]interface{}{
		"enabled":  enabled,
		"verified": verified,
	})
}

// GenerateTOTPSecret 生成TOTP密钥
func (h *APIHandler) GenerateTOTPSecret(w http.ResponseWriter, r *http.Request) {
	if !h.requireEnabled(w, "TOTP service", h.totpService != nil) {
		return
	}

	userID := h.getUserIDFromContext(r)
	username := h.getUsernameFromContext(r)
	if userID == 0 || username == "" {
		h.writeError(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	secret, otpURL, _, err := h.totpService.GenerateTOTPSecret(userID, username)
	if err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.writeSuccess(w, map[string]interface{}{
		"secret":  secret,
		"otp_url": otpURL,
	})
}

// VerifyTOTPSetup 验证TOTP设置并启用
func (h *APIHandler) VerifyTOTPSetup(w http.ResponseWriter, r *http.Request) {
	if !h.requireEnabled(w, "TOTP service", h.totpService != nil) {
		return
	}

	userID, ok := h.requireUserID(w, r)
	if !ok {
		return
	}

	var req struct {
		Code string `json:"code"`
	}

	if !h.decodeJSON(w, r, &req, "Invalid request") {
		return
	}

	if req.Code == "" {
		h.writeError(w, "Verification code required", http.StatusBadRequest)
		return
	}

	recoveryCodes, err := h.totpService.VerifyTOTPSetup(userID, req.Code)
	if err != nil {
		h.writeError(w, err.Error(), http.StatusBadRequest)
		return
	}

	// 记录审计日志
	h.logSystemConfig(r, "totp_enable", nil)

	h.writeSuccess(w, map[string]interface{}{
		"message":        "TOTP enabled successfully",
		"recovery_codes": recoveryCodes,
	})
}

// DisableTOTP 禁用TOTP
func (h *APIHandler) DisableTOTP(w http.ResponseWriter, r *http.Request) {
	if !h.requireEnabled(w, "TOTP service", h.totpService != nil) {
		return
	}

	userID, ok := h.requireUserID(w, r)
	if !ok {
		return
	}

	err := h.totpService.DisableTOTP(userID)
	if err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// 记录审计日志
	h.logSystemConfig(r, "totp_disable", nil)

	h.writeSuccess(w, map[string]string{"message": "TOTP disabled successfully"})
}

// HandleUserPreferences 处理用户偏好设置（GET/PUT）
func (h *APIHandler) HandleUserPreferences(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireUserID(w, r)
	if !ok {
		return
	}

	switch r.Method {
	case http.MethodGet:
		h.getUserPreferences(w, userID)
	case http.MethodPut, http.MethodPost:
		h.updateUserPreferences(w, r, userID)
	default:
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// getUserPreferences 获取用户偏好设置
func (h *APIHandler) getUserPreferences(w http.ResponseWriter, userID uint) {
	if !h.requireEnabled(w, "Preference service", h.userPreferenceRepo != nil) {
		return
	}

	pref, err := h.userPreferenceRepo.GetByUser(userID)
	if err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.writeSuccess(w, pref)
}

// updateUserPreferences 更新用户偏好设置
func (h *APIHandler) updateUserPreferences(w http.ResponseWriter, r *http.Request, userID uint) {
	if !h.requireEnabled(w, "Preference service", h.userPreferenceRepo != nil) {
		return
	}

	var req struct {
		RememberPassword bool   `json:"remember_password"`
		AutoLogin        bool   `json:"auto_login"`
		AutoConnect      bool   `json:"auto_connect"`
		PreferredNode    string `json:"preferred_node"`
	}

	if !h.decodeJSON(w, r, &req, "Invalid request") {
		return
	}

	updates := map[string]interface{}{
		"remember_password": req.RememberPassword,
		"auto_login":        req.AutoLogin,
		"auto_connect":      req.AutoConnect,
		"preferred_node":    req.PreferredNode,
	}

	if err := h.userPreferenceRepo.Update(userID, updates); err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// 记录审计日志
	h.logSystemConfig(r, "user_preferences_update", updates)

	h.writeSuccess(w, map[string]string{"message": "Preferences updated successfully"})
}

// GetAppVersion 返回移动端最新版本信息（公开接口，无需认证）。
//
// 版本号、下载地址与更新说明均可用环境变量覆盖，便于运维发版时无需改代码：
// ANDROID_APP_VERSION / ANDROID_APP_DOWNLOAD_URL / ANDROID_APP_NOTES。
func (h *APIHandler) GetAppVersion(w http.ResponseWriter, r *http.Request) {
	version := strings.TrimSpace(os.Getenv("ANDROID_APP_VERSION"))
	if version == "" {
		version = "1.0.0"
	}
	h.writeSuccess(w, map[string]string{
		"platform":     "android",
		"version":      version,
		"download_url": strings.TrimSpace(os.Getenv("ANDROID_APP_DOWNLOAD_URL")),
		"notes":        strings.TrimSpace(os.Getenv("ANDROID_APP_NOTES")),
		"released_at":  strings.TrimSpace(os.Getenv("ANDROID_APP_RELEASED_AT")),
	})
}
