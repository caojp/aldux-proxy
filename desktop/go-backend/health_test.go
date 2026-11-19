package main

import (
	"os/exec"
	"strings"
	"testing"
	"time"
)

func isConnectedNow() bool {
	clientMutex.Lock()
	defer clientMutex.Unlock()
	return isConnected
}

func TestIsSOCKS5(t *testing.T) {
	cases := []struct {
		proxyType string
		want      bool
	}{
		{"socks5", true},
		{"SOCKS5", true},
		{"Socks5", true},
		{"http", false},
		{"", false},
	}

	for _, tc := range cases {
		if got := isSOCKS5(tc.proxyType); got != tc.want {
			t.Errorf("isSOCKS5(%q) = %v, want %v", tc.proxyType, got, tc.want)
		}
	}
}

func TestHealthProbeTarget(t *testing.T) {
	cases := []struct {
		managerURL string
		want       string
	}{
		{"", ""},
		{"https://node.example.com:8443", "https://node.example.com:8443/api/health"},
		{"https://node.example.com:8443/", "https://node.example.com:8443/api/health"},
		{"https://node.example.com:8443///", "https://node.example.com:8443/api/health"},
	}

	for _, tc := range cases {
		if got := healthProbeTarget(tc.managerURL); got != tc.want {
			t.Errorf("healthProbeTarget(%q) = %q, want %q", tc.managerURL, got, tc.want)
		}
	}
}

// ============================================================================
// processOrPortFailure —— 纯判定逻辑，不发任何网络请求（端口探测除外）
// ============================================================================

func TestProcessOrPortFailureDetectsMissingProcess(t *testing.T) {
	if got := processOrPortFailure(connSnapshot{proxyType: "http"}); got != "本地代理进程已退出" {
		t.Fatalf("got %q, want the process-exited reason", got)
	}
}

func TestProcessOrPortFailureDetectsExitedProcess(t *testing.T) {
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Fatalf("failed to run `true`: %v", err)
	}
	// Run() 之后 ProcessState 已就绪，Exited() 为 true。

	got := processOrPortFailure(connSnapshot{cmd: cmd, proxyType: "http", httpPort: 0})
	if got != "本地代理进程已退出" {
		t.Fatalf("got %q, want the process-exited reason", got)
	}
}

func TestProcessOrPortFailureDetectsStoppedListener(t *testing.T) {
	cmd := startIdleProcess(t)
	port := freePort(t) // 刚释放 → 没有监听者

	t.Run("http proxy checks the HTTP port", func(t *testing.T) {
		got := processOrPortFailure(connSnapshot{cmd: cmd, proxyType: "http", httpPort: port})
		if !strings.Contains(got, "HTTP 端口") {
			t.Fatalf("got %q, want it to mention the HTTP port", got)
		}
	})

	t.Run("socks5 proxy checks the SOCKS port", func(t *testing.T) {
		got := processOrPortFailure(connSnapshot{cmd: cmd, proxyType: "socks5", socksPort: port})
		if !strings.Contains(got, "SOCKS5 端口") {
			t.Fatalf("got %q, want it to mention the SOCKS5 port", got)
		}
	})
}

func TestProcessOrPortFailurePassesWhenListenerIsUp(t *testing.T) {
	cmd := startIdleProcess(t)
	port, l := busyPort(t)
	defer l.Close()

	if got := processOrPortFailure(connSnapshot{cmd: cmd, proxyType: "http", httpPort: port}); got != "" {
		t.Fatalf("got %q, want no failure", got)
	}
	if got := processOrPortFailure(connSnapshot{cmd: cmd, proxyType: "socks5", socksPort: port}); got != "" {
		t.Fatalf("got %q, want no failure", got)
	}
}

// ============================================================================
// healthState 状态机
// ============================================================================

func TestHealthStateResetsCountersWhenDisconnected(t *testing.T) {
	globals := saveConnGlobals()
	defer globals.restore()

	setConnected(false, "")

	state := &healthState{portFailures: 5, probeFailures: 5}
	state.tick()

	if state.ticks != 1 {
		t.Errorf("ticks = %d, want 1", state.ticks)
	}
	if state.portFailures != 0 || state.probeFailures != 0 {
		t.Errorf("counters = (%d, %d), want (0, 0)", state.portFailures, state.probeFailures)
	}
}

// 回归：进程已退出但 isConnected 仍为 true 时（休眠/被 kill 后 UI 仍显示已连接），
// 必须连续 2 次巡检后才判定断开——避免单次抖动误报。
func TestHealthStateMarksDisconnectedAfterTwoConsecutiveFailures(t *testing.T) {
	globals := saveConnGlobals()
	defer globals.restore()

	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Fatalf("failed to run `true`: %v", err)
	}

	clientMutex.Lock()
	isConnected = true
	currentServer = "us-east-1"
	clientCmd = cmd
	currentSocksPort = 0
	currentHttpPort = 0
	currentProxyType = "http"
	currentManagerURL = "" // 关掉穿透探测，只考察进程/端口判定
	lastDisconnectReason = ""
	clientMutex.Unlock()

	state := &healthState{}

	state.tick()
	if !isConnectedNow() {
		t.Fatal("a single failed tick must not flip the connection to disconnected")
	}
	if state.portFailures != 1 {
		t.Errorf("portFailures = %d after one tick, want 1", state.portFailures)
	}

	state.tick()
	if isConnectedNow() {
		t.Fatal("two consecutive failed ticks must mark the connection as disconnected")
	}

	clientMutex.Lock()
	reason := lastDisconnectReason
	clientMutex.Unlock()
	if reason == "" {
		t.Error("lastDisconnectReason is empty, want an explanation for the UI")
	}
}

func TestMarkDisconnectedStopsStaleClientProcess(t *testing.T) {
	globals := saveConnGlobals()
	defer globals.restore()

	cmd := startIdleProcess(t)
	clientMutex.Lock()
	clientCmd = cmd
	isConnected = true
	currentServer = "us-east-1"
	lastDisconnectReason = ""
	clientMutex.Unlock()

	snapshot := readConnSnapshot()
	state := &healthState{}
	state.markDisconnected(snapshot, "test disconnect")

	if isConnectedNow() {
		t.Fatal("connection remains marked connected after health failure")
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("stale client process was not terminated")
	}

	clientMutex.Lock()
	reason := lastDisconnectReason
	clientMutex.Unlock()
	if reason != "test disconnect" {
		t.Errorf("lastDisconnectReason = %q, want the health failure reason", reason)
	}
}

// startIdleProcess 启动一个存活若干秒的空转进程，供"进程活着"的用例使用。
func startIdleProcess(t *testing.T) *exec.Cmd {
	t.Helper()

	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Skipf("cannot start an idle process on this platform: %v", err)
	}
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		}
	})
	return cmd
}

// ============================================================================
// 服务器通信探测：按 healthProbeEveryNTicks 间隔执行，
// 连续 healthProbeFailureThreshold 次失败才判定断开
// ============================================================================

// 回归：探测目标不可达（直连 127.0.0.1:1 被拒）时，
// 必须在连续 healthProbeFailureThreshold 次探测失败后才断开；
// 且直连服务器失败 → 归类为网络问题，进入等待网络恢复而不是立即重连。
func TestTickProbesServerAndMarksNetworkDisconnect(t *testing.T) {
	globals := saveConnGlobals()
	defer globals.restore()

	cmd := startIdleProcess(t)
	socksPort, l := busyPort(t) // SOCKS5 本地端口在监听 → 走"与服务器通信"探测分支
	defer l.Close()
	clientMutex.Lock()
	isConnected = true
	currentServer = "us-east-1"
	clientCmd = cmd
	currentSocksPort = socksPort
	currentHttpPort = 0
	currentProxyType = "socks5"
	currentManagerURL = "http://127.0.0.1:1" // 探测目标不可达（立即被拒，测试快且稳定）
	lastDisconnectReason = ""
	lastDisconnectKind = ""
	reconnecting = false
	lastConnParams = nil
	clientMutex.Unlock()

	state := &healthState{}

	// 探测间隔是 healthProbeEveryNTicks，达到阈值需要 阈值 × 间隔 个巡检周期。
	ticksToFail := healthProbeFailureThreshold * healthProbeEveryNTicks
	for i := 0; i < ticksToFail-1; i++ {
		state.tick()
		if !isConnectedNow() {
			t.Fatalf("disconnected too early at tick %d, want to tolerate transient probe failures", i+1)
		}
	}

	state.tick()
	if isConnectedNow() {
		t.Fatalf("%d consecutive probe ticks must mark the connection as disconnected", ticksToFail)
	}
	clientMutex.Lock()
	kind := lastDisconnectKind
	reconnectingNow := reconnecting
	clientMutex.Unlock()
	if kind != "network" {
		t.Errorf("kind = %q, want %q (unreachable server → network issue)", kind, "network")
	}
	if reconnectingNow {
		t.Error("network issue must not immediately set reconnecting before the network recovers")
	}
}

// diagnoseNetwork 在无法判定（空 target / 无效 URL）时视为可达，避免误报网络问题。
func TestDiagnoseNetworkUnjudgeableTargetsAreReachable(t *testing.T) {
	if !diagnoseNetwork("") {
		t.Error("empty target must be treated as reachable (avoid false network issue)")
	}
	if !diagnoseNetwork("://bad-url") {
		t.Error("invalid target must be treated as reachable")
	}
}
