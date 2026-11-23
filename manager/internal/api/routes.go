package api

import (
	"net/http"
	"slices"

	"aldux-proxy/manager/internal/model"
)

// 本文件集中声明"路径 → 中间件栈 → 处理函数"的装配规则。
//
// 设计意图：
//   - 单一职责：本文件只做路由装配，不含任何业务逻辑。
//   - 正交性：中间件顺序在此处统一决定，各 handler 不再关心自己怎么被套。
//   - 开闭原则：新增接口只需往 routes() 里加一行，无需改动既有 handler。

// 限流档位。认证类接口（登录/登出/刷新）按来源维度限流，
// 其余接口在认证之后按用户维度限流。
type rateLimitMode int

const (
	noRateLimit   rateLimitMode = iota // 不限流
	userRateLimit                      // 按用户限流（需先认证）
	authRateLimit                      // 按来源限流（登录类接口）
)

// route 一条 API 路由的声明。
type route struct {
	// pattern 为 http.ServeMux 的匹配模式。
	pattern string
	// handler 业务处理函数。
	handler http.HandlerFunc
	// methods 允许的 HTTP 方法；为空表示由 handler 自行按方法分发
	// （如 /api/v1/users/ 需要同时接受 POST/GET/PUT/DELETE）。
	methods []string
	// auth 为 true 时要求登录态。
	auth bool
	// perm 非空时要求对应权限。
	perm string
	// rateLimit 限流档位。
	rateLimit rateLimitMode
}

// mount 按声明装配中间件并注册到 mux。
// 装配顺序（由外到内）：指标采集 → 认证 → 限流 → 权限 → 方法校验 → 业务处理。
func (h *APIHandler) mount(mux *http.ServeMux, rt route) {
	var handler http.HandlerFunc = rt.handler

	if len(rt.methods) > 0 {
		handler = methodGuard(rt.methods, handler)
	}
	if rt.perm != "" {
		handler = h.RequirePermission(rt.perm)(handler)
	}
	switch rt.rateLimit {
	case userRateLimit:
		handler = h.RateLimitMiddleware(handler, false)
	case authRateLimit:
		handler = h.RateLimitMiddleware(handler, true)
	}
	if rt.auth {
		handler = h.AuthMiddleware(handler)
	}

	// 指标采集放在最外层：它度量的是「客户端实际收到的响应」，
	// 因此被认证/限流挡掉的请求也应计入。
	//
	// 此前 InstrumentHandler 没有任何调用方，导致 aldux_http_requests_total /
	// aldux_http_request_duration_seconds / aldux_http_requests_in_flight
	// 三个指标在线上始终为空。标签用 rt.pattern（路由模式）而非原始路径，
	// 避免带 ID 的路径造成标签基数爆炸。
	if h.metricsService != nil {
		handler = h.metricsService.InstrumentHandler(rt.pattern, handler)
	}

	mux.HandleFunc(rt.pattern, handler)
}

// methodGuard 生成只放行指定 HTTP 方法的方法守卫。
// 方法策略统一上移到路由表声明，使"某个路径允许哪些方法"在一处即可读全。
func methodGuard(allowed []string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !slices.Contains(allowed, r.Method) {
			writeJSON(w, http.StatusMethodNotAllowed, Response{
				Success: false,
				Message: "Method not allowed",
			})
			return
		}
		next(w, r)
	}
}

// routes 返回全部路由声明。新增接口在此追加一行即可。
func (h *APIHandler) routes() []route {
	const (
		get   = http.MethodGet
		post  = http.MethodPost
		put   = http.MethodPut
		del   = http.MethodDelete
		perms = model.PermSystemConfig
	)

	return []route{
		// ---- 健康检查与验证码（无需认证） ----
		{pattern: "/api/health", handler: h.HealthCheck, methods: []string{get}},
		{pattern: "/api/v1/captcha/slider", handler: h.GetSliderCaptcha, methods: []string{get}},
		{pattern: "/api/v1/captcha/slider/verify", handler: h.VerifySliderCaptcha, methods: []string{post}},
		// 移动端版本检查（公开）：返回最新 Android 版本号/下载地址/更新说明。
		{pattern: "/api/v1/app/version", handler: h.GetAppVersion, methods: []string{get}},

		// ---- 认证接口（按来源限流） ----
		{pattern: "/api/v1/auth/login", handler: h.Login, methods: []string{post}, rateLimit: authRateLimit},
		{pattern: "/api/v1/auth/logout", handler: h.Logout, methods: []string{post}, rateLimit: authRateLimit},
		{pattern: "/api/v1/auth/refresh", handler: h.RefreshToken, methods: []string{post}, rateLimit: authRateLimit},

		// ---- 用户管理 ----
		{
			pattern: "/api/v1/users", handler: h.ListUsers, methods: []string{get},
			auth: true, perm: model.PermUserManage, rateLimit: userRateLimit,
		},
		{
			// 同时承载"创建用户"(POST /api/v1/users/)与"单个用户 CRUD"，故不声明 methods。
			pattern: "/api/v1/users/", handler: h.HandleUser,
			auth: true, perm: model.PermUserManage, rateLimit: userRateLimit,
		},
		{pattern: "/api/v1/user/profile", handler: h.GetProfile, methods: []string{get}, auth: true, rateLimit: userRateLimit},
		{pattern: "/api/v1/user/password", handler: h.ChangePassword, methods: []string{post}, auth: true, rateLimit: userRateLimit},
		{
			pattern: "/api/v1/user/kick", handler: h.KickUser, methods: []string{post},
			auth: true, perm: model.PermUserManage, rateLimit: userRateLimit,
		},

		// ---- 节点管理 ----
		{
			pattern: "/api/v1/nodes", handler: h.ListNodes, methods: []string{get},
			auth: true, perm: model.PermNodeManage, rateLimit: userRateLimit,
		},
		{
			pattern: "/api/v1/nodes/", handler: h.HandleNode, methods: []string{get, del},
			auth: true, perm: model.PermNodeManage, rateLimit: userRateLimit,
		},
		{pattern: "/api/v1/nodes/online", handler: h.GetOnlineNodes, methods: []string{get}, auth: true, rateLimit: userRateLimit},
		{pattern: "/api/v1/user/nodes", handler: h.GetUserNodes, methods: []string{get}, auth: true, rateLimit: userRateLimit},

		// ---- 用户反馈 ----
		{
			pattern: "/api/v1/feedback", handler: h.HandleFeedbackRoot,
			methods: []string{get, post}, auth: true, rateLimit: userRateLimit,
		},
		{
			// 详情 / 回复 / 附件下载，由 handler 按子路径与 method 分发。
			pattern: "/api/v1/feedback/", handler: h.HandleMyFeedback,
			auth: true, rateLimit: userRateLimit,
		},
		{
			pattern: "/api/v1/admin/feedback", handler: h.AdminListFeedbacks,
			methods: []string{get}, auth: true, perm: model.PermFeedbackManage, rateLimit: userRateLimit,
		},
		{
			pattern: "/api/v1/admin/feedback/", handler: h.HandleAdminFeedback,
			auth: true, perm: model.PermFeedbackManage, rateLimit: userRateLimit,
		},

		// ---- 日志 ----
		{
			pattern: "/api/v1/logs/errors", handler: h.GetErrorLogs, methods: []string{get},
			auth: true, perm: model.PermLogView, rateLimit: userRateLimit,
		},
		{
			pattern: "/api/v1/logs/recent", handler: h.GetRecentErrors, methods: []string{get},
			auth: true, perm: model.PermLogView, rateLimit: userRateLimit,
		},
		{
			pattern: "/api/v1/logs/audit", handler: h.GetAuditLogs, methods: []string{get},
			auth: true, perm: model.PermLogView, rateLimit: userRateLimit,
		},

		// ---- 限流管理 ----
		{pattern: "/api/v1/admin/rate-limit/status", handler: h.GetRateLimitStatus, methods: []string{get}, auth: true, perm: perms},
		{pattern: "/api/v1/admin/rate-limit/config", handler: h.HandleRateLimitConfig, methods: []string{get, post, put}, auth: true, perm: perms},
		{pattern: "/api/v1/admin/rate-limit/reset", handler: h.ResetRateLimit, methods: []string{post}, auth: true, perm: perms},

		// ---- 安全配置 ----
		{pattern: "/api/v1/admin/security/config", handler: h.HandleSecurityConfig, methods: []string{get, post, put}, auth: true, perm: perms},
		{pattern: "/api/v1/admin/config/reload", handler: h.HandleConfigReload, methods: []string{post}, auth: true, perm: perms},

		// ---- 会话管理 ----
		{pattern: "/api/v1/user/sessions", handler: h.GetMySessions, methods: []string{get}, auth: true, rateLimit: userRateLimit},
		{pattern: "/api/v1/user/sessions/revoke", handler: h.RevokeMySession, methods: []string{post}, auth: true, rateLimit: userRateLimit},
		{pattern: "/api/v1/user/sessions/revoke-all", handler: h.RevokeAllMySessions, methods: []string{post}, auth: true, rateLimit: userRateLimit},
		{
			pattern: "/api/v1/admin/sessions", handler: h.ListAllSessions, methods: []string{get},
			auth: true, perm: model.PermUserManage, rateLimit: userRateLimit,
		},

		// ---- TOTP 双因素认证 ----
		{pattern: "/api/v1/user/totp/status", handler: h.GetTOTPStatus, methods: []string{get}, auth: true, rateLimit: userRateLimit},
		{pattern: "/api/v1/user/totp/generate", handler: h.GenerateTOTPSecret, methods: []string{post}, auth: true, rateLimit: userRateLimit},
		{pattern: "/api/v1/user/totp/verify", handler: h.VerifyTOTPSetup, methods: []string{post}, auth: true, rateLimit: userRateLimit},
		{pattern: "/api/v1/user/totp/disable", handler: h.DisableTOTP, methods: []string{post}, auth: true, rateLimit: userRateLimit},

		// ---- 用户偏好 ----
		{pattern: "/api/v1/user/preferences", handler: h.HandleUserPreferences, methods: []string{get, put, post}, auth: true, rateLimit: userRateLimit},

		// ---- 仪表盘 / 菜单 / 通知 ----
		{pattern: "/api/v1/dashboard/stats", handler: h.GetDashboardStats, methods: []string{get}, auth: true, rateLimit: userRateLimit},
		{pattern: "/api/v1/user/menus", handler: h.GetUserMenus, methods: []string{get}, auth: true, rateLimit: userRateLimit},
		{pattern: "/api/v1/user/notifications", handler: h.GetUserNotifications, methods: []string{get}, auth: true, rateLimit: userRateLimit},
	}
}

// Register 注册全部路由。
func (h *APIHandler) Register(mux *http.ServeMux) {
	// Prometheus 指标端点（独立 Handler，仅当指标服务已装配时暴露）
	if h.metricsService != nil {
		mux.Handle("/metrics", h.metricsService.HTTPHandler())
	}

	for _, rt := range h.routes() {
		h.mount(mux, rt)
	}
}
