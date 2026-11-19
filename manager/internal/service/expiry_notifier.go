package service

import (
	"fmt"
	"math"
	"time"

	"aldux-proxy/manager/internal/repository"
	"aldux-proxy/pkg/console"
)

// logExpiry 是到期提醒通知器的日志器。
var logExpiry = console.New("ExpiryNotifier")

// mailSender 邮件发送能力抽象（*utils.EmailNotifier 实现），便于测试注入。
type mailSender interface {
	SendEmail(to []string, subject, body string, isHTML bool) error
}

// ExpiryNotifier 到期提醒通知器（think1 4.5 遗留项接入）。
//
// 每日定时扫描未来 reminderDays 天内即将过期的启用用户，向其邮箱发送提醒邮件。
// SMTP 未配置时不会启动（由 main 包判断）。
type ExpiryNotifier struct {
	notifier     mailSender
	userRepo     repository.UserRepositoryInterface
	reminderDays int
	checkHour    int
}

// NewExpiryNotifier 创建到期提醒通知器。
// reminderDays 为提前提醒天数（<=0 时默认 7 天）。
func NewExpiryNotifier(notifier mailSender, userRepo repository.UserRepositoryInterface, reminderDays int) *ExpiryNotifier {
	if reminderDays <= 0 {
		reminderDays = 7
	}
	return &ExpiryNotifier{
		notifier:     notifier,
		userRepo:     userRepo,
		reminderDays: reminderDays,
		checkHour:    2, // 每日 02:00 执行
	}
}

// Start 启动每日检查 goroutine（首次启动时立即执行一次）。
func (n *ExpiryNotifier) Start() {
	go func() {
		if err := n.CheckAndNotify(); err != nil {
			logExpiry.Warn("initial check failed", "error", err)
		}

		for {
			now := time.Now()
			next := time.Date(now.Year(), now.Month(), now.Day(), n.checkHour, 0, 0, 0, now.Location())
			if !next.After(now) {
				next = next.Add(24 * time.Hour)
			}
			time.Sleep(time.Until(next))
			if err := n.CheckAndNotify(); err != nil {
				logExpiry.Warn("check failed", "error", err)
			}
		}
	}()
}

// CheckAndNotify 执行一次到期检查并发送提醒邮件（对外暴露，便于手动触发与测试）。
// 单用户邮件发送失败只记日志，不影响其他用户。
func (n *ExpiryNotifier) CheckAndNotify() error {
	users, err := n.userRepo.ListExpiringSoon(time.Duration(n.reminderDays) * 24 * time.Hour)
	if err != nil {
		return fmt.Errorf("list expiring users failed: %w", err)
	}

	now := time.Now()
	for _, u := range users {
		if u.Email == "" {
			continue
		}
		daysLeft := int(math.Ceil(u.ExpiresAt.Sub(now).Hours() / 24))
		if daysLeft < 0 {
			daysLeft = 0
		}
		subject := fmt.Sprintf("【Aldux Proxy】账号即将过期，请及时续费（剩余 %d 天）", daysLeft)
		body := fmt.Sprintf(
			"您好 %s：\n\n您的 Aldux Proxy 账号将于 %s 过期，剩余 %d 天。\n请及时续费，以免影响正常使用。\n\n—— Aldux Proxy",
			u.Username, u.ExpiresAt.Format("2006-01-02"), daysLeft,
		)
		if err := n.notifier.SendEmail([]string{u.Email}, subject, body, false); err != nil {
			logExpiry.Warn("send email failed", "email", u.Email, "error", err)
		}
	}
	return nil
}
