package api

// 登录流程
//
// 旧实现的 Login 是一个 152 行的函数，把验证码校验、锁定检查、密码校验、
// 双因素校验、发令牌、建会话、拉节点列表全部串在一起，且把
// `h.auditService.LogLogin(req.Username, clientIP, userAgent, ...)` 这个
// 六参调用重复写了 8 遍——任何一处漏改都会写错审计记录。
//
// 这里把每个校验步骤拆成独立的、可以单独推理的函数，并用 loginCtx 收敛
// 审计所需的公共上下文。

import (
	"fmt"
	"net/http"
	"time"

	"aldux-proxy/manager/internal/model"
	"aldux-proxy/pkg/utils"
)

// loginCtx 汇集一次登录请求的公共上下文。
type loginCtx struct {
	h         *APIHandler
	username  string
	clientIP  string
	userAgent string
}

// audit 记录一次登录审计。
func (c loginCtx) audit(success bool, detail string) {
	c.h.auditService.LogLogin(c.username, c.clientIP, c.userAgent, success, detail)
}

// reject 记录失败审计并写出错误响应。
// 顺序（先审计、后响应）与旧实现保持一致。
func (c loginCtx) reject(w http.ResponseWriter, detail, message string, status int) {
	c.audit(false, detail)
	c.h.writeError(w, message, status)
}

// verifyCaptcha 校验滑块验证码，支持两种提交方式：验证 token 或 captchaId + 滑块位置。
// 返回 false 时响应已经写好。
func (h *APIHandler) verifyCaptcha(w http.ResponseWriter, req *LoginRequest, ctx loginCtx) bool {
	switch {
	case req.CaptchaToken != "":
		if !utils.ValidateCaptchaToken(req.CaptchaToken) {
			ctx.reject(w, "invalid captcha token", "验证码无效", http.StatusBadRequest)
			return false
		}
	case req.CaptchaID != "":
		verified, msg := utils.VerifySliderCaptcha(&utils.VerifyRequest{
			CaptchaID: req.CaptchaID,
			SliderX:   req.CaptchaSliderX,
		})
		if !verified {
			ctx.reject(w, "captcha failed: "+msg, msg, http.StatusBadRequest)
			return false
		}
	default:
		// 两种凭据都没提供。旧实现这条分支不写审计日志，保持一致。
		h.writeError(w, "请完成滑块验证", http.StatusBadRequest)
		return false
	}
	return true
}

// checkAccountLock 检查账户是否处于永久锁定或临时锁定状态。
func (h *APIHandler) checkAccountLock(w http.ResponseWriter, username string, ctx loginCtx) bool {
	if locked, reason := h.authService.IsPermanentlyLocked(username); locked {
		ctx.reject(w, "account permanently locked: "+reason,
			"账户已被永久锁定，请联系管理员", http.StatusForbidden)
		return false
	}

	if locked, unlockTime := h.authService.IsLockedOut(username); locked {
		remaining := int(time.Until(unlockTime).Seconds())
		ctx.reject(w, "account temporarily locked",
			fmt.Sprintf("账户已被临时锁定，请在 %d 秒后重试", remaining), http.StatusTooManyRequests)
		return false
	}
	return true
}

// rejectBadCredentials 处理密码校验失败：记录失败尝试、写审计与指标，
// 再按剩余尝试次数给出提示。调用方已持有 req 与 ctx。
func (h *APIHandler) rejectBadCredentials(w http.ResponseWriter, req *LoginRequest, ctx loginCtx) {
	h.authService.RecordLoginAttempt(req.Username, false, ctx.clientIP, ctx.userAgent)
	ctx.audit(false, "invalid credentials")
	h.recordLoginMetric(false)

	remaining := h.authService.GetRemainingAttempts(req.Username)
	if remaining > 0 {
		h.writeError(w, fmt.Sprintf("用户名或密码错误，剩余尝试次数: %d", remaining), http.StatusUnauthorized)
		return
	}
	h.writeError(w, "登录失败次数过多，账户已被临时锁定", http.StatusTooManyRequests)
}

// verifyTOTP 在用户启用了双因素认证时校验 TOTP 验证码；未启用时直接通过。
func (h *APIHandler) verifyTOTP(w http.ResponseWriter, user *model.User, code string, ctx loginCtx) bool {
	if !user.TOTPEnabled {
		return true
	}

	if h.totpService == nil {
		ctx.reject(w, "TOTP service not available", "TOTP服务不可用", http.StatusInternalServerError)
		return false
	}
	if code == "" {
		ctx.reject(w, "TOTP code required", "需要TOTP验证码", http.StatusUnauthorized)
		return false
	}
	if !h.totpService.VerifyTOTPCode(user, code) {
		ctx.reject(w, "invalid TOTP code", "TOTP验证码无效", http.StatusUnauthorized)
		return false
	}
	return true
}

// checkAdminWebAccess 区分登录来源：管理端（web）只允许 admin 角色登录，
// 普通用户仅用于桌面客户端。未显式标记 desktop 的请求一律按管理端处理。
func (h *APIHandler) checkAdminWebAccess(w http.ResponseWriter, req *LoginRequest, user *model.User, ctx loginCtx) bool {
	if req.Client == "desktop" { // 桌面客户端：所有启用用户均可登录
		return true
	}
	if user.Role != model.RoleAdmin {
		ctx.reject(w, "non-admin user attempted web login",
			"普通用户仅支持客户端登录，无法访问管理端", http.StatusForbidden)
		return false
	}
	return true
}

// recordLoginMetric 上报登录指标；指标服务未启用时是空操作。
func (h *APIHandler) recordLoginMetric(success bool) {
	if h.metricsService != nil {
		h.metricsService.RecordLoginAttempt(success)
	}
}

// issueLoginToken 生成 JWT 并落一条会话记录。
func (h *APIHandler) issueLoginToken(user *model.User, ctx loginCtx) (token string, expiresAt time.Time, err error) {
	token, tokenID, _, expiresAt, err := h.authService.GenerateToken(user.ID, user.Username, ctx.clientIP)
	if err != nil {
		return "", time.Time{}, err
	}

	if h.sessionService != nil {
		_, _ = h.sessionService.CreateSession(
			user.ID,
			user.Username,
			tokenID,
			"", // fingerprint 留待后续实现基于浏览器指纹的验证
			ctx.clientIP,
			ctx.userAgent,
			expiresAt,
		)
	}

	return token, expiresAt, nil
}

// onlineNodes 取在线节点列表；查询失败时返回空列表，而不是让登录整体失败。
func (h *APIHandler) onlineNodes() []*model.Node {
	nodes, err := h.nodeService.GetOnlineNodes()
	if err != nil {
		return []*model.Node{}
	}
	return nodes
}

// buildUserInfo 组装返回给前端的用户信息（只暴露必要字段）。
func buildUserInfo(user *model.User) map[string]interface{} {
	return map[string]interface{}{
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
}
