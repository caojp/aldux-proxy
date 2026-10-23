package api

// 用户通知
//
// 旧实现的 GetUserNotifications 是一个 81 行的函数，把三类来源完全独立的通知
// 揉在一起：管理员审计日志、管理员错误日志、普通用户的账户提示。这里拆成三个
// 各自的 build 函数，主函数只剩「按顺序拼接」这一件事。

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"aldux-proxy/manager/internal/model"
)

const (
	// notificationTimeLayout 是通知里展示时间用的格式。
	notificationTimeLayout = "2006-01-02 15:04:05"

	// errorNotificationIDOffset 让错误日志的 ID 与审计日志的 ID 空间错开，
	// 避免前端按 ID 去重时把两类通知混为一谈。
	errorNotificationIDOffset = 10000

	// auditNotificationLimit 与 errorNotificationLimit 是两类通知的条数上限。
	auditNotificationLimit = 10
	errorNotificationLimit = 5
)

// GetUserNotifications 根据用户权限返回通知列表。
// 三类来源按「审计 → 错误 → 个人」的顺序拼接，与旧实现一致。
func (h *APIHandler) GetUserNotifications(w http.ResponseWriter, r *http.Request) {
	userRole := r.Header.Get("X-User-Role")
	username := h.getUsernameFromContext(r)

	var notifications []Notification
	notifications = append(notifications, h.auditNotifications(userRole)...)
	notifications = append(notifications, h.errorNotifications(userRole)...)
	notifications = append(notifications, personalNotifications(userRole, username)...)

	// 保证序列化成 [] 而不是 null。
	if notifications == nil {
		notifications = []Notification{}
	}

	h.writeSuccess(w, notifications)
}

// auditNotifications 把最近的审计日志转成通知（需要审计查看权限）。
func (h *APIHandler) auditNotifications(userRole string) []Notification {
	if !model.HasPermission(userRole, model.PermAuditView) || h.auditService == nil {
		return nil
	}

	logs, _, err := h.auditService.Query("", "", "", "", time.Time{}, time.Time{}, 1, auditNotificationLimit)
	if err != nil {
		return nil
	}

	notifications := make([]Notification, 0, len(logs))
	for _, log := range logs {
		notifications = append(notifications, Notification{
			ID:        int(log.ID),
			Title:     fmt.Sprintf("%s - %s", log.Username, log.Action),
			Message:   auditNotificationMessage(log),
			Type:      auditNotificationType(log.Action),
			CreatedAt: log.Timestamp.Format(notificationTimeLayout),
			Read:      false,
		})
	}
	return notifications
}

// auditNotificationMessage 取审计日志的描述；Reason 为空时回退到「资源 + 动作」。
func auditNotificationMessage(log *model.AuditLog) string {
	if log.Reason != "" {
		return log.Reason
	}
	return log.Resource + " " + log.Action
}

// auditNotificationType 由动作推断通知类型。
// 优先级：warning > success > info（与旧实现中后写覆盖先写的效果一致）。
func auditNotificationType(action string) string {
	lower := strings.ToLower(action)

	if strings.Contains(lower, "delete") || strings.Contains(lower, "fail") {
		return "warning"
	}
	if action == "login" || action == "logout" {
		return "success"
	}
	return "info"
}

// errorNotifications 把最近的错误日志转成通知（需要日志查看权限）。
func (h *APIHandler) errorNotifications(userRole string) []Notification {
	if !model.HasPermission(userRole, model.PermLogView) || h.errorLogRepo == nil {
		return nil
	}

	logs, err := h.errorLogRepo.GetRecentErrors(errorNotificationLimit)
	if err != nil {
		return nil
	}

	notifications := make([]Notification, 0, len(logs))
	for _, log := range logs {
		notifications = append(notifications, Notification{
			ID:        int(log.ID) + errorNotificationIDOffset,
			Title:     fmt.Sprintf("错误: %s", log.Level),
			Message:   log.Message,
			Type:      "error",
			CreatedAt: log.CreatedAt.Format(notificationTimeLayout),
			Read:      false,
		})
	}
	return notifications
}

// personalNotifications 给非管理员用户返回两条账户提示。
func personalNotifications(userRole, username string) []Notification {
	if model.HasPermission(userRole, model.PermAuditView) {
		return nil
	}

	now := time.Now().Format(notificationTimeLayout)
	notifications := []Notification{{
		ID:        1,
		Title:     "账户安全",
		Message:   fmt.Sprintf("您的账户当前角色: %s，请定期检查会话管理", userRole),
		Type:      "info",
		CreatedAt: now,
		Read:      false,
	}}

	if username != "" {
		notifications = append(notifications, Notification{
			ID:        2,
			Title:     "登录提醒",
			Message:   fmt.Sprintf("用户 %s，请确保密码安全并启用双因素认证", username),
			Type:      "success",
			CreatedAt: now,
			Read:      false,
		})
	}
	return notifications
}
