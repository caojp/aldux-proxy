package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// ============================================================================
// 并发安全的 ResponseWriter（SSE 测试需要一边写一边读）
// ============================================================================

type syncRecorder struct {
	mu     sync.Mutex
	buf    bytes.Buffer
	header http.Header
	status int
}

func newSyncRecorder() *syncRecorder {
	return &syncRecorder{header: make(http.Header), status: http.StatusOK}
}

func (s *syncRecorder) Header() http.Header { return s.header }

func (s *syncRecorder) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

func (s *syncRecorder) WriteHeader(code int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status = code
}

// Flush 让 *syncRecorder 满足 http.Flusher —— handleSSE 要求这一点。
func (s *syncRecorder) Flush() {}

func (s *syncRecorder) body() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

func (s *syncRecorder) statusCode() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

// ============================================================================
// 工具函数
// ============================================================================

func TestEscapeJSONString(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{`plain`, `plain`},
		{`he said "hi"`, `he said \"hi\"`},
		{`back\slash`, `back\\slash`},
		{"line1\nline2", `line1\nline2`},
		{"cr\rhere", `cr\rhere`},
		{"tab\there", `tab\there`},
		{"", ""},
	}

	for _, tc := range cases {
		if got := escapeJSONString(tc.in); got != tc.want {
			t.Errorf("escapeJSONString(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// 转义后的内容必须仍是合法 JSON —— 这是 addLog 直接拼字符串的前提。
func TestEscapeJSONStringProducesValidJSON(t *testing.T) {
	payload := "quote\" backslash\\ newline\n tab\t"
	frame := `{"message":"` + escapeJSONString(payload) + `"}`

	var decoded struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal([]byte(frame), &decoded); err != nil {
		t.Fatalf("escaped output is not valid JSON: %v (frame=%s)", err, frame)
	}
	if decoded.Message != payload {
		t.Fatalf("round-trip = %q, want %q", decoded.Message, payload)
	}
}

func TestMaskToken(t *testing.T) {
	cases := []struct {
		token string
		want  string
	}{
		{"", "******"},
		{"short", "******"},
		{"12345678", "******"}, // 恰好 8 位，仍然全遮
		{"123456789", "1234...6789"},
		{"abcdefghijklmnop", "abcd...mnop"},
	}

	for _, tc := range cases {
		if got := maskToken(tc.token); got != tc.want {
			t.Errorf("maskToken(%q) = %q, want %q", tc.token, got, tc.want)
		}
	}
}

func TestClassifyLogLevel(t *testing.T) {
	cases := []struct {
		line string
		want string
	}{
		{"connection ERROR occurred", "ERROR"},
		{"handshake FAILED", "ERROR"},
		{"panic: runtime error", "ERROR"},
		{"connection REFUSED", "ERROR"},
		{"dial tcp: i/o TIMEOUT", "ERROR"},
		{"unsupported proxy type", "ERROR"},
		{"something WARN here", "WARN"},
		{"deprecated option ignored", "WARN"},
		{"port already in use", "WARN"}, // 大小写不敏感
		{"connected to node", "INFO"},
		{"", "INFO"},
	}

	for _, tc := range cases {
		if got := classifyLogLevel(tc.line); got != tc.want {
			t.Errorf("classifyLogLevel(%q) = %q, want %q", tc.line, got, tc.want)
		}
	}
}

func TestExtractBearerToken(t *testing.T) {
	cases := []struct {
		header string
		want   string
	}{
		{"Bearer abc123", "abc123"},
		{"Bearer   spaced   ", "spaced"},
		{"bearer lowercase-scheme", ""}, // scheme 大小写敏感，与旧实现一致
		{"Basic dXNlcjpwYXNz", ""},
		{"", ""},
		{"abc123", ""},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, "/api/token", nil)
		if tc.header != "" {
			req.Header.Set("Authorization", tc.header)
		}
		if got := extractBearerToken(req); got != tc.want {
			t.Errorf("extractBearerToken(%q) = %q, want %q", tc.header, got, tc.want)
		}
	}
}

// ============================================================================
// handleToken / handleStatus
// ============================================================================

func TestHandleTokenReturnsCurrentToken(t *testing.T) {
	globals := saveConnGlobals()
	defer globals.restore()

	clientMutex.Lock()
	currentToken = "tok-123"
	clientMutex.Unlock()

	rec := httptest.NewRecorder()
	handleToken(rec, httptest.NewRequest(http.MethodGet, "/api/token", nil))

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, "*")
	}

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	if body["success"] != true {
		t.Errorf("success = %v, want true", body["success"])
	}
	if body["token"] != "tok-123" {
		t.Errorf("token = %v, want %q", body["token"], "tok-123")
	}
}

func TestHandleTokenRejectsNonGet(t *testing.T) {
	rec := httptest.NewRecorder()
	handleToken(rec, httptest.NewRequest(http.MethodPost, "/api/token", nil))

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	if body["success"] != false {
		t.Errorf("success = %v, want false", body["success"])
	}
}

func TestHandleStatusReflectsConnectionState(t *testing.T) {
	globals := saveConnGlobals()
	defer globals.restore()

	setConnected(true, "us-east-1")

	rec := httptest.NewRecorder()
	handleStatus(rec, httptest.NewRequest(http.MethodGet, "/api/status", nil))

	var body StatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	if !body.Connected {
		t.Error("connected = false, want true")
	}
	if body.ServerName != "us-east-1" {
		t.Errorf("serverName = %q, want %q", body.ServerName, "us-east-1")
	}
}

func TestHandleStatusIncludesDisconnectReason(t *testing.T) {
	globals := saveConnGlobals()
	defer globals.restore()

	clientMutex.Lock()
	isConnected = false
	lastDisconnectReason = "network heartbeat lost"
	clientMutex.Unlock()

	rec := httptest.NewRecorder()
	handleStatus(rec, httptest.NewRequest(http.MethodGet, "/api/status", nil))

	var body StatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	if body.Reason != "network heartbeat lost" {
		t.Errorf("reason = %q, want disconnect reason", body.Reason)
	}
}

// ============================================================================
// handleLogs / handleClearLogs
// ============================================================================

func TestHandleLogsReturnsSnapshot(t *testing.T) {
	resetLogs()
	t.Cleanup(resetLogs)

	addLog("INFO", "hello")
	addLog("ERROR", "boom")

	rec := httptest.NewRecorder()
	handleLogs(rec, httptest.NewRequest(http.MethodGet, "/api/logs", nil))

	var body LogResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	if len(body.Logs) != 2 {
		t.Fatalf("got %d log lines, want 2: %v", len(body.Logs), body.Logs)
	}
	if !strings.Contains(body.Logs[0], "hello") {
		t.Errorf("logs[0] = %q, want it to contain %q", body.Logs[0], "hello")
	}
	if !strings.Contains(body.Logs[1], "boom") {
		t.Errorf("logs[1] = %q, want it to contain %q", body.Logs[1], "boom")
	}
}

// handleLogs 必须返回副本：否则调用方改动会污染日志缓冲区。
func TestHandleLogsReturnsACopy(t *testing.T) {
	resetLogs()
	t.Cleanup(resetLogs)

	addLog("INFO", "original")

	rec := httptest.NewRecorder()
	handleLogs(rec, httptest.NewRequest(http.MethodGet, "/api/logs", nil))

	var body LogResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	body.Logs[0] = "mutated"

	logMutex.Lock()
	stored := logBuffer[0]
	logMutex.Unlock()

	if strings.Contains(stored, "mutated") {
		t.Fatal("mutating the response slice leaked back into the log buffer")
	}
}

func TestHandleClearLogsEmptiesBuffer(t *testing.T) {
	resetLogs()
	t.Cleanup(resetLogs)

	addLog("INFO", "will be cleared")

	rec := httptest.NewRecorder()
	handleClearLogs(rec, httptest.NewRequest(http.MethodGet, "/api/logs/clear", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var body map[string]bool
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	if !body["success"] {
		t.Error("success = false, want true")
	}

	logMutex.Lock()
	n := len(logBuffer)
	logMutex.Unlock()
	if n != 0 {
		t.Fatalf("log buffer has %d entries after clear, want 0", n)
	}
}

// ============================================================================
// handleDisconnect
// ============================================================================

func TestHandleDisconnectWithoutClientSucceeds(t *testing.T) {
	globals := saveConnGlobals()
	defer globals.restore()

	setConnected(true, "us-east-1")

	rec := httptest.NewRecorder()
	handleDisconnect(rec, httptest.NewRequest(http.MethodPost, "/api/disconnect", nil))

	assertConnectResponse(t, rec, true, "Disconnected")

	clientMutex.Lock()
	defer clientMutex.Unlock()
	if isConnected {
		t.Error("isConnected = true after disconnect, want false")
	}
	if currentServer != "" {
		t.Errorf("currentServer = %q after disconnect, want empty", currentServer)
	}
}

func TestHandleDisconnectAllowsCORSPreflight(t *testing.T) {
	rec := httptest.NewRecorder()
	handleDisconnect(rec, httptest.NewRequest(http.MethodOptions, "/api/disconnect", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if body := rec.Body.String(); body != "" {
		t.Fatalf("body = %q, want empty", body)
	}
}

// ============================================================================
// handleSSE
// ============================================================================

func TestHandleSSERejectsNonGet(t *testing.T) {
	rec := httptest.NewRecorder()
	handleSSE(rec, httptest.NewRequest(http.MethodPost, "/api/events", nil))

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestHandleSSEStreamsStatusAndLogs(t *testing.T) {
	globals := saveConnGlobals()
	defer globals.restore()

	resetLogs()
	t.Cleanup(resetLogs)

	setConnected(true, "us-east-1")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rec := newSyncRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/events", nil).WithContext(ctx)

	done := make(chan struct{})
	go func() {
		defer close(done)
		handleSSE(rec, req)
	}()

	// 1) 连上就应收到一份状态快照
	waitFor(t, "the initial status frame", func() bool {
		return strings.Contains(rec.body(), "event: status")
	})
	if body := rec.body(); !strings.Contains(body, "us-east-1") {
		t.Errorf("initial frame = %q, want it to carry the server name", body)
	}

	// 2) 之后的日志应实时推送
	addLog("INFO", "hello from sse test")
	waitFor(t, "the broadcast log frame", func() bool {
		return strings.Contains(rec.body(), "hello from sse test")
	})

	// 3) 取消后 handler 必须退出并注销订阅
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("handleSSE did not return after the request context was cancelled")
	}

	sseClientsMu.Lock()
	n := len(sseClients)
	sseClientsMu.Unlock()
	if n != 0 {
		t.Fatalf("%d SSE subscribers remain after cancel, want 0", n)
	}
}

// 订阅表初始化过才能安全订阅；这里顺带锁定"取消即注销"的行为。
func TestSubscribeUnsubscribeSSE(t *testing.T) {
	ch := make(chan string, 1)

	subscribeSSE(ch)
	sseClientsMu.Lock()
	_, present := sseClients[ch]
	sseClientsMu.Unlock()
	if !present {
		t.Fatal("channel was not registered")
	}

	unsubscribeSSE(ch)
	sseClientsMu.Lock()
	_, present = sseClients[ch]
	sseClientsMu.Unlock()
	if present {
		t.Fatal("channel was not removed")
	}

	if _, open := <-ch; open {
		t.Fatal("unsubscribeSSE should have closed the channel")
	}
}
