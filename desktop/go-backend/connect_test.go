package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// ============================================================================
// connectResult：跨 goroutine 的连接结果（旧实现是两个裸局部变量）
// ============================================================================

func TestConnectResultFirstSettleWins(t *testing.T) {
	var result connectResult

	if !result.settle("") {
		t.Fatal("first settle should win")
	}
	if result.settle("late error") {
		t.Fatal("second settle must be a no-op")
	}

	settled, msg := result.snapshot()
	if !settled {
		t.Fatal("result should be settled")
	}
	if msg != "" {
		t.Fatalf("errMsg = %q, want empty (success)", msg)
	}
}

func TestConnectResultSnapshotBeforeSettle(t *testing.T) {
	var result connectResult

	settled, msg := result.snapshot()
	if settled {
		t.Fatal("fresh result must not be settled")
	}
	if msg != "" {
		t.Fatalf("errMsg = %q, want empty", msg)
	}
}

// 旧实现里 connected / connectionError 被三个 goroutine 无同步地读写。
// 这里用 -race 反复验证"恰好一个赢家"。
func TestConnectResultConcurrentSettle(t *testing.T) {
	const goroutines = 8

	for round := 0; round < 200; round++ {
		var result connectResult
		wins := make([]bool, goroutines)

		var wg sync.WaitGroup
		for i := 0; i < goroutines; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				wins[i] = result.settle(fmt.Sprintf("err-%d", i))
			}(i)
		}
		wg.Wait()

		count := 0
		for _, won := range wins {
			if won {
				count++
			}
		}
		if count != 1 {
			t.Fatalf("round %d: expected exactly 1 winner, got %d", round, count)
		}
		if settled, _ := result.snapshot(); !settled {
			t.Fatalf("round %d: result should be settled", round)
		}
	}
}

// ============================================================================
// waitForConnectResult：连接结果状态机
// ============================================================================

func TestWaitForConnectResultSuccess(t *testing.T) {
	var result connectResult
	result.settle("")

	scanDone := make(chan struct{})
	close(scanDone)

	msg, timedOut := waitForConnectResult(&result, scanDone, time.After(time.Second))
	if timedOut {
		t.Fatal("timedOut = true, want false")
	}
	if msg != "" {
		t.Fatalf("errMsg = %q, want empty", msg)
	}
}

func TestWaitForConnectResultFailure(t *testing.T) {
	var result connectResult
	result.settle("Login failed")

	scanDone := make(chan struct{})
	close(scanDone)

	msg, timedOut := waitForConnectResult(&result, scanDone, time.After(time.Second))
	if timedOut {
		t.Fatal("timedOut = true, want false")
	}
	if msg != "Login failed" {
		t.Fatalf("errMsg = %q, want %q", msg, "Login failed")
	}
}

// 回归：stdout 结束但没有任何一方给出结论时，旧实现会返回一个空 body，
// 前端 res.json() 直接抛错。现在必须给出明确的错误信息。
func TestWaitForConnectResultUnsettledScanDone(t *testing.T) {
	var result connectResult

	scanDone := make(chan struct{})
	close(scanDone)

	msg, timedOut := waitForConnectResult(&result, scanDone, time.After(time.Second))
	if timedOut {
		t.Fatal("timedOut = true, want false")
	}
	if msg == "" {
		t.Fatal("expected an explicit error instead of an empty response body")
	}
}

func TestWaitForConnectResultTimeout(t *testing.T) {
	var result connectResult

	scanDone := make(chan struct{}) // 永不关闭
	defer close(scanDone)

	msg, timedOut := waitForConnectResult(&result, scanDone, time.After(20*time.Millisecond))
	if !timedOut {
		t.Fatal("timedOut = false, want true")
	}
	if msg != "" {
		t.Fatalf("errMsg = %q, want empty on timeout", msg)
	}
}

// 结果由另一个 goroutine 在 ticker 周期内落定 → 走轮询分支返回。
func TestWaitForConnectResultViaPolling(t *testing.T) {
	var result connectResult

	scanDone := make(chan struct{})
	defer close(scanDone)

	go func() {
		time.Sleep(30 * time.Millisecond)
		result.settle("")
	}()

	msg, timedOut := waitForConnectResult(&result, scanDone, time.After(2*time.Second))
	if timedOut {
		t.Fatal("timedOut = true, want false")
	}
	if msg != "" {
		t.Fatalf("errMsg = %q, want empty", msg)
	}
}

// ============================================================================
// stdout 行解析
// ============================================================================

func TestIsConnectSuccessLine(t *testing.T) {
	cases := []struct {
		line string
		want bool
	}{
		{"Connected successfully to node", true},
		{"Connected to node us-east-1", true},
		{"Connected", false},    // 缺 "successfully" / "to node"
		{"successfully", false}, // 缺 "Connected"
		{"Failed to connect", false},
		{"", false},
	}

	for _, tc := range cases {
		if got := isConnectSuccessLine(tc.line); got != tc.want {
			t.Errorf("isConnectSuccessLine(%q) = %v, want %v", tc.line, got, tc.want)
		}
	}
}

func TestIsConnectFailureLine(t *testing.T) {
	cases := []struct {
		line string
		want bool
	}{
		{"Login failed: bad credentials", true},
		{"Token authentication failed", true},
		{"Failed to connect to node", true},
		{"Please provide -token", true},
		{"Connected successfully to node", false},
		{"", false},
	}

	for _, tc := range cases {
		if got := isConnectFailureLine(tc.line); got != tc.want {
			t.Errorf("isConnectFailureLine(%q) = %v, want %v", tc.line, got, tc.want)
		}
	}
}

func TestUpdateTokenFromLine(t *testing.T) {
	globals := saveConnGlobals()
	defer globals.restore()

	clientMutex.Lock()
	currentToken = "old-token"
	clientMutex.Unlock()

	updateTokenFromLine("2026-01-01 Token refreshed for node, new token: abc123, expires in 1h")

	clientMutex.Lock()
	got := currentToken
	clientMutex.Unlock()

	if got != "abc123" {
		t.Fatalf("currentToken = %q, want %q", got, "abc123")
	}
}

func TestUpdateTokenFromLineIgnoresUnrelatedLines(t *testing.T) {
	globals := saveConnGlobals()
	defer globals.restore()

	clientMutex.Lock()
	currentToken = "keep-me"
	clientMutex.Unlock()

	// "Token refreshed" 但没有 "new token: " 段 → 不应改动
	updateTokenFromLine("Token refreshed")
	updateTokenFromLine("")
	updateTokenFromLine("Connected successfully to node")

	clientMutex.Lock()
	got := currentToken
	clientMutex.Unlock()

	if got != "keep-me" {
		t.Fatalf("currentToken = %q, want it untouched (%q)", got, "keep-me")
	}
}

// ============================================================================
// 端口预检
// ============================================================================

func TestCheckPortsAvailable(t *testing.T) {
	if msg := checkPortsAvailable(freePort(t), freePort(t)); msg != "" {
		t.Fatalf("checkPortsAvailable on two free ports = %q, want empty", msg)
	}
}

func TestCheckPortsAvailableReportsSocksPortInUse(t *testing.T) {
	port, l := busyPort(t)
	defer l.Close()

	msg := checkPortsAvailable(port, freePort(t))
	if !strings.Contains(msg, "SOCKS5 port") {
		t.Fatalf("message = %q, want it to mention the SOCKS5 port", msg)
	}
	if !strings.Contains(msg, fmt.Sprint(port)) {
		t.Fatalf("message = %q, want it to include port %d", msg, port)
	}
}

func TestCheckPortsAvailableReportsHTTPPortInUse(t *testing.T) {
	port, l := busyPort(t)
	defer l.Close()

	msg := checkPortsAvailable(freePort(t), port)
	if !strings.Contains(msg, "HTTP port") {
		t.Fatalf("message = %q, want it to mention the HTTP port", msg)
	}
}

// ============================================================================
// getClientPath
// ============================================================================

func clientBinaryName() string {
	if runtime.GOOS == "windows" {
		return "aldux-proxy-client.exe"
	}
	return "aldux-proxy-client"
}

func chdirTo(t *testing.T, dir string) {
	t.Helper()

	old, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir %s: %v", dir, err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
}

func TestGetClientPathFindsBinaryInWorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	name := clientBinaryName()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write fake client: %v", err)
	}

	chdirTo(t, dir)
	t.Setenv("PATH", "")

	got := getClientPath()
	if got == "" {
		t.Fatal("getClientPath() = \"\", want the binary in the working directory")
	}
	if filepath.Base(got) != name {
		t.Fatalf("getClientPath() = %q, want basename %q", got, name)
	}
	if !filepath.IsAbs(got) {
		t.Fatalf("getClientPath() = %q, want an absolute path", got)
	}
}

func TestGetClientPathFindsBinaryInParentDirectory(t *testing.T) {
	root := t.TempDir()
	name := clientBinaryName()
	if err := os.WriteFile(filepath.Join(root, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write fake client: %v", err)
	}

	child := filepath.Join(root, "child")
	if err := os.Mkdir(child, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	chdirTo(t, child)
	t.Setenv("PATH", "")

	// macOS 上 t.TempDir() 给的是 /var/...，而 Getwd() 会解析成 /private/var/...。
	// 用 Getwd() 推导期望值，避免被符号链接干扰。
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}

	got := getClientPath()
	if filepath.Base(got) != name {
		t.Fatalf("getClientPath() = %q, want the binary found one level up", got)
	}
	if want := filepath.Join(filepath.Dir(wd), name); got != want {
		t.Fatalf("getClientPath() = %q, want %q", got, want)
	}
}

func TestGetClientPathReturnsEmptyWhenMissing(t *testing.T) {
	chdirTo(t, t.TempDir())
	t.Setenv("PATH", "")

	if got := getClientPath(); got != "" {
		t.Fatalf("getClientPath() = %q, want \"\"", got)
	}
}

// ============================================================================
// handleConnect 的前置校验（不启动子进程的路径）
// ============================================================================

func TestHandleConnectAllowsCORSPreflight(t *testing.T) {
	rec := httptest.NewRecorder()
	handleConnect(rec, httptest.NewRequest(http.MethodOptions, "/api/connect", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if body := rec.Body.String(); body != "" {
		t.Fatalf("body = %q, want empty", body)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want %q", got, "*")
	}
}

func TestHandleConnectRejectsNonPost(t *testing.T) {
	rec := httptest.NewRecorder()
	handleConnect(rec, httptest.NewRequest(http.MethodGet, "/api/connect", nil))

	assertConnectResponse(t, rec, false, "Method not allowed")
}

func TestHandleConnectRejectsInvalidJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	handleConnect(rec, httptest.NewRequest(http.MethodPost, "/api/connect", strings.NewReader("{not json")))

	assertConnectResponse(t, rec, false, "Invalid request")
}

func TestHandleConnectShortCircuitsWhenAlreadyConnected(t *testing.T) {
	globals := saveConnGlobals()
	defer globals.restore()

	setConnected(true, "us-east-1")

	rec := httptest.NewRecorder()
	handleConnect(rec, httptest.NewRequest(http.MethodPost, "/api/connect", strings.NewReader(`{"serverId":"n1"}`)))

	assertConnectResponse(t, rec, true, "Already connected")
}

// 回归：客户端可执行文件缺失时必须给出明确原因，而不是继续往下走。
func TestHandleConnectReportsMissingClientBinary(t *testing.T) {
	globals := saveConnGlobals()
	defer globals.restore()

	setConnected(false, "")
	chdirTo(t, t.TempDir())
	t.Setenv("PATH", "")

	body := `{"serverId":"n1","serverName":"n1","socksPort":1080,"httpPort":8080,"proxyType":"http"}`
	rec := httptest.NewRecorder()
	handleConnect(rec, httptest.NewRequest(http.MethodPost, "/api/connect", strings.NewReader(body)))

	assertConnectResponse(t, rec, false, "Client executable not found")
}

// 回归：端口被占用时必须在启动子进程之前就拒绝。
func TestHandleConnectRejectsBusyPortBeforeLaunch(t *testing.T) {
	globals := saveConnGlobals()
	defer globals.restore()

	setConnected(false, "")

	// 先让 getClientPath 找得到"客户端"，才能走到端口预检。
	dir := t.TempDir()
	name := clientBinaryName()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write fake client: %v", err)
	}
	chdirTo(t, dir)
	t.Setenv("PATH", "")

	socksPort, l := busyPort(t)
	defer l.Close()

	body := fmt.Sprintf(`{"serverId":"n1","serverName":"n1","socksPort":%d,"httpPort":%d,"proxyType":"http"}`,
		socksPort, freePort(t))
	rec := httptest.NewRecorder()
	handleConnect(rec, httptest.NewRequest(http.MethodPost, "/api/connect", strings.NewReader(body)))

	var resp ConnectResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response %q: %v", rec.Body.String(), err)
	}
	if resp.Success {
		t.Fatalf("response = %+v, want failure because the SOCKS5 port is busy", resp)
	}
	if !strings.Contains(resp.Message, "SOCKS5 port") {
		t.Fatalf("message = %q, want it to mention the SOCKS5 port", resp.Message)
	}

	// 子进程绝不能被启动。
	clientMutex.Lock()
	cmd := clientCmd
	clientMutex.Unlock()
	if cmd != nil {
		t.Fatalf("clientCmd = %v, want nil (no process should have been started)", cmd)
	}
}

func assertConnectResponse(t *testing.T, rec *httptest.ResponseRecorder, wantSuccess bool, wantMessage string) {
	t.Helper()

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var resp ConnectResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response %q: %v", rec.Body.String(), err)
	}
	if resp.Success != wantSuccess {
		t.Errorf("success = %v, want %v", resp.Success, wantSuccess)
	}
	if resp.Message != wantMessage {
		t.Errorf("message = %q, want %q", resp.Message, wantMessage)
	}
}
