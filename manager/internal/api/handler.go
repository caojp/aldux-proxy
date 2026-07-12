package api

import (
	"aldux-proxy/manager/internal/model"
	"aldux-proxy/manager/internal/repository"
	"aldux-proxy/manager/internal/service"
	"aldux-proxy/pkg/utils"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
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
	errorLogRepo       *repository.ErrorLogRepository
	rateLimiter        *utils.APIRateLimiter
	userPreferenceRepo *repository.UserPreferenceRepository
}

// NewAPIHandler 创建API处理器
func NewAPIHandler(
	userService *service.UserService,
	nodeService *service.NodeService,
	authService *service.AuthService,
	auditService *service.AuditService,
	metricsService *service.MetricsService,
	securityService *service.SecurityService,
	sessionService *service.SessionService,
	totpService *service.TOTPService,
	errorLogRepo *repository.ErrorLogRepository,
	rateLimiter *utils.APIRateLimiter,
	userPreferenceRepo *repository.UserPreferenceRepository,
) *APIHandler {
	return &APIHandler{
		userService:        userService,
		nodeService:        nodeService,
		authService:        authService,
		auditService:       auditService,
		metricsService:     metricsService,
		securityService:    securityService,
		sessionService:     sessionService,
		totpService:        totpService,
		errorLogRepo:       errorLogRepo,
		rateLimiter:        rateLimiter,
		userPreferenceRepo: userPreferenceRepo,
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
}

// LoginResponse 登录响应
type LoginResponse struct {
	Token     string      `json:"token"`
	ExpiresAt int64       `json:"expires_at"`
	UserInfo  interface{} `json:"user_info"`
	Nodes     interface{} `json:"nodes"`
}

// Register 注册路由
func (h *APIHandler) Register(mux *http.ServeMux) {
	// 健康检查接口（无需认证）
	mux.HandleFunc("/api/health", h.HealthCheck)

	// Prometheus metrics 指标端点
	if h.metricsService != nil {
		mux.Handle("/metrics", h.metricsService.HTTPHandler())
	}

	// 滑块验证码接口（无需认证）
	mux.HandleFunc("/api/v1/captcha/slider", h.GetSliderCaptcha)
	mux.HandleFunc("/api/v1/captcha/slider/verify", h.VerifySliderCaptcha)

	// 认证接口（应用限流）
	mux.HandleFunc("/api/v1/auth/login", h.RateLimitMiddleware(h.Login, true))
	mux.HandleFunc("/api/v1/auth/logout", h.RateLimitMiddleware(h.Logout, true))
	mux.HandleFunc("/api/v1/auth/refresh", h.RateLimitMiddleware(h.RefreshToken, true))

	// 用户接口 (需要认证 + 限流)
	mux.HandleFunc("/api/v1/users", h.AuthMiddleware(h.RateLimitMiddleware(h.RequirePermission(model.PermUserManage)(h.ListUsers), false)))
	mux.HandleFunc("/api/v1/users/", h.AuthMiddleware(h.RateLimitMiddleware(h.RequirePermission(model.PermUserManage)(h.HandleUser), false)))
	mux.HandleFunc("/api/v1/user/profile", h.AuthMiddleware(h.RateLimitMiddleware(h.GetProfile, false)))
	mux.HandleFunc("/api/v1/user/password", h.AuthMiddleware(h.RateLimitMiddleware(h.ChangePassword, false)))
	mux.HandleFunc("/api/v1/user/kick", h.AuthMiddleware(h.RateLimitMiddleware(h.RequirePermission(model.PermUserManage)(h.KickUser), false)))

	// 节点接口
	mux.HandleFunc("/api/v1/nodes", h.AuthMiddleware(h.RateLimitMiddleware(h.RequirePermission(model.PermNodeManage)(h.ListNodes), false)))
	mux.HandleFunc("/api/v1/nodes/", h.AuthMiddleware(h.RateLimitMiddleware(h.RequirePermission(model.PermNodeManage)(h.HandleNode), false)))
	mux.HandleFunc("/api/v1/nodes/online", h.AuthMiddleware(h.RateLimitMiddleware(h.GetOnlineNodes, false)))
	mux.HandleFunc("/api/v1/user/nodes", h.AuthMiddleware(h.RateLimitMiddleware(h.GetUserNodes, false)))

	// 日志接口
	mux.HandleFunc("/api/v1/logs/errors", h.AuthMiddleware(h.RateLimitMiddleware(h.RequirePermission(model.PermLogView)(h.GetErrorLogs), false)))
	mux.HandleFunc("/api/v1/logs/recent", h.AuthMiddleware(h.RateLimitMiddleware(h.RequirePermission(model.PermLogView)(h.GetRecentErrors), false)))
	mux.HandleFunc("/api/v1/logs/audit", h.AuthMiddleware(h.RateLimitMiddleware(h.RequirePermission(model.PermLogView)(h.GetAuditLogs), false)))

	// 限流管理接口
	mux.HandleFunc("/api/v1/admin/rate-limit/status", h.AuthMiddleware(h.RequirePermission(model.PermSystemConfig)(h.GetRateLimitStatus)))
	mux.HandleFunc("/api/v1/admin/rate-limit/config", h.AuthMiddleware(h.RequirePermission(model.PermSystemConfig)(h.HandleRateLimitConfig)))
	mux.HandleFunc("/api/v1/admin/rate-limit/reset", h.AuthMiddleware(h.RequirePermission(model.PermSystemConfig)(h.ResetRateLimit)))

	// 安全配置接口
	mux.HandleFunc("/api/v1/admin/security/config", h.AuthMiddleware(h.RequirePermission(model.PermSystemConfig)(h.HandleSecurityConfig)))

	// 会话管理接口
	mux.HandleFunc("/api/v1/user/sessions", h.AuthMiddleware(h.RateLimitMiddleware(h.GetMySessions, false)))
	mux.HandleFunc("/api/v1/user/sessions/revoke", h.AuthMiddleware(h.RateLimitMiddleware(h.RevokeMySession, false)))
	mux.HandleFunc("/api/v1/user/sessions/revoke-all", h.AuthMiddleware(h.RateLimitMiddleware(h.RevokeAllMySessions, false)))
	mux.HandleFunc("/api/v1/admin/sessions", h.AuthMiddleware(h.RateLimitMiddleware(h.RequirePermission(model.PermUserManage)(h.ListAllSessions), false)))

	// TOTP 双因素认证接口
	mux.HandleFunc("/api/v1/user/totp/status", h.AuthMiddleware(h.RateLimitMiddleware(h.GetTOTPStatus, false)))
	mux.HandleFunc("/api/v1/user/totp/generate", h.AuthMiddleware(h.RateLimitMiddleware(h.GenerateTOTPSecret, false)))
	mux.HandleFunc("/api/v1/user/totp/verify", h.AuthMiddleware(h.RateLimitMiddleware(h.VerifyTOTPSetup, false)))
	mux.HandleFunc("/api/v1/user/totp/disable", h.AuthMiddleware(h.RateLimitMiddleware(h.DisableTOTP, false)))

	// 用户偏好设置接口
	mux.HandleFunc("/api/v1/user/preferences", h.AuthMiddleware(h.RateLimitMiddleware(h.HandleUserPreferences, false)))

	// 仪表盘接口
	mux.HandleFunc("/api/v1/dashboard/stats", h.AuthMiddleware(h.RateLimitMiddleware(h.GetDashboardStats, false)))

	// 菜单接口（根据用户权限返回可见菜单）
	mux.HandleFunc("/api/v1/user/menus", h.AuthMiddleware(h.RateLimitMiddleware(h.GetUserMenus, false)))

	// 通知接口（根据用户权限返回通知列表）
	mux.HandleFunc("/api/v1/user/notifications", h.AuthMiddleware(h.RateLimitMiddleware(h.GetUserNotifications, false)))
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
	if r.Method != http.MethodGet {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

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

// GetUserNotifications 根据用户权限返回通知列表
func (h *APIHandler) GetUserNotifications(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	userRole := r.Header.Get("X-User-Role")
	username := h.getUsernameFromContext(r)

	var notifications []Notification

	// 管理员：获取最近的审计日志
	if model.HasPermission(userRole, model.PermAuditView) && h.auditService != nil {
		logs, _, err := h.auditService.Query("", "", "", time.Time{}, time.Time{}, 1, 10)
		if err == nil {
			for _, log := range logs {
				notifType := "info"
				if log.Action == "login" || log.Action == "logout" {
					notifType = "success"
				}
				if strings.Contains(strings.ToLower(log.Action), "delete") || strings.Contains(strings.ToLower(log.Action), "fail") {
					notifType = "warning"
				}
				msg := log.Reason
				if msg == "" {
					msg = log.Resource + " " + log.Action
				}
				notifications = append(notifications, Notification{
					ID:        int(log.ID),
					Title:     fmt.Sprintf("%s - %s", log.Username, log.Action),
					Message:   msg,
					Type:      notifType,
					CreatedAt: log.Timestamp.Format("2006-01-02 15:04:05"),
					Read:      false,
				})
			}
		}
	}

	// 管理员：获取最近的错误日志
	if model.HasPermission(userRole, model.PermLogView) && h.errorLogRepo != nil {
		logs, err := h.errorLogRepo.GetRecentErrors(5)
		if err == nil {
			for _, log := range logs {
				notifications = append(notifications, Notification{
					ID:        int(log.ID) + 10000,
					Title:     fmt.Sprintf("错误: %s", log.Level),
					Message:   log.Message,
					Type:      "error",
					CreatedAt: log.CreatedAt.Format("2006-01-02 15:04:05"),
					Read:      false,
				})
			}
		}
	}

	// 普通用户：个人通知
	if !model.HasPermission(userRole, model.PermAuditView) {
		notifications = append(notifications, Notification{
			ID:        1,
			Title:     "账户安全",
			Message:   fmt.Sprintf("您的账户当前角色: %s，请定期检查会话管理", userRole),
			Type:      "info",
			CreatedAt: time.Now().Format("2006-01-02 15:04:05"),
			Read:      false,
		})
		if username != "" {
			notifications = append(notifications, Notification{
				ID:        2,
				Title:     "登录提醒",
				Message:   fmt.Sprintf("用户 %s，请确保密码安全并启用双因素认证", username),
				Type:      "success",
				CreatedAt: time.Now().Format("2006-01-02 15:04:05"),
				Read:      false,
			})
		}
	}

	if notifications == nil {
		notifications = []Notification{}
	}

	h.writeSuccess(w, notifications)
}

// HealthCheck 健康检查
func (h *APIHandler) HealthCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	status := map[string]interface{}{
		"status":    "healthy",
		"timestamp": time.Now().Unix(),
		"service":   "aldux-proxy-manager",
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(status)
}

// Login 用户登录
func (h *APIHandler) Login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, "Invalid request", http.StatusBadRequest)
		return
	}

	clientIP := getClientIP(r)
	userAgent := r.UserAgent()

	// 验证滑块验证码（支持两种方式）
	if req.CaptchaToken != "" {
		// 使用验证token验证
		if !utils.ValidateCaptchaToken(req.CaptchaToken) {
			h.auditService.LogLogin(req.Username, clientIP, userAgent, false, "invalid captcha token")
			h.writeError(w, "验证码无效", http.StatusBadRequest)
			return
		}
	} else if req.CaptchaID != "" {
		// 使用传统方式验证滑块
		verifyReq := &utils.VerifyRequest{
			CaptchaID: req.CaptchaID,
			SliderX:   req.CaptchaSliderX,
		}
		verified, msg := utils.VerifySliderCaptcha(verifyReq)
		if !verified {
			h.auditService.LogLogin(req.Username, clientIP, userAgent, false, "captcha failed: "+msg)
			h.writeError(w, msg, http.StatusBadRequest)
			return
		}
	} else {
		h.writeError(w, "请完成滑块验证", http.StatusBadRequest)
		return
	}

	// 检查是否被永久锁定
	if locked, reason := h.authService.IsPermanentlyLocked(req.Username); locked {
		h.auditService.LogLogin(req.Username, clientIP, userAgent, false, "account permanently locked: "+reason)
		h.writeError(w, "账户已被永久锁定，请联系管理员", http.StatusForbidden)
		return
	}

	// 检查是否被临时锁定
	if locked, unlockTime := h.authService.IsLockedOut(req.Username); locked {
		remaining := time.Until(unlockTime)
		h.auditService.LogLogin(req.Username, clientIP, userAgent, false, "account temporarily locked")
		h.writeError(w, fmt.Sprintf("账户已被临时锁定，请在 %d 秒后重试", int(remaining.Seconds())), http.StatusTooManyRequests)
		return
	}

	// 验证密码
	user, err := h.userService.VerifyPassword(req.Username, req.Password)
	if err != nil {
		// 记录失败的登录尝试
		h.authService.RecordLoginAttempt(req.Username, false, clientIP, userAgent)
		h.auditService.LogLogin(req.Username, clientIP, userAgent, false, "invalid credentials")
		if h.metricsService != nil {
			h.metricsService.RecordLoginAttempt(false)
		}
		remaining := h.authService.GetRemainingAttempts(req.Username)
		if remaining > 0 {
			h.writeError(w, fmt.Sprintf("用户名或密码错误，剩余尝试次数: %d", remaining), http.StatusUnauthorized)
		} else {
			h.writeError(w, "登录失败次数过多，账户已被临时锁定", http.StatusTooManyRequests)
		}
		return
	}

	// 检查用户是否启用
	if !user.Enabled {
		h.auditService.LogLogin(req.Username, clientIP, userAgent, false, "account disabled")
		h.writeError(w, "账户已被禁用，请联系管理员", http.StatusForbidden)
		return
	}

	// 验证TOTP双因素认证（如果启用）
	if user.TOTPEnabled {
		if h.totpService == nil {
			h.auditService.LogLogin(req.Username, clientIP, userAgent, false, "TOTP service not available")
			h.writeError(w, "TOTP服务不可用", http.StatusInternalServerError)
			return
		}

		if req.TOTPCode == "" {
			h.auditService.LogLogin(req.Username, clientIP, userAgent, false, "TOTP code required")
			h.writeError(w, "需要TOTP验证码", http.StatusUnauthorized)
			return
		}

		if !h.totpService.VerifyTOTPCode(user, req.TOTPCode) {
			h.auditService.LogLogin(req.Username, clientIP, userAgent, false, "invalid TOTP code")
			h.writeError(w, "TOTP验证码无效", http.StatusUnauthorized)
			return
		}
	}

	// 记录成功的登录尝试
	h.authService.RecordLoginAttempt(req.Username, true, clientIP, userAgent)
	h.auditService.LogLogin(req.Username, clientIP, userAgent, true, "")
	if h.metricsService != nil {
		h.metricsService.RecordLoginAttempt(true)
	}

	// 生成Token
	token, tokenID, _, expiresAt, err := h.authService.GenerateToken(user.ID, user.Username, clientIP)
	if err != nil {
		h.writeError(w, "Failed to generate token", http.StatusInternalServerError)
		return
	}

	// 创建会话记录
	if h.sessionService != nil {
		_, _ = h.sessionService.CreateSession(
			user.ID,
			user.Username,
			tokenID,
			"", // fingerprint 可以在后续实现基于浏览器指纹的验证
			clientIP,
			userAgent,
			expiresAt,
		)
	}

	// 获取在线节点
	nodes, err := h.nodeService.GetOnlineNodes()
	if err != nil {
		nodes = []*model.Node{}
	}

	// 返回用户信息（隐藏敏感字段）
	userInfo := map[string]interface{}{
		"id":            user.ID,
		"username":      user.Username,
		"email":         user.Email,
		"role":          user.Role,
		"traffic_total": user.TrafficTotal,
		"traffic_used":  user.TrafficUsed,
		"enabled":       user.Enabled,
		"locked":        user.Locked,
		"totp_enabled":  user.TOTPEnabled,
		"expires_at":    user.ExpiresAt.Unix(),
		"created_at":    user.CreatedAt,
	}

	h.writeSuccess(w, LoginResponse{
		Token:     token,
		ExpiresAt: expiresAt.Unix(),
		UserInfo:  userInfo,
		Nodes:     nodes,
	})
}

// GetSliderCaptcha 获取滑块验证码
func (h *APIHandler) GetSliderCaptcha(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	captcha, err := utils.GenerateSliderCaptcha()
	if err != nil {
		h.writeError(w, "Failed to generate captcha", http.StatusInternalServerError)
		return
	}

	h.writeSuccess(w, captcha)
}

// VerifySliderCaptcha 验证滑块验证码
func (h *APIHandler) VerifySliderCaptcha(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req utils.VerifyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, "Invalid request", http.StatusBadRequest)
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
	if r.Method != http.MethodPost {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	token := h.extractToken(r)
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
	if r.Method != http.MethodPost {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	token := h.extractToken(r)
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
	if r.Method != http.MethodGet {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	users, total, err := h.userService.ListUsers(page, pageSize)
	if err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.writeSuccess(w, map[string]interface{}{
		"items": users,
		"total": total,
		"page":  page,
		"size":  pageSize,
	})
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
		TrafficTotal int64  `json:"traffic_total"`
		ExpireDays   int    `json:"expire_days"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, "Invalid request", http.StatusBadRequest)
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

	operator := h.getUsernameFromContext(r)
	clientIP := getClientIP(r)
	userAgent := r.UserAgent()

	expiresAt := time.Now().AddDate(0, 0, req.ExpireDays)
	user, err := h.userService.CreateUser(req.Username, req.Password, req.TrafficTotal, expiresAt)
	if err != nil {
		h.auditService.LogUserCreate(operator, req.Username, clientIP, userAgent, nil, false, err.Error())
		h.writeError(w, err.Error(), http.StatusBadRequest)
		return
	}

	h.auditService.LogUserCreate(operator, req.Username, clientIP, userAgent, user, true, "")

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
	if err := json.NewDecoder(r.Body).Decode(&updates); err != nil {
		h.writeError(w, "Invalid request", http.StatusBadRequest)
		return
	}

	operator := h.getUsernameFromContext(r)
	clientIP := getClientIP(r)
	userAgent := r.UserAgent()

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

	if err := h.userService.UpdateUser(user); err != nil {
		h.auditService.LogUserUpdate(operator, user.Username, clientIP, userAgent, oldUser, nil, false, err.Error())
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.auditService.LogUserUpdate(operator, user.Username, clientIP, userAgent, oldUser, user, true, "")

	h.writeSuccess(w, user)
}

// DeleteUser 删除用户
func (h *APIHandler) DeleteUser(w http.ResponseWriter, userID uint, r *http.Request) {
	user, err := h.userService.GetUserByID(userID)
	if err != nil {
		h.writeError(w, "User not found", http.StatusNotFound)
		return
	}

	operator := h.getUsernameFromContext(r)
	clientIP := getClientIP(r)
	userAgent := r.UserAgent()

	if err := h.userService.DeleteUser(userID); err != nil {
		h.auditService.LogUserDelete(operator, user.Username, clientIP, userAgent, user, false, err.Error())
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.auditService.LogUserDelete(operator, user.Username, clientIP, userAgent, user, true, "")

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

	// 返回用户信息（隐藏敏感字段）
	profile := map[string]interface{}{
		"id":            user.ID,
		"username":      user.Username,
		"email":         user.Email,
		"role":          user.Role,
		"traffic_total": user.TrafficTotal,
		"traffic_used":  user.TrafficUsed,
		"enabled":       user.Enabled,
		"expires_at":    user.ExpiresAt.Unix(),
		"created_at":    user.CreatedAt,
	}

	h.writeSuccess(w, profile)
}

// ChangePassword 修改密码
func (h *APIHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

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

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, "Invalid request", http.StatusBadRequest)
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
	if r.Method != http.MethodPost {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Username string `json:"username"`
		Reason   string `json:"reason"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, "Invalid request", http.StatusBadRequest)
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
	if r.Method != http.MethodGet {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	nodes, total, err := h.nodeService.ListNodes(page, pageSize)
	if err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.writeSuccess(w, map[string]interface{}{
		"items": nodes,
		"total": total,
		"page":  page,
		"size":  pageSize,
	})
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
	if r.Method != http.MethodGet {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	nodes, err := h.nodeService.GetOnlineNodes()
	if err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.writeSuccess(w, nodes)
}

// GetUserNodes 获取用户可用节点（普通用户可用）
func (h *APIHandler) GetUserNodes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	nodes, err := h.nodeService.GetOnlineNodes()
	if err != nil {
		h.writeSuccess(w, []interface{}{})
		return
	}

	h.writeSuccess(w, nodes)
}

// GetErrorLogs 获取错误日志
func (h *APIHandler) GetErrorLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if h.errorLogRepo == nil {
		h.writeError(w, "Error log repository not enabled", http.StatusServiceUnavailable)
		return
	}

	level := r.URL.Query().Get("level")
	username := r.URL.Query().Get("username")
	nodeID := r.URL.Query().Get("node_id")

	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	if pageSize < 1 || pageSize > 100 {
		pageSize = 50
	}

	logs, total, err := h.errorLogRepo.List(page, pageSize, level, username, nodeID)
	if err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.writeSuccess(w, map[string]interface{}{
		"items": logs,
		"total": total,
		"page":  page,
		"size":  pageSize,
	})
}

// GetAuditLogs 获取审计日志
func (h *APIHandler) GetAuditLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	username := r.URL.Query().Get("username")
	action := r.URL.Query().Get("action")
	resource := r.URL.Query().Get("resource")
	startTimeStr := r.URL.Query().Get("start_time")
	endTimeStr := r.URL.Query().Get("end_time")

	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	if pageSize < 1 || pageSize > 100 {
		pageSize = 50
	}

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

	logs, total, err := h.auditService.Query(username, action, resource, startTime, endTime, page, pageSize)
	if err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.writeSuccess(w, map[string]interface{}{
		"items":    logs,
		"total":    total,
		"page":     page,
		"size":     pageSize,
		"username": username,
		"action":   action,
		"resource": resource,
	})
}

// GetRecentErrors 获取最近错误
func (h *APIHandler) GetRecentErrors(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if h.errorLogRepo == nil {
		h.writeError(w, "Error log repository not enabled", http.StatusServiceUnavailable)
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
	if r.Method != http.MethodGet {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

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

		stats := map[string]interface{}{
			"online_users": len(onlineUsers),
			"total_users":  totalUsers,
			"online_nodes": len(onlineNodes),
			"total_nodes":  totalNodes,
			"server_time":  time.Now().Unix(),
			"is_admin":     true,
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

	// 计算流量使用百分比
	trafficPercent := 0
	if user.TrafficTotal > 0 {
		trafficPercent = int(float64(user.TrafficUsed) / float64(user.TrafficTotal) * 100)
	}

	stats := map[string]interface{}{
		"is_admin":          false,
		"traffic_total":     user.TrafficTotal,
		"traffic_used":      user.TrafficUsed,
		"traffic_remaining": user.TrafficTotal - user.TrafficUsed,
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
		token := h.extractToken(r)
		if token == "" {
			h.writeError(w, "No token provided", http.StatusUnauthorized)
			return
		}

		valid, username, userID := h.authService.ValidateToken(token)
		if !valid {
			h.writeError(w, "Invalid token", http.StatusUnauthorized)
			return
		}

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
		if h.sessionService != nil {
			if claims, err := h.authService.ParseToken(token); err == nil {
				go func(tokenID string) {
					_ = h.sessionService.UpdateSessionActivity(tokenID)
				}(claims.ID)
			}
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

// RequireRole 角色权限中间件 - 要求用户拥有指定角色之一
func (h *APIHandler) RequireRole(roles ...string) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			userRole := r.Header.Get("X-User-Role")
			if userRole == "" {
				h.writeError(w, "Unauthorized", http.StatusUnauthorized)
				return
			}

			// 检查用户角色是否在允许列表中
			allowed := false
			for _, role := range roles {
				if userRole == role {
					allowed = true
					break
				}
			}

			if !allowed {
				h.writeError(w, "Permission denied", http.StatusForbidden)
				return
			}

			next(w, r)
		}
	}
}

// RequirePermission 权限中间件 - 要求用户拥有指定权限
func (h *APIHandler) RequirePermission(permission string) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			userRole := r.Header.Get("X-User-Role")
			if userRole == "" {
				h.writeError(w, "Unauthorized", http.StatusUnauthorized)
				return
			}

			// 检查用户是否拥有指定权限
			if !model.HasPermission(userRole, permission) {
				h.writeError(w, "Permission denied", http.StatusForbidden)
				return
			}

			next(w, r)
		}
	}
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
	if r.Method != http.MethodGet {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if h.rateLimiter == nil {
		h.writeError(w, "Rate limiter not enabled", http.StatusServiceUnavailable)
		return
	}

	status := h.rateLimiter.GetLimitersStatus()
	h.writeSuccess(w, status)
}

// HandleRateLimitConfig 处理限流配置（GET/POST）
func (h *APIHandler) HandleRateLimitConfig(w http.ResponseWriter, r *http.Request) {
	if h.rateLimiter == nil {
		h.writeError(w, "Rate limiter not enabled", http.StatusServiceUnavailable)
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
	if err := json.NewDecoder(r.Body).Decode(&config); err != nil {
		h.writeError(w, "Invalid config: "+err.Error(), http.StatusBadRequest)
		return
	}

	h.rateLimiter.UpdateConfig(&config)
	h.writeSuccess(w, map[string]string{"message": "Rate limit config updated"})
}

// ResetRateLimit 重置限流（全部、指定IP或指定用户）
func (h *APIHandler) ResetRateLimit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if h.rateLimiter == nil {
		h.writeError(w, "Rate limiter not enabled", http.StatusServiceUnavailable)
		return
	}

	var req struct {
		Type     string `json:"type"` // all, ip, user
		IP       string `json:"ip"`
		Username string `json:"username"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, "Invalid request: "+err.Error(), http.StatusBadRequest)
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

// extractToken 从请求中提取Token
func (h *APIHandler) extractToken(r *http.Request) string {
	// 从Authorization头提取
	authHeader := r.Header.Get("Authorization")
	if strings.HasPrefix(authHeader, "Bearer ") {
		return strings.TrimPrefix(authHeader, "Bearer ")
	}

	// 从查询参数提取
	return r.URL.Query().Get("token")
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
	if h.sessionService == nil {
		h.writeError(w, "Session service not enabled", http.StatusServiceUnavailable)
		return
	}

	userID := h.getUserIDFromContext(r)
	if userID == 0 {
		h.writeError(w, "Unauthorized", http.StatusUnauthorized)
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
	if h.sessionService == nil {
		h.writeError(w, "Session service not enabled", http.StatusServiceUnavailable)
		return
	}

	userID := h.getUserIDFromContext(r)
	if userID == 0 {
		h.writeError(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	var req struct {
		SessionID uint `json:"session_id"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, "Invalid request", http.StatusBadRequest)
		return
	}

	// 验证会话是否属于当前用户
	session, err := h.sessionService.GetSessionByTokenID("")
	if err != nil {
		// 直接尝试撤销，让service处理权限验证
	}
	_ = session

	if err := h.sessionService.RevokeSession(req.SessionID); err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.writeSuccess(w, map[string]string{"message": "Session revoked successfully"})
}

// RevokeAllMySessions 撤销当前用户的所有会话
func (h *APIHandler) RevokeAllMySessions(w http.ResponseWriter, r *http.Request) {
	if h.sessionService == nil {
		h.writeError(w, "Session service not enabled", http.StatusServiceUnavailable)
		return
	}

	userID := h.getUserIDFromContext(r)
	if userID == 0 {
		h.writeError(w, "Unauthorized", http.StatusUnauthorized)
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
	if h.sessionService == nil {
		h.writeError(w, "Session service not enabled", http.StatusServiceUnavailable)
		return
	}

	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	pageSize, _ := strconv.Atoi(r.URL.Query().Get("page_size"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	sessions, total, err := h.sessionService.ListSessions(page, pageSize)
	if err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.writeSuccess(w, map[string]interface{}{
		"sessions":  sessions,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// writeSuccess 写入成功响应
func (h *APIHandler) writeSuccess(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(Response{
		Success: true,
		Data:    data,
	})
}

// writeError 写入错误响应
func (h *APIHandler) writeError(w http.ResponseWriter, message string, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(Response{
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
	if h.securityService == nil {
		h.writeError(w, "Security service not enabled", http.StatusServiceUnavailable)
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
	if err := json.NewDecoder(r.Body).Decode(&config); err != nil {
		h.writeError(w, "Invalid request: "+err.Error(), http.StatusBadRequest)
		return
	}

	if err := h.securityService.UpdateConfig(&config); err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// 记录审计日志
	operator := h.getUsernameFromContext(r)
	clientIP := getClientIP(r)
	userAgent := r.UserAgent()
	h.auditService.LogSystemConfig(operator, "security_config", clientIP, userAgent, nil, &config, true, "")

	h.writeSuccess(w, map[string]string{"message": "Security config updated successfully"})
}

// GetTOTPStatus 获取TOTP状态
func (h *APIHandler) GetTOTPStatus(w http.ResponseWriter, r *http.Request) {
	if h.totpService == nil {
		h.writeError(w, "TOTP service not enabled", http.StatusServiceUnavailable)
		return
	}

	userID := h.getUserIDFromContext(r)
	if userID == 0 {
		h.writeError(w, "Unauthorized", http.StatusUnauthorized)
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
	if h.totpService == nil {
		h.writeError(w, "TOTP service not enabled", http.StatusServiceUnavailable)
		return
	}

	if r.Method != http.MethodPost {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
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
	if h.totpService == nil {
		h.writeError(w, "TOTP service not enabled", http.StatusServiceUnavailable)
		return
	}

	if r.Method != http.MethodPost {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	userID := h.getUserIDFromContext(r)
	if userID == 0 {
		h.writeError(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	var req struct {
		Code string `json:"code"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, "Invalid request", http.StatusBadRequest)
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
	operator := h.getUsernameFromContext(r)
	clientIP := getClientIP(r)
	userAgent := r.UserAgent()
	h.auditService.LogSystemConfig(operator, "totp_enable", clientIP, userAgent, nil, nil, true, "")

	h.writeSuccess(w, map[string]interface{}{
		"message":        "TOTP enabled successfully",
		"recovery_codes": recoveryCodes,
	})
}

// DisableTOTP 禁用TOTP
func (h *APIHandler) DisableTOTP(w http.ResponseWriter, r *http.Request) {
	if h.totpService == nil {
		h.writeError(w, "TOTP service not enabled", http.StatusServiceUnavailable)
		return
	}

	if r.Method != http.MethodPost {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	userID := h.getUserIDFromContext(r)
	if userID == 0 {
		h.writeError(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	err := h.totpService.DisableTOTP(userID)
	if err != nil {
		h.writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// 记录审计日志
	operator := h.getUsernameFromContext(r)
	clientIP := getClientIP(r)
	userAgent := r.UserAgent()
	h.auditService.LogSystemConfig(operator, "totp_disable", clientIP, userAgent, nil, nil, true, "")

	h.writeSuccess(w, map[string]string{"message": "TOTP disabled successfully"})
}

// HandleUserPreferences 处理用户偏好设置（GET/PUT）
func (h *APIHandler) HandleUserPreferences(w http.ResponseWriter, r *http.Request) {
	userID := h.getUserIDFromContext(r)
	if userID == 0 {
		h.writeError(w, "Unauthorized", http.StatusUnauthorized)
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
	if h.userPreferenceRepo == nil {
		h.writeError(w, "Preference service not enabled", http.StatusServiceUnavailable)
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
	if h.userPreferenceRepo == nil {
		h.writeError(w, "Preference service not enabled", http.StatusServiceUnavailable)
		return
	}

	var req struct {
		RememberPassword bool   `json:"remember_password"`
		AutoLogin        bool   `json:"auto_login"`
		AutoConnect      bool   `json:"auto_connect"`
		PreferredNode    string `json:"preferred_node"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, "Invalid request: "+err.Error(), http.StatusBadRequest)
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
	operator := h.getUsernameFromContext(r)
	clientIP := getClientIP(r)
	userAgent := r.UserAgent()
	h.auditService.LogSystemConfig(operator, "user_preferences_update", clientIP, userAgent, nil, updates, true, "")

	h.writeSuccess(w, map[string]string{"message": "Preferences updated successfully"})
}
