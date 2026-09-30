package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

// 本文件收敛 HTTP 层的横切关注点（方法校验、依赖可用性、认证主体、请求体解析、
// 分页与响应封装）。各 handler 只保留"业务"部分，不再重复这些骨架代码。

// ---------------------------------------------------------------------------
// 请求前置校验
// ---------------------------------------------------------------------------

// requireEnabled 校验某个可选依赖是否已装配。
// 未装配时写出 503 并返回 false；feature 用于拼装错误信息（如 "Error log repository"）。
func (h *APIHandler) requireEnabled(w http.ResponseWriter, feature string, available bool) bool {
	if available {
		return true
	}
	h.writeError(w, feature+" not enabled", http.StatusServiceUnavailable)
	return false
}

// requireUserID 取当前登录用户 ID（由 AuthMiddleware 写入请求头）。
// 未认证时写出 401 并返回 false。
func (h *APIHandler) requireUserID(w http.ResponseWriter, r *http.Request) (uint, bool) {
	userID := h.getUserIDFromContext(r)
	if userID == 0 {
		h.writeError(w, "Unauthorized", http.StatusUnauthorized)
		return 0, false
	}
	return userID, true
}

// ---------------------------------------------------------------------------
// 请求体解析
// ---------------------------------------------------------------------------

// decodeJSON 解析 JSON 请求体到 dst。
// 失败时写出 400 并返回 false；invalidMsg 为错误前缀（如 "Invalid request"）。
func (h *APIHandler) decodeJSON(w http.ResponseWriter, r *http.Request, dst interface{}, invalidMsg string) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		h.writeError(w, invalidMsg+": "+err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}

// ---------------------------------------------------------------------------
// 分页与列表响应
// ---------------------------------------------------------------------------

// 列表接口的分页边界。集中定义，避免每个 handler 各写一套魔法数字。
const (
	DefaultPageSize    = 20
	DefaultLogPageSize = 50
	MaxPageSize        = 100
)

// pagination 解析 page / page_size 查询参数。
// 非法值（非数字、越界）一律回落到默认值，因此调用方无需再判空。
func pagination(r *http.Request, defaultSize, maxSize int) (page, pageSize int) {
	query := r.URL.Query()

	page, _ = strconv.Atoi(query.Get("page"))
	if page < 1 {
		page = 1
	}

	pageSize, _ = strconv.Atoi(query.Get("page_size"))
	if pageSize < 1 || pageSize > maxSize {
		pageSize = defaultSize
	}

	return page, pageSize
}

// writePage 输出统一的分页响应体（items / total / page / size）。
// extra 用于附带筛选条件回显等附加字段，可为 nil。
func (h *APIHandler) writePage(
	w http.ResponseWriter,
	items interface{},
	total int64,
	page, pageSize int,
	extra map[string]interface{},
) {
	payload := map[string]interface{}{
		"items": items,
		"total": total,
		"page":  page,
		"size":  pageSize,
	}
	for k, v := range extra {
		payload[k] = v
	}
	h.writeSuccess(w, payload)
}

// ---------------------------------------------------------------------------
// 审计主体
// ---------------------------------------------------------------------------

// auditActor 一次写操作的主体信息。
// 此前每个 handler 都要重复三行提取 operator / clientIP / userAgent。
type auditActor struct {
	Operator  string
	ClientIP  string
	UserAgent string
}

// auditActor 从请求中提取审计主体。操作者取自 AuthMiddleware 注入的请求头，
// 未认证的接口（如登录）操作者为空字符串。
func (h *APIHandler) actor(r *http.Request) auditActor {
	return auditActor{
		Operator:  h.getUsernameFromContext(r),
		ClientIP:  getClientIP(r),
		UserAgent: r.UserAgent(),
	}
}

// bearerToken 从 Authorization 头或 token 查询参数中提取令牌。
func bearerToken(r *http.Request) string {
	if authHeader := r.Header.Get("Authorization"); strings.HasPrefix(authHeader, "Bearer ") {
		return strings.TrimPrefix(authHeader, "Bearer ")
	}
	return r.URL.Query().Get("token")
}

// logSystemConfig 记录一次系统配置变更审计（成功）。
// 此前每个调用点都要重复提取 operator / clientIP / userAgent 三件套。
func (h *APIHandler) logSystemConfig(r *http.Request, resource string, payload interface{}) {
	actor := h.actor(r)
	h.auditService.LogSystemConfig(actor.Operator, resource, actor.ClientIP, actor.UserAgent, nil, payload, true, "")
}
