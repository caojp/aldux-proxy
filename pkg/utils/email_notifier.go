package utils

import (
	"crypto/tls"
	"fmt"
	"net/smtp"
	"strings"
	"time"
)

// EmailConfig 邮件配置
type EmailConfig struct {
	SMTPHost     string
	SMTPPort     int
	Username     string
	Password     string
	FromEmail    string
	FromName     string
	UseTLS       bool
	SkipVerify   bool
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

	// 构建邮件头
	headers := make(map[string]string)
	headers["From"] = fmt.Sprintf("%s <%s>", en.config.FromName, en.config.FromEmail)
	headers["To"] = strings.Join(to, ", ")
	headers["Subject"] = subject
	headers["Date"] = time.Now().Format(time.RFC1123Z)
	headers["MIME-Version"] = "1.0"

	if isHTML {
		headers["Content-Type"] = "text/html; charset=UTF-8"
	} else {
		headers["Content-Type"] = "text/plain; charset=UTF-8"
	}

	// 构建邮件内容
	message := ""
	for k, v := range headers {
		message += fmt.Sprintf("%s: %s\r\n", k, v)
	}
	message += "\r\n" + body

	// 发送邮件
	addr := fmt.Sprintf("%s:%d", en.config.SMTPHost, en.config.SMTPPort)

	var auth smtp.Auth
	if en.config.Username != "" && en.config.Password != "" {
		auth = smtp.PlainAuth("", en.config.Username, en.config.Password, en.config.SMTPHost)
	}

	if en.config.UseTLS {
		return en.sendWithTLS(addr, auth, to, []byte(message))
	}

	return smtp.SendMail(addr, auth, en.config.FromEmail, to, []byte(message))
}

// sendWithTLS 使用TLS发送邮件
func (en *EmailNotifier) sendWithTLS(addr string, auth smtp.Auth, to []string, message []byte) error {
	host := strings.Split(addr, ":")[0]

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

// SendLoginAlert 发送登录告警
func (en *EmailNotifier) SendLoginAlert(to, username, ipAddress, userAgent string, success bool) error {
	subject := "登录告警 - "
	if success {
		subject += "成功登录"
	} else {
		subject += "登录失败"
	}

	body := fmt.Sprintf(`
<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <title>登录告警</title>
</head>
<body>
    <h2>登录活动通知</h2>
    <p>用户 <strong>%s</strong> 刚刚进行了登录操作：</p>
    <ul>
        <li><strong>状态：</strong>%s</li>
        <li><strong>IP地址：</strong>%s</li>
        <li><strong>浏览器/设备：</strong>%s</li>
        <li><strong>时间：</strong>%s</li>
    </ul>
    <p>如果这不是您的操作，请立即修改密码并联系管理员。</p>
</body>
</html>
`, username, map[bool]string{true: "成功", false: "失败"}[success], ipAddress, userAgent, time.Now().Format("2006-01-02 15:04:05"))

	return en.SendEmail([]string{to}, subject, body, true)
}

// SendAccountAlert 发送账户变更告警
func (en *EmailNotifier) SendAccountAlert(to, username, action, details string) error {
	subject := fmt.Sprintf("账户变更通知 - %s", action)

	body := fmt.Sprintf(`
<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <title>账户变更通知</title>
</head>
<body>
    <h2>账户变更通知</h2>
    <p>用户 <strong>%s</strong> 的账户发生了变更：</p>
    <ul>
        <li><strong>操作：</strong>%s</li>
        <li><strong>详情：</strong>%s</li>
        <li><strong>时间：</strong>%s</li>
    </ul>
    <p>如果这不是您的操作，请立即联系管理员。</p>
</body>
</html>
`, username, action, details, time.Now().Format("2006-01-02 15:04:05"))

	return en.SendEmail([]string{to}, subject, body, true)
}

// SendTrafficAlert 发送流量告警
func (en *EmailNotifier) SendTrafficAlert(to, username string, usedPercent int) error {
	subject := fmt.Sprintf("流量使用告警 - 已使用 %d%%", usedPercent)

	body := fmt.Sprintf(`
<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <title>流量告警</title>
</head>
<body>
    <h2>流量使用告警</h2>
    <p>用户 <strong>%s</strong> 的流量使用已达到 <strong>%d%%</strong>：</p>
    <p>请注意控制使用量，避免流量耗尽。</p>
    <p>时间：%s</p>
</body>
</html>
`, username, usedPercent, time.Now().Format("2006-01-02 15:04:05"))

	return en.SendEmail([]string{to}, subject, body, true)
}

// SendSystemAlert 发送系统告警
func (en *EmailNotifier) SendSystemAlert(to []string, level, title, message string) error {
	subject := fmt.Sprintf("[%s] 系统告警 - %s", strings.ToUpper(level), title)

	body := fmt.Sprintf(`
<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <title>系统告警</title>
</head>
<body>
    <h2 style="color: %s;">系统告警</h2>
    <h3>%s</h3>
    <p>%s</p>
    <p>时间：%s</p>
</body>
</html>
`, map[string]string{"critical": "#dc3545", "warning": "#ffc107", "info": "#17a2b8"}[level], title, message, time.Now().Format("2006-01-02 15:04:05"))

	return en.SendEmail(to, subject, body, true)
}

// AsyncEmailNotifier 异步邮件通知器
type AsyncEmailNotifier struct {
	*EmailNotifier
	emailQueue chan *EmailTask
	quitChan   chan struct{}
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
				if task.Retries > 0 {
					task.Retries--
					// 延迟重试
					go func(t *EmailTask) {
						time.Sleep(5 * time.Second)
						aen.emailQueue <- t
					}(task)
				}
			}
		case <-aen.quitChan:
			return
		}
	}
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

// Stop 停止异步邮件通知器
func (aen *AsyncEmailNotifier) Stop() {
	close(aen.quitChan)
}
