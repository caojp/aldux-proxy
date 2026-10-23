package service

import (
	"errors"
	"strings"
	"testing"
	"time"

	"aldux-proxy/manager/internal/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// mockMailSender 记录发送调用，便于断言提醒邮件内容。
type mockMailSender struct {
	mock.Mock
}

func (m *mockMailSender) SendEmail(to []string, subject, body string, isHTML bool) error {
	args := m.Called(to, subject, body, isHTML)
	return args.Error(0)
}

func TestExpiryNotifier_CheckAndNotify(t *testing.T) {
	repo := &MockUserRepository{}
	sender := &mockMailSender{}

	now := time.Now()
	user1 := &model.User{Username: "alice", Email: "alice@example.com", Enabled: true, ExpiresAt: now.Add(3 * 24 * time.Hour)}
	user2 := &model.User{Username: "bob", Email: "bob@example.com", Enabled: true, ExpiresAt: now.Add(9 * 24 * time.Hour)} // 超出 7 天窗口，repo 不会返回
	user3 := &model.User{Username: "carol", Email: "", Enabled: true, ExpiresAt: now.Add(2 * 24 * time.Hour)}          // 无邮箱应跳过

	// repo 只返回窗口内的用户（窗口过滤在 SQL 层）；无邮箱的用户应被通知器跳过
	_ = user2
	repo.On("ListExpiringSoon", mock.Anything).Return([]*model.User{user1, user3}, nil).Once()
	sender.On("SendEmail", []string{"alice@example.com"}, mock.Anything, mock.Anything, false).
		Return(nil).Once()

	notifier := NewExpiryNotifier(sender, repo, 7)
	err := notifier.CheckAndNotify()

	assert.NoError(t, err)
	// 只给有邮箱且在窗口内的用户发送
	sender.AssertNumberOfCalls(t, "SendEmail", 1)
	// 主题包含剩余天数
	var subject string
	for _, call := range sender.Calls {
		if call.Method == "SendEmail" {
			subject, _ = call.Arguments[1].(string)
		}
	}
	assert.True(t, strings.Contains(subject, "剩余 3 天"), "subject should contain remaining days, got: %s", subject)
}

func TestExpiryNotifier_CheckAndNotify_RepoError(t *testing.T) {
	repo := &MockUserRepository{}
	sender := &mockMailSender{}

	repo.On("ListExpiringSoon", mock.Anything).Return(nil, errors.New("record not found")).Once()

	notifier := NewExpiryNotifier(sender, repo, 7)
	err := notifier.CheckAndNotify()

	assert.Error(t, err)
	sender.AssertNotCalled(t, "SendEmail")
}
