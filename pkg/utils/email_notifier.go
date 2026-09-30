package utils

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"strings"
	"sync"
	"time"
)

// timeLayout 告警邮件里统一的时间格式
const timeLayout = "2006-01-02 15:04:05"

// EmailConfig 邮件配置
type EmailConfig struct {
	SMTPHost   string
	SMTPPort   int
	Username   string
	Password   string
	FromEmail  string
	FromName   string
	UseTLS     bool
	SkipVerify bool
}

// EmailNotifier 邮件通知器
type EmailNotifier struct {
	config EmailConfig
}

// NewEmailNotifier 创建邮件通知器
func NewEmailNotifier(config EmailConfig) *EmailNotifier {
	return &EmailNotifier{
		config: config,
	}
}

// SendEmail 发送邮件
func (en *EmailNotifier) SendEmail(to []string, subject, body string, isHTML bool) error {
	if len(to) == 0 {
		return fmt.Errorf("no recipient specified")
	}

	message := en.buildMessage(to, subject, body, isHTML)
	addr := fmt.Sprintf("%s:%d", en.config.SMTPHost, en.config.SMTPPort)

	var auth smtp.Auth
	if en.config.Username != "" && en.config.Password != "" {
		auth = smtp.PlainAuth("", en.config.Username, en.config.Password, en.config.SMTPHost)
	}

	if en.config.UseTLS {
		return en.sendWithTLS(addr, auth, to, message)
	}

	return smtp.SendMail(addr, auth, en.config.FromEmail, to, message)
}

// buildMessage 拼装完整的邮件原文（头 + 空行 + 正文）
func (en *EmailNotifier) buildMessage(to []string, subject, body string, isHTML bool) []byte {
	contentType := "text/plain; charset=UTF-8"
	if isHTML {
		contentType = "text/html; charset=UTF-8"
	}

	headers := []struct{ key, value string }{
		{"From", fmt.Sprintf("%s <%s>", en.config.FromName, en.config.FromEmail)},
		{"To", strings.Join(to, ", ")},
		{"Subject", subject},
		{"Date", time.Now().Format(time.RFC1123Z)},
		{"MIME-Version", "1.0"},
		{"Content-Type", contentType},
	}

	var sb strings.Builder
	for _, h := range headers {
		fmt.Fprintf(&sb, "%s: %s\r\n", h.key, h.value)
	}
	sb.WriteString("\r\n")
	sb.WriteString(body)

	return []byte(sb.String())
}

// sendWithTLS 使用TLS发送邮件
func (en *EmailNotifier) sendWithTLS(addr string, auth smtp.Auth, to []string, message []byte) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		// addr 由 host:port 拼成，解析失败时退化为整体作为主机名
		host = addr
	}

	tlsConfig := &tls.Config{
		InsecureSkipVerify: en.config.SkipVerify,
		ServerName:         host,
	}

	conn, err := tls.Dial("tcp", addr, tlsConfig)
	if err != nil {
		return err
	}
	defer conn.Close()

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer client.Close()

	if auth != nil {
		if err := client.Auth(auth); err != nil {
			return err
		}
	}

	if err := client.Mail(en.config.FromEmail); err != nil {
		return err
	}

	for _, rcpt := range to {
		if err := client.Rcpt(rcpt); err != nil {
			return err
		}
	}

	w, err := client.Data()
	if err != nil {
		return err
	}

	if _, err := w.Write(message); err != nil {
		return err
	}

	if err := w.Close(); err != nil {
		return err
	}

	return client.Quit()
}

// renderHTML 套用统一的 HTML 邮件外壳。
//
// 四个告警方法此前各自复制了一遍 <!DOCTYPE html> + <head> + <body> 骨架，
// 只有 <title> 与正文不同。
func renderHTML(title, content string) string {
	return fmt.Sprintf(`<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <title>%s</title>
</head>
<body>
%s</body>
</html>
`, title, content)
}

// SendLoginAlert 发送登录告警
func (en *EmailNotifier) SendLoginAlert(to, username, ipAddress, userAgent string, success bool) error {
	status, label := "登录失败", "失败"
	if success {
		status, label = "成功登录", "成功"
	}

	content := fmt.Sprintf(`    <h2>登录活动通知</h2>
    <p>用户 <strong>%s</strong> 刚刚进行了登录操作：</p>
    <ul>
        <li><strong>状态：</strong>%s</li>
        <li><strong>IP地址：</strong>%s</li>
        <li><strong>浏览器/设备：</strong>%s</li>
        <li><strong>时间：</strong>%s</li>
    </ul>
    <p>如果这不是您的操作，请立即修改密码并联系管理员。</p>
`, username, label, ipAddress, userAgent, time.Now().Format(timeLayout))

	return en.SendEmail([]string{to}, "登录告警 - "+status, renderHTML("登录告警", content), true)
}

// SendAccountAlert 发送账户变更告警
func (en *EmailNotifier) SendAccountAlert(to, username, action, details string) error {
	content := fmt.Sprintf(`    <h2>账户变更通知</h2>
    <p>用户 <strong>%s</strong> 的账户发生了变更：</p>
    <ul>
        <li><strong>操作：</strong>%s</li>
        <li><strong>详情：</strong>%s</li>
        <li><strong>时间：</strong>%s</li>
    </ul>
    <p>如果这不是您的操作，请立即联系管理员。</p>
`, username, action, details, time.Now().Format(timeLayout))

	return en.SendEmail([]string{to}, fmt.Sprintf("账户变更通知 - %s", action), renderHTML("账户变更通知", content), true)
}

// SendTrafficAlert 发送流量告警
func (en *EmailNotifier) SendTrafficAlert(to, username string, usedPercent int) error {
	content := fmt.Sprintf(`    <h2>流量使用告警</h2>
    <p>用户 <strong>%s</strong> 的流量使用已达到 <strong>%d%%</strong>：</p>
    <p>请注意控制使用量，避免流量耗尽。</p>
    <p>时间：%s</p>
`, username, usedPercent, time.Now().Format(timeLayout))

	return en.SendEmail([]string{to}, fmt.Sprintf("流量使用告警 - 已使用 %d%%", usedPercent), renderHTML("流量告警", content), true)
}

// SendSystemAlert 发送系统告警
func (en *EmailNotifier) SendSystemAlert(to []string, level, title, message string) error {
	content := fmt.Sprintf(`    <h2 style="color: %s;">系统告警</h2>
    <h3>%s</h3>
    <p>%s</p>
    <p>时间：%s</p>
`, levelColor(level), title, message, time.Now().Format(timeLayout))

	subject := fmt.Sprintf("[%s] 系统告警 - %s", strings.ToUpper(level), title)
	return en.SendEmail(to, subject, renderHTML("系统告警", content), true)
}

// levelColor 把告警级别映射为标题颜色；未知级别不设颜色。
func levelColor(level string) string {
	switch level {
	case "critical":
		return "#dc3545"
	case "warning":
		return "#ffc107"
	case "info":
		return "#17a2b8"
	default:
		return ""
	}
}

// retryDelay 邮件重试前的等待时长
const retryDelay = 5 * time.Second

// AsyncEmailNotifier 异步邮件通知器
type AsyncEmailNotifier struct {
	*EmailNotifier
	emailQueue chan *EmailTask
	quitChan   chan struct{}
	stopOnce   sync.Once
}

// EmailTask 邮件任务
type EmailTask struct {
	To      []string
	Subject string
	Body    string
	IsHTML  bool
	Retries int
}

// NewAsyncEmailNotifier 创建异步邮件通知器
func NewAsyncEmailNotifier(config EmailConfig, queueSize int) *AsyncEmailNotifier {
	aen := &AsyncEmailNotifier{
		EmailNotifier: NewEmailNotifier(config),
		emailQueue:    make(chan *EmailTask, queueSize),
		quitChan:      make(chan struct{}),
	}

	go aen.processQueue()

	return aen
}

// processQueue 处理邮件队列
func (aen *AsyncEmailNotifier) processQueue() {
	for {
		select {
		case task := <-aen.emailQueue:
			if err := aen.SendEmail(task.To, task.Subject, task.Body, task.IsHTML); err != nil {
				aen.scheduleRetry(task)
			}
		case <-aen.quitChan:
			return
		}
	}
}

// scheduleRetry 延迟后把任务重新入队；队列已满或已停止时直接丢弃。
//
// 原实现是 time.Sleep + 阻塞式入队：队列满时这个 goroutine 会永久阻塞在发送上，
// 即使通知器已经 Stop 也无法退出，造成 goroutine 泄漏。
func (aen *AsyncEmailNotifier) scheduleRetry(task *EmailTask) {
	if task.Retries <= 0 {
		return
	}
	task.Retries--

	go func(t *EmailTask) {
		timer := time.NewTimer(retryDelay)
		defer timer.Stop()

		select {
		case <-timer.C:
		case <-aen.quitChan:
			return
		}

		select {
		case aen.emailQueue <- t:
		default:
			// 队列已满，丢弃这次重试
		}
	}(task)
}

// QueueEmail 异步发送邮件
func (aen *AsyncEmailNotifier) QueueEmail(to []string, subject, body string, isHTML bool, retries int) {
	select {
	case aen.emailQueue <- &EmailTask{
		To:      to,
		Subject: subject,
		Body:    body,
		IsHTML:  isHTML,
		Retries: retries,
	}:
	default:
		// 队列已满，丢弃邮件
	}
}

// Stop 停止异步邮件通知器。可重复调用。
func (aen *AsyncEmailNotifier) Stop() {
	aen.stopOnce.Do(func() {
		close(aen.quitChan)
	})
}
