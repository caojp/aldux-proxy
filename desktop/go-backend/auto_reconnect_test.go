package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// logsContain 判断日志缓冲区是否包含指定片段（SSE 是异步的，日志是同步写入的）。
func logsContain(sub string) bool {
	logMutex.Lock()
	defer logMutex.Unlock()
	for _, l := range logBuffer {
		if strings.Contains(l, sub) {
			return true
		}
	}
	return false
}

// ============================================================================
// startAutoReconnect：自动重连状态机
// ============================================================================

// 没有上次连接参数时安全跳过，不误报也不产生副作用。
func TestStartAutoReconnectSkipsWithoutParams(t *testing.T) {
	globals := saveConnGlobals()
	defer globals.restore()
	resetLogs()

	clientMutex.Lock()
	isConnected = false
	reconnecting = false
	lastConnParams = nil
	clientMutex.Unlock()

	startAutoReconnect()

	clientMutex.Lock()
	reconnectingNow := reconnecting
	clientMutex.Unlock()
	if reconnectingNow {
		t.Error("reconnecting must stay false when there is nothing to reconnect with")
	}
	if !logsContain("没有上次连接参数") {
		t.Error("expected a log about missing connection params")
	}
}

// 已处于自动重连中时不重复触发。
func TestStartAutoReconnectSkipsWhenAlreadyReconnecting(t *testing.T) {
	globals := saveConnGlobals()
	defer globals.restore()
	resetLogs()

	clientMutex.Lock()
	isConnected = false
	reconnecting = true
	lastConnParams = &connParams{}
	clientMutex.Unlock()

	startAutoReconnect()

	clientMutex.Lock()
	reconnectingNow := reconnecting
	clientMutex.Unlock()
	if !reconnectingNow {
		t.Error("reconnecting must stay true (no duplicate trigger)")
	}
	if logsContain("正在自动重连") {
		t.Error("must not start a second reconnect while one is in progress")
	}
}

// 已连接时不触发自动重连。
func TestStartAutoReconnectSkipsWhenConnected(t *testing.T) {
	globals := saveConnGlobals()
	defer globals.restore()
	resetLogs()

	clientMutex.Lock()
	isConnected = true
	reconnecting = false
	lastConnParams = &connParams{}
	clientMutex.Unlock()

	startAutoReconnect()

	if !isConnectedNow() {
		t.Fatal("connection must stay connected")
	}
}

// 失败路径：自动重连启动客户端后判定硬失败（Login failed）
// → 记"自动重连失败"、归类 client、停止自动重连。
func TestStartAutoReconnectReportsFailure(t *testing.T) {
	globals := saveConnGlobals()
	defer globals.restore()
	resetLogs()

	// fake client：输出硬失败行后退出
	dir := t.TempDir()
	name := clientBinaryName()
	script := "#!/bin/sh\necho 'Login failed: bad token'\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
		t.Fatalf("write fake client: %v", err)
	}
	chdirTo(t, dir)
	t.Setenv("PATH", "")

	socksPort := freePort(t)
	httpPort := freePort(t)

	clientMutex.Lock()
	isConnected = false
	reconnecting = false
	lastDisconnectReason = "旧原因"
	lastDisconnectKind = ""
	lastConnParams = &connParams{
		req: ConnectRequest{
			ServerId: "n1", ServerName: "n1", ServerAddress: "127.0.0.1", ServerPort: 8443,
			ServerWsPath: "/ws", NodeApiUrl: "http://127.0.0.1:8090",
			ManagerApiUrl: "http://127.0.0.1:1", SocksPort: socksPort, HttpPort: httpPort,
			ProxyType: "http",
		},
		token: "tok",
	}
	clientMutex.Unlock()

	startAutoReconnect()

	clientMutex.Lock()
	reason := lastDisconnectReason
	kind := lastDisconnectKind
	reconnectingNow := reconnecting
	clientMutex.Unlock()

	if !strings.HasPrefix(reason, "自动重连失败") {
		t.Errorf("reason = %q, want it to start with 自动重连失败", reason)
	}
	if kind != "client" {
		t.Errorf("kind = %q, want %q", kind, "client")
	}
	if reconnectingNow {
		t.Error("auto-reconnect must stop after a failed attempt")
	}
}

// cancelAutoReconnect 清除 reconnecting 标志（用户手动连接/断开时调用）。
func TestCancelAutoReconnect(t *testing.T) {
	globals := saveConnGlobals()
	defer globals.restore()

	clientMutex.Lock()
	reconnecting = true
	clientMutex.Unlock()

	cancelAutoReconnect()

	clientMutex.Lock()
	now := reconnecting
	clientMutex.Unlock()
	if now {
		t.Error("cancelAutoReconnect must clear the reconnecting flag")
	}
}

// ============================================================================
// markDisconnected：断开原因分类
// ============================================================================

// 直连服务器成功（网络正常）→ 归类"客户端/隧道掉线"，触发自动重连。
func TestMarkDisconnectedClassifiesClientIssue(t *testing.T) {
	globals := saveConnGlobals()
	defer globals.restore()
	resetLogs()

	cmd := startIdleProcess(t)
	port, l := busyPort(t) // 本地 TCP 可连 → diagnoseNetwork 判定网络正常
	defer l.Close()

	clientMutex.Lock()
	isConnected = true
	currentServer = "us-east-1"
	clientCmd = cmd
	currentSocksPort = 0
	currentHttpPort = 0
	currentProxyType = "http"
	currentManagerURL = fmt.Sprintf("http://127.0.0.1:%d", port)
	lastDisconnectReason = ""
	lastDisconnectKind = ""
	reconnecting = false
	lastConnParams = nil
	clientMutex.Unlock()

	snapshot := readConnSnapshot()
	state := &healthState{}
	state.markDisconnected(snapshot, "与节点/服务端的连接已中断（连续探测失败）")

	clientMutex.Lock()
	kind := lastDisconnectKind
	clientMutex.Unlock()
	if kind != "client" {
		t.Errorf("kind = %q, want %q (server reachable → client issue)", kind, "client")
	}
	if !logsContain("正在自动重连") {
		t.Error("expected a log about starting auto-reconnect")
	}
}

// ============================================================================
// 状态上报：kind / reconnecting 字段
// ============================================================================

func TestStatusPayloadIncludesKindAndReconnecting(t *testing.T) {
	globals := saveConnGlobals()
	defer globals.restore()

	clientMutex.Lock()
	isConnected = false
	currentServer = ""
	lastDisconnectReason = "网络连接异常"
	lastDisconnectKind = "network"
	reconnecting = false
	clientMutex.Unlock()

	payload := statusPayload()
	if !strings.Contains(payload, `"kind":"network"`) {
		t.Errorf("status payload missing kind: %s", payload)
	}
	if !strings.Contains(payload, `"reconnecting":false`) {
		t.Errorf("status payload missing reconnecting: %s", payload)
	}

	clientMutex.Lock()
	reconnecting = true
	clientMutex.Unlock()
	payload = statusPayload()
	if !strings.Contains(payload, `"reconnecting":true`) {
		t.Errorf("status payload missing reconnecting=true: %s", payload)
	}
}

func TestHandleStatusIncludesKindAndReconnecting(t *testing.T) {
	globals := saveConnGlobals()
	defer globals.restore()

	clientMutex.Lock()
	isConnected = false
	currentServer = ""
	lastDisconnectReason = "自动重连失败：30 秒内未能重新连接"
	lastDisconnectKind = "client"
	reconnecting = false
	clientMutex.Unlock()

	rec := httptest.NewRecorder()
	handleStatus(rec, httptest.NewRequest(http.MethodGet, "/api/status", nil))

	var resp StatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if resp.Kind != "client" {
		t.Errorf("Kind = %q, want %q", resp.Kind, "client")
	}
	if resp.Reconnecting {
		t.Error("Reconnecting = true, want false")
	}
}
