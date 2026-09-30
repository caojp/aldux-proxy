package tunnel

import (
	"sync"
	"testing"
	"time"
)

func TestClampRotationInterval(t *testing.T) {
	tests := []struct {
		name string
		in   time.Duration
		want time.Duration
	}{
		{"零值收敛到下限", 0, MinKeyRotationInterval},
		{"负值收敛到下限", -time.Hour, MinKeyRotationInterval},
		{"低于下限", time.Minute, MinKeyRotationInterval},
		{"恰好等于下限", MinKeyRotationInterval, MinKeyRotationInterval},
		{"区间内保持不变", 15 * time.Minute, 15 * time.Minute},
		{"恰好等于上限", MaxKeyRotationInterval, MaxKeyRotationInterval},
		{"高于上限", 5 * time.Hour, MaxKeyRotationInterval},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := clampRotationInterval(tc.in); got != tc.want {
				t.Errorf("clampRotationInterval(%v) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

func TestNewKeyRotationManagerClampsInterval(t *testing.T) {
	tests := []struct {
		in   time.Duration
		want time.Duration
	}{
		{time.Minute, MinKeyRotationInterval},
		{30 * time.Minute, 30 * time.Minute},
		{5 * time.Hour, MaxKeyRotationInterval},
	}

	for _, tc := range tests {
		m := NewKeyRotationManager(nil, tc.in)
		if m.interval != tc.want {
			t.Errorf("NewKeyRotationManager(_, %v).interval = %v, want %v", tc.in, m.interval, tc.want)
		}
	}
}

// 回归用例：旧实现复用同一个 stopChan，Stop → Start 会对已关闭的 channel
// 再次 close 而 panic；同时 running 字段无锁读写会构成数据竞争。
func TestKeyRotationManagerLifecycleIsIdempotent(t *testing.T) {
	m := NewKeyRotationManager(nil, time.Hour)

	if m.IsRunning() {
		t.Fatal("新建的管理器不应处于运行状态")
	}

	// 未运行时 Stop / Wait 都应为空操作。
	m.Stop()
	m.Wait()

	m.Start()
	if !m.IsRunning() {
		t.Fatal("Start 之后应处于运行状态")
	}

	// 重复 Start 不应启动第二个循环。
	m.Start()

	m.Stop()
	if m.IsRunning() {
		t.Fatal("Stop 之后不应处于运行状态")
	}
	m.Stop() // 重复 Stop 不应 panic
	m.Wait()

	// 旧实现在这里会 panic：对已关闭的 stopChan 再次 close。
	m.Start()
	if !m.IsRunning() {
		t.Fatal("Stop 之后重新 Start 应能正常运行")
	}
	m.Stop()
	m.Wait()
}

func TestKeyRotationManagerSetInterval(t *testing.T) {
	m := NewKeyRotationManager(nil, 10*time.Minute)

	m.SetInterval(time.Minute) // 低于下限
	if m.interval != MinKeyRotationInterval {
		t.Errorf("SetInterval 未按下限收敛: %v", m.interval)
	}

	m.SetInterval(3 * time.Hour) // 高于上限
	if m.interval != MaxKeyRotationInterval {
		t.Errorf("SetInterval 未按上限收敛: %v", m.interval)
	}

	// 运行中修改间隔应重启轮换周期，并保持运行状态。
	m.Start()
	m.SetInterval(10 * time.Minute)
	if !m.IsRunning() {
		t.Error("SetInterval 之后应保持运行状态")
	}
	if m.interval != 10*time.Minute {
		t.Errorf("interval = %v, want 10m", m.interval)
	}

	m.Stop()
	m.Wait()
}

func TestKeyRotationManagerConcurrentLifecycle(t *testing.T) {
	m := NewKeyRotationManager(nil, time.Hour)

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 40; j++ {
				m.Start()
				_ = m.IsRunning()
				m.Stop()
			}
		}()
	}
	wg.Wait()

	m.Stop()
	m.Wait()
}
