package utils

import (
	"testing"
	"time"
)

func TestConnectionLimiter_UnlimitedWhenMaxNotPositive(t *testing.T) {
	for _, max := range []int{0, -1} {
		cl := NewConnectionLimiter(max)

		for i := 0; i < 50; i++ {
			if !cl.TryAccept("alice") {
				t.Fatalf("maxConnections=%d 时应不限流", max)
			}
		}
	}
}

func TestConnectionLimiter_EnforcesMax(t *testing.T) {
	cl := NewConnectionLimiter(2)

	if !cl.TryAccept("alice") || !cl.TryAccept("alice") {
		t.Fatal("前两条连接应被接受")
	}
	if cl.TryAccept("alice") {
		t.Error("超出上限的连接应被拒绝")
	}

	// 其他用户独立计数
	if !cl.TryAccept("bob") {
		t.Error("其他用户应独立计数")
	}

	if got := cl.GetConnectionCount("alice"); got != 2 {
		t.Errorf("alice 连接数 = %d, want 2", got)
	}
}

func TestConnectionLimiter_Release(t *testing.T) {
	cl := NewConnectionLimiter(1)

	if !cl.TryAccept("alice") {
		t.Fatal("第一条连接应被接受")
	}
	if cl.TryAccept("alice") {
		t.Fatal("第二条应被拒绝")
	}

	cl.Release("alice")
	if got := cl.GetConnectionCount("alice"); got != 0 {
		t.Errorf("释放后连接数 = %d, want 0", got)
	}
	if !cl.TryAccept("alice") {
		t.Error("释放后应能再次接受连接")
	}

	// 重复释放不应把计数压成负数
	cl.Release("alice")
	cl.Release("alice")
	if got := cl.GetConnectionCount("alice"); got < 0 {
		t.Errorf("重复释放后计数为负: %d", got)
	}

	// 释放未知用户不应 panic
	cl.Release("nobody")
}

func TestBandwidthLimiter_ZeroLimitMeansUnlimited(t *testing.T) {
	bl := NewBandwidthLimiter(0, 0)

	if bl.uploadLimiter != nil || bl.downloadLimiter != nil {
		t.Fatal("速率为 0 时不应创建限流桶")
	}
	if !bl.WaitUpload(1<<20) || !bl.WaitDownload(1<<20) {
		t.Error("未配置限速时应直接放行")
	}
}

func TestBandwidthLimiter_SetLimits(t *testing.T) {
	bl := NewBandwidthLimiter(0, 0)

	bl.SetLimits(1024, 2048)
	if bl.uploadLimiter == nil || bl.downloadLimiter == nil {
		t.Fatal("设置速率后应创建限流桶")
	}
	if bl.uploadLimit != 1024 || bl.downloadLimit != 2048 {
		t.Errorf("limits = (%d, %d), want (1024, 2048)", bl.uploadLimit, bl.downloadLimit)
	}

	// 速率未变化时不重建限流桶
	before := bl.uploadLimiter
	bl.SetLimits(1024, 2048)
	if bl.uploadLimiter != before {
		t.Error("速率未变化时不应重建限流桶")
	}

	// 归零后应移除限流桶
	bl.SetLimits(0, 0)
	if bl.uploadLimiter != nil || bl.downloadLimiter != nil {
		t.Error("速率归零后应移除限流桶")
	}
}

func TestBandwidthLimiter_TouchUpdatesIdle(t *testing.T) {
	bl := NewBandwidthLimiter(1024, 1024)

	bl.mu.Lock()
	bl.lastUsed = time.Now().Add(-time.Hour)
	bl.mu.Unlock()

	if idle := bl.idleFor(); idle < time.Minute {
		t.Fatalf("idleFor = %v, 期望超过 1 分钟", idle)
	}

	bl.touch()

	if idle := bl.idleFor(); idle > time.Second {
		t.Errorf("touch 后 idleFor = %v, 期望接近 0", idle)
	}
}

func TestUserLimiter_GetBandwidthLimiterIsShared(t *testing.T) {
	ul := NewUserLimiter(10, 1024, 2048)

	first := ul.GetBandwidthLimiter("alice")
	second := ul.GetBandwidthLimiter("alice")

	if first != second {
		t.Error("同一用户应复用同一个带宽限制器")
	}

	other := ul.GetBandwidthLimiter("bob")
	if other == first {
		t.Error("不同用户应有各自的带宽限制器")
	}
	if other.uploadLimit != 1024 || other.downloadLimit != 2048 {
		t.Errorf("默认带宽 = (%d, %d), want (1024, 2048)", other.uploadLimit, other.downloadLimit)
	}
}

func TestUserLimiter_SetUserBandwidth(t *testing.T) {
	ul := NewUserLimiter(10, 1024, 2048)

	// 已存在则就地更新
	existing := ul.GetBandwidthLimiter("alice")
	ul.SetUserBandwidth("alice", 4096, 8192)
	if existing.uploadLimit != 4096 || existing.downloadLimit != 8192 {
		t.Errorf("就地更新失败: (%d, %d)", existing.uploadLimit, existing.downloadLimit)
	}
	if ul.GetBandwidthLimiter("alice") != existing {
		t.Error("更新后仍应返回同一个实例")
	}

	// 不存在则新建
	ul.SetUserBandwidth("bob", 512, 512)
	if got := ul.GetBandwidthLimiter("bob"); got.uploadLimit != 512 {
		t.Errorf("新建带宽 = %d, want 512", got.uploadLimit)
	}
}

func TestUserLimiter_ConnectionCounting(t *testing.T) {
	ul := NewUserLimiter(1, 0, 0)

	if !ul.TryAcceptConnection("alice") {
		t.Fatal("第一条连接应被接受")
	}
	if ul.TryAcceptConnection("alice") {
		t.Error("第二条连接应被拒绝")
	}
	if got := ul.GetUserConnections("alice"); got != 1 {
		t.Errorf("连接数 = %d, want 1", got)
	}

	ul.ReleaseConnection("alice")
	if got := ul.GetUserConnections("alice"); got != 0 {
		t.Errorf("释放后连接数 = %d, want 0", got)
	}
}

// 空闲且无活跃连接的用户限速器应被清理；有活跃连接的不清理。
func TestUserLimiter_CleanupIdle(t *testing.T) {
	ul := NewUserLimiter(10, 1024, 1024)

	idle := ul.GetBandwidthLimiter("idle-user")
	busy := ul.GetBandwidthLimiter("busy-user")
	ul.TryAcceptConnection("busy-user")

	// 把两个限速器的最后使用时间都拨回一小时前
	past := time.Now().Add(-time.Hour)
	for _, bl := range []*BandwidthLimiter{idle, busy} {
		bl.mu.Lock()
		bl.lastUsed = past
		bl.mu.Unlock()
	}

	if removed := ul.CleanupIdle(30 * time.Minute); removed != 1 {
		t.Errorf("清理数量 = %d, want 1（只清理无活跃连接的用户）", removed)
	}

	if _, exists := ul.bandwidthLimiters["idle-user"]; exists {
		t.Error("空闲用户的限速器应被清理")
	}
	if _, exists := ul.bandwidthLimiters["busy-user"]; !exists {
		t.Error("有活跃连接的用户不应被清理")
	}
}

// 未达到空闲阈值时不应清理。
func TestUserLimiter_CleanupIdleKeepsRecent(t *testing.T) {
	ul := NewUserLimiter(10, 1024, 1024)
	ul.GetBandwidthLimiter("alice")

	if removed := ul.CleanupIdle(time.Hour); removed != 0 {
		t.Errorf("刚使用的用户不应被清理, removed = %d", removed)
	}
}
