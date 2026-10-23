package session

import (
	"testing"
	"time"
)

func newTestManager(t *testing.T) *SessionManager {
	t.Helper()
	return NewSessionManager(3)
}

func TestSessionManager_AddAndRemoveSession(t *testing.T) {
	sm := newTestManager(t)

	if err := sm.AddSession("alice", "conn-1", "10.0.0.1"); err != nil {
		t.Fatalf("AddSession 返回错误: %v", err)
	}

	session, ok := sm.GetSession("conn-1")
	if !ok {
		t.Fatal("GetSession 未找到刚添加的会话")
	}
	if session.Username != "alice" || session.RemoteAddr != "10.0.0.1" || !session.IsActive {
		t.Errorf("会话字段不正确: %+v", session)
	}
	if got := sm.GetActiveCount(); got != 1 {
		t.Errorf("GetActiveCount = %d, want 1", got)
	}
	if got := len(sm.GetUserSessions("alice")); got != 1 {
		t.Errorf("GetUserSessions 长度 = %d, want 1", got)
	}

	sm.RemoveSession("conn-1")

	if _, ok := sm.GetSession("conn-1"); ok {
		t.Error("会话应已被移除")
	}
	if got := sm.GetActiveCount(); got != 0 {
		t.Errorf("GetActiveCount = %d, want 0", got)
	}
	if got := len(sm.GetUserSessions("alice")); got != 0 {
		t.Errorf("用户索引应被清理, 长度 = %d", got)
	}
	// 移除不存在的会话不应 panic
	sm.RemoveSession("conn-does-not-exist")
}

// 用户最后一条连接断开后，byUser 中的索引项必须一并清除，
// 否则历史用户会在进程生命周期内无限堆积。
func TestSessionManager_RemovingLastSessionDropsUserIndex(t *testing.T) {
	sm := newTestManager(t)

	for _, id := range []string{"a", "b"} {
		if err := sm.AddSession("bob", id, "10.0.0.2"); err != nil {
			t.Fatalf("AddSession(%s) 返回错误: %v", id, err)
		}
	}

	sm.RemoveSession("a")
	if got := len(sm.GetUserSessions("bob")); got != 1 {
		t.Fatalf("仍有 1 条连接, 长度 = %d, want 1", got)
	}

	sm.RemoveSession("b")
	if _, exists := sm.byUser["bob"]; exists {
		t.Error("最后一条连接移除后 byUser 索引项应被删除")
	}
}

func TestSessionManager_EnforcesMaxConnectionsPerUser(t *testing.T) {
	sm := newTestManager(t) // 上限 3

	for i := 0; i < 3; i++ {
		if err := sm.AddSession("carol", string(rune('a'+i)), "10.0.0.3"); err != nil {
			t.Fatalf("第 %d 条连接不应被拒绝: %v", i+1, err)
		}
	}

	if err := sm.AddSession("carol", "d", "10.0.0.3"); err == nil {
		t.Fatal("超出上限的连接应被拒绝")
	}

	// 其他用户不受影响
	if err := sm.AddSession("dave", "e", "10.0.0.4"); err != nil {
		t.Fatalf("其他用户不应被拒绝: %v", err)
	}
}

func TestSessionManager_SetMaxConnsPerUser(t *testing.T) {
	sm := newTestManager(t)
	sm.SetMaxConnsPerUser(1)

	if err := sm.AddSession("erin", "c1", "10.0.0.5"); err != nil {
		t.Fatalf("第一条连接不应被拒绝: %v", err)
	}
	if err := sm.AddSession("erin", "c2", "10.0.0.5"); err == nil {
		t.Fatal("新上限下第二条连接应被拒绝")
	}
}

func TestSessionManager_UpdateTraffic(t *testing.T) {
	sm := newTestManager(t)

	if err := sm.AddSession("frank", "conn-1", "10.0.0.6"); err != nil {
		t.Fatalf("AddSession 返回错误: %v", err)
	}

	session, _ := sm.GetSession("conn-1")
	before := session.LastActive

	time.Sleep(2 * time.Millisecond)
	sm.UpdateTraffic("conn-1", 100, 200)
	sm.UpdateTraffic("conn-1", 50, 25)

	session, _ = sm.GetSession("conn-1")
	if session.BytesUpload != 150 {
		t.Errorf("BytesUpload = %d, want 150", session.BytesUpload)
	}
	if session.BytesDownload != 225 {
		t.Errorf("BytesDownload = %d, want 225", session.BytesDownload)
	}
	if !session.LastActive.After(before) {
		t.Error("UpdateTraffic 应刷新 LastActive")
	}

	upload, download := sm.GetTotalTraffic()
	if upload != 150 || download != 225 {
		t.Errorf("GetTotalTraffic = (%d, %d), want (150, 225)", upload, download)
	}

	// 未知连接不应 panic
	sm.UpdateTraffic("conn-unknown", 1, 1)
}

func TestSessionManager_KickUser(t *testing.T) {
	sm := newTestManager(t)

	for _, id := range []string{"c1", "c2"} {
		if err := sm.AddSession("grace", id, "10.0.0.7"); err != nil {
			t.Fatalf("AddSession(%s) 返回错误: %v", id, err)
		}
	}
	if err := sm.AddSession("henry", "c3", "10.0.0.8"); err != nil {
		t.Fatalf("AddSession(henry) 返回错误: %v", err)
	}

	kicked := sm.KickUser("grace")
	if len(kicked) != 2 {
		t.Fatalf("KickUser 返回 %d 个连接, want 2", len(kicked))
	}

	if _, ok := sm.GetSession("c1"); ok {
		t.Error("c1 应已被踢出")
	}
	if _, ok := sm.GetSession("c2"); ok {
		t.Error("c2 应已被踢出")
	}
	if _, exists := sm.byUser["grace"]; exists {
		t.Error("被踢用户的索引项应被删除")
	}
	if got := sm.GetActiveCount(); got != 1 {
		t.Errorf("其他用户应保留, GetActiveCount = %d, want 1", got)
	}

	if kicked := sm.KickUser("nobody"); len(kicked) != 0 {
		t.Errorf("踢出不存在的用户应返回空列表, got %v", kicked)
	}
}

func TestSessionManager_CleanupInactiveSessions(t *testing.T) {
	sm := newTestManager(t)

	for _, id := range []string{"stale-1", "stale-2", "fresh"} {
		if err := sm.AddSession("ivan", id, "10.0.0.9"); err != nil {
			t.Fatalf("AddSession(%s) 返回错误: %v", id, err)
		}
	}

	// GetSession 返回的是内部指针，直接改 LastActive 即可模拟长时间无活动
	for _, id := range []string{"stale-1", "stale-2"} {
		session, ok := sm.GetSession(id)
		if !ok {
			t.Fatalf("未找到会话 %s", id)
		}
		session.LastActive = time.Now().Add(-time.Hour)
	}

	if cleaned := sm.CleanupInactiveSessions(30 * time.Minute); cleaned != 2 {
		t.Errorf("清理数量 = %d, want 2", cleaned)
	}

	if _, ok := sm.GetSession("stale-1"); ok {
		t.Error("stale-1 应已被清理")
	}
	if _, ok := sm.GetSession("fresh"); !ok {
		t.Error("fresh 不应被清理")
	}
	if got := len(sm.GetUserSessions("ivan")); got != 1 {
		t.Errorf("清理后应剩 1 条连接, got %d", got)
	}
}

// GetAllSessions / GetUserSessions 返回副本，调用方改动不应影响内部状态。
func TestSessionManager_GetAllSessionsReturnsCopy(t *testing.T) {
	sm := newTestManager(t)

	if err := sm.AddSession("jane", "conn-1", "10.0.0.10"); err != nil {
		t.Fatalf("AddSession 返回错误: %v", err)
	}

	all := sm.GetAllSessions()
	if len(all) != 1 {
		t.Fatalf("GetAllSessions 长度 = %d, want 1", len(all))
	}
	all[0] = nil

	if got := sm.GetAllSessions(); len(got) != 1 || got[0] == nil {
		t.Error("GetAllSessions 应返回独立副本")
	}

	userSessions := sm.GetUserSessions("jane")
	userSessions[0] = nil

	if got := sm.GetUserSessions("jane"); len(got) != 1 || got[0] == nil {
		t.Error("GetUserSessions 应返回独立副本")
	}
}

func TestSessionManager_ResetAllTraffic(t *testing.T) {
	sm := newTestManager(t)

	if err := sm.AddSession("frank", "conn-1", "10.0.0.6"); err != nil {
		t.Fatalf("AddSession 返回错误: %v", err)
	}

	sm.UpdateTraffic("conn-1", 100, 200)

	session, _ := sm.GetSession("conn-1")
	if session.BytesUpload != 100 || session.BytesDownload != 200 {
		t.Fatalf("上报前流量应为 100/200, got %d/%d", session.BytesUpload, session.BytesDownload)
	}

	sm.ResetAllTraffic()

	session, _ = sm.GetSession("conn-1")
	if session.BytesUpload != 0 || session.BytesDownload != 0 {
		t.Errorf("ResetAllTraffic 后应为 0/0, got %d/%d", session.BytesUpload, session.BytesDownload)
	}
}
