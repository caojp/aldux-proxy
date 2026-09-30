package utils

import (
	"strings"
	"testing"
	"time"
)

func TestRenderHTML(t *testing.T) {
	html := renderHTML("我的标题", "    <p>正文</p>\n")

	for _, want := range []string{"<!DOCTYPE html>", "<title>我的标题</title>", "<p>正文</p>", "</html>"} {
		if !strings.Contains(html, want) {
			t.Errorf("HTML 缺少 %q\n%s", want, html)
		}
	}
}

func TestLevelColor(t *testing.T) {
	cases := map[string]string{
		"critical": "#dc3545",
		"warning":  "#ffc107",
		"info":     "#17a2b8",
		"bogus":    "",
	}
	for level, want := range cases {
		if got := levelColor(level); got != want {
			t.Errorf("levelColor(%q) = %q, want %q", level, got, want)
		}
	}
}

func TestBuildMessage(t *testing.T) {
	en := NewEmailNotifier(EmailConfig{
		FromEmail: "noreply@example.com",
		FromName:  "Aldux",
	})

	msg := string(en.buildMessage([]string{"a@x.com", "b@x.com"}, "主题", "正文内容", true))

	// 头部与正文之间必须有一个空行
	head, body, found := strings.Cut(msg, "\r\n\r\n")
	if !found {
		t.Fatalf("邮件缺少头部与正文的分隔空行:\n%q", msg)
	}
	if body != "正文内容" {
		t.Errorf("正文 = %q, want 正文内容", body)
	}

	// 头部顺序固定，便于排查（原来用 map 遍历，顺序随机）
	wantOrder := []string{"From:", "To:", "Subject:", "Date:", "MIME-Version:", "Content-Type:"}
	lastIndex := -1
	for _, header := range wantOrder {
		idx := strings.Index(head, header)
		if idx < 0 {
			t.Fatalf("缺少头部 %s\n%s", header, head)
		}
		if idx < lastIndex {
			t.Errorf("头部顺序不正确: %s 出现在 %d，上一个在 %d", header, idx, lastIndex)
		}
		lastIndex = idx
	}

	if !strings.Contains(head, "From: Aldux <noreply@example.com>") {
		t.Errorf("From 头不正确:\n%s", head)
	}
	if !strings.Contains(head, "To: a@x.com, b@x.com") {
		t.Errorf("To 头不正确:\n%s", head)
	}
	if !strings.Contains(head, "Content-Type: text/html; charset=UTF-8") {
		t.Errorf("HTML 邮件应使用 text/html:\n%s", head)
	}
}

func TestBuildMessage_PlainText(t *testing.T) {
	en := NewEmailNotifier(EmailConfig{FromEmail: "noreply@example.com"})

	msg := string(en.buildMessage([]string{"a@x.com"}, "主题", "正文", false))

	if !strings.Contains(msg, "Content-Type: text/plain; charset=UTF-8") {
		t.Errorf("纯文本邮件应使用 text/plain:\n%s", msg)
	}
}

func TestSendEmail_RequiresRecipient(t *testing.T) {
	en := NewEmailNotifier(EmailConfig{FromEmail: "noreply@example.com"})

	if err := en.SendEmail(nil, "主题", "正文", false); err == nil {
		t.Error("无收件人时应返回错误")
	}
	if err := en.SendEmail([]string{}, "主题", "正文", false); err == nil {
		t.Error("空收件人列表应返回错误")
	}
}

// 四个告警模板都应带上标题与正文。
func TestAlertTemplatesEmbedContent(t *testing.T) {
	login := renderHTML("登录告警", "    <h2>登录活动通知</h2>\n")
	if !strings.Contains(login, "登录告警") || !strings.Contains(login, "登录活动通知") {
		t.Error("登录告警模板渲染失败")
	}

	system := renderHTML("系统告警", "    <h2 style=\"color: "+levelColor("critical")+";\">系统告警</h2>\n")
	if !strings.Contains(system, "#dc3545") {
		t.Error("critical 级别应渲染出红色标题")
	}
}

func TestAsyncEmailNotifier_StopIsIdempotent(t *testing.T) {
	aen := NewAsyncEmailNotifier(EmailConfig{}, 4)

	aen.Stop()
	aen.Stop()
	aen.Stop()
}

// 队列满时必须立即返回，不能阻塞调用方。
func TestAsyncEmailNotifier_QueueEmailDoesNotBlockWhenFull(t *testing.T) {
	aen := NewAsyncEmailNotifier(EmailConfig{SMTPHost: "127.0.0.1", SMTPPort: 1}, 1)
	defer aen.Stop()

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 20; i++ {
			aen.QueueEmail([]string{"a@x.com"}, "主题", "正文", false, 0)
		}
	}()

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("队列满时 QueueEmail 阻塞了")
	}
}

// 重试次数耗尽后不应再排队。
func TestAsyncEmailNotifier_ScheduleRetrySkipsWhenExhausted(t *testing.T) {
	aen := NewAsyncEmailNotifier(EmailConfig{}, 1)
	defer aen.Stop()

	task := &EmailTask{To: []string{"a@x.com"}, Retries: 0}
	aen.scheduleRetry(task)

	if task.Retries != 0 {
		t.Errorf("Retries 不应变成负数: %d", task.Retries)
	}
	if len(aen.emailQueue) != 0 {
		t.Error("重试次数耗尽时不应入队")
	}
}

func TestAsyncEmailNotifier_ScheduleRetryDecrements(t *testing.T) {
	aen := NewAsyncEmailNotifier(EmailConfig{}, 1)
	defer aen.Stop()

	task := &EmailTask{To: []string{"a@x.com"}, Retries: 2}
	aen.scheduleRetry(task)

	if task.Retries != 1 {
		t.Errorf("Retries = %d, want 1", task.Retries)
	}
}
