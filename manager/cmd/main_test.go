package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aldux-proxy/manager/internal/service"
	"aldux-proxy/pkg/config"
)

// ============================================================================
// corsMiddleware
// ============================================================================

// 记录 next 是否被调用，用于区分"中间件自己应答"与"转发给下游"。
func recordingHandler(called *bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*called = true
		w.WriteHeader(http.StatusOK)
	})
}

// testAllowedOrigins 返回一份最小白名单，避免测试依赖真实的默认值集合。
func testAllowedOrigins() map[string]bool {
	return map[string]bool{
		"http://localhost:5173": true,
		"http://localhost:3000": true,
	}
}

func TestCorsMiddlewareAllowsWhitelistedOrigin(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/nodes", nil)
	req.Header.Set("Origin", "http://localhost:5173")

	var called bool
	corsMiddleware(testAllowedOrigins(), recordingHandler(&called)).ServeHTTP(rec, req)

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Errorf("Access-Control-Allow-Origin = %q, want the request origin echoed back", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Errorf("Access-Control-Allow-Credentials = %q, want %q", got, "true")
	}
	if !called {
		t.Error("a normal GET must be forwarded to the next handler")
	}
}

// 回归用例：旧实现在 /api/ 路径下回显任意 Origin，同时声明
// Access-Control-Allow-Credentials: true，等价于允许任何网站携带用户
// cookie 调用管理接口。现在非白名单来源只能拿到不带凭据的通配符。
func TestCorsMiddlewareDoesNotGrantCredentialsToUnlistedOrigin(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/nodes", nil)
	req.Header.Set("Origin", "http://not-whitelisted.example")

	var called bool
	corsMiddleware(testAllowedOrigins(), recordingHandler(&called)).ServeHTTP(rec, req)

	if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "" {
		t.Errorf("Access-Control-Allow-Credentials = %q, want empty for a non-whitelisted origin", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("Access-Control-Allow-Origin = %q, want %q so Bearer clients keep working", got, "*")
	}
	if !called {
		t.Error("a normal GET must be forwarded to the next handler")
	}
}

// 请求未带 Origin 时不得回显空字符串——那会产出非法的
// Access-Control-Allow-Origin 头。
func TestCorsMiddlewareNeverEmitsEmptyAllowOrigin(t *testing.T) {
	for _, path := range []string{"/api/nodes", "/index.html"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)

		corsMiddleware(testAllowedOrigins(), recordingHandler(new(bool))).ServeHTTP(rec, req)

		if got, ok := rec.Header()["Access-Control-Allow-Origin"]; ok {
			if len(got) == 1 && got[0] == "" {
				t.Errorf("%s: Access-Control-Allow-Origin emitted as an empty value", path)
			}
		}
	}
}

func TestCorsMiddlewareSkipsHeadersForUnlistedOriginOnStaticPath(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/index.html", nil)
	req.Header.Set("Origin", "http://not-whitelisted.example")

	corsMiddleware(testAllowedOrigins(), recordingHandler(new(bool))).ServeHTTP(rec, req)

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("Access-Control-Allow-Origin = %q, want empty for a non-whitelisted origin", got)
	}
}

// 响应随 Origin 变化，必须带 Vary，否则共享缓存会把一个站点的 CORS 头
// 复用给另一个站点。
func TestCorsMiddlewareSetsVaryOrigin(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/nodes", nil)
	req.Header.Set("Origin", "http://localhost:5173")

	corsMiddleware(testAllowedOrigins(), recordingHandler(new(bool))).ServeHTTP(rec, req)

	if got := rec.Header().Get("Vary"); !strings.Contains(got, "Origin") {
		t.Errorf("Vary = %q, want it to contain %q", got, "Origin")
	}
}

func TestCorsMiddlewareAnswersPreflightWithoutForwarding(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodOptions, "/api/nodes", nil)
	req.Header.Set("Origin", "http://localhost:5173")

	var called bool
	corsMiddleware(testAllowedOrigins(), recordingHandler(&called)).ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	if called {
		t.Error("OPTIONS must be answered by the middleware itself")
	}
}

// ============================================================================
// corsAllowedOrigins
// ============================================================================

func TestCorsAllowedOriginsIncludesBuiltInDefaults(t *testing.T) {
	allowed := corsAllowedOrigins()

	for _, origin := range defaultAllowedOrigins {
		if !allowed[origin] {
			t.Errorf("default origin %q missing from the allowlist", origin)
		}
	}
}

func TestCorsAllowedOriginsAppendsEnvOverrides(t *testing.T) {
	t.Setenv(corsOriginsEnv, " https://admin.example , https://alt.example ,, ")

	allowed := corsAllowedOrigins()

	for _, origin := range []string{"https://admin.example", "https://alt.example"} {
		if !allowed[origin] {
			t.Errorf("env-supplied origin %q missing from the allowlist", origin)
		}
	}
	// 空片段必须被忽略，不能变成 "" 这个键——否则不带 Origin 的请求会被
	// 误判为白名单来源。
	if allowed[""] {
		t.Error(`empty string must never become an allowlist entry`)
	}
	// 内置默认值不应被环境变量覆盖掉。
	if !allowed["http://localhost:5173"] {
		t.Error("built-in defaults must survive when the env var is set")
	}
}

// ============================================================================
// spaHandler
// ============================================================================

// newWebDir 建一个最小的前端产物目录：index.html + assets/app.js。
func newWebDir(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>INDEX</html>"), 0o644); err != nil {
		t.Fatalf("write index.html: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatalf("mkdir assets: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "app.js"), []byte("console.log(1)"), 0o644); err != nil {
		t.Fatalf("write app.js: %v", err)
	}
	return dir
}

func newSPAHandler(dir string, called *bool) http.Handler {
	return spaHandler(recordingHandler(called), http.FileServer(http.Dir(dir)), dir)
}

func TestSPAHandlerForwardsAPIPaths(t *testing.T) {
	dir := newWebDir(t)
	var called bool
	h := newSPAHandler(dir, &called)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/nodes", nil))

	if !called {
		t.Fatal("/api/ requests must be forwarded to the API handler")
	}
}

// /metrics 必须走 API handler，否则 Prometheus 抓到的是 index.html。
func TestSPAHandlerForwardsMetricsPath(t *testing.T) {
	dir := newWebDir(t)
	var called bool
	h := newSPAHandler(dir, &called)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))

	if !called {
		t.Fatal("/metrics must be forwarded to the API handler")
	}
}

func TestSPAHandlerServesIndexAtRoot(t *testing.T) {
	dir := newWebDir(t)
	var called bool
	h := newSPAHandler(dir, &called)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), "INDEX") {
		t.Errorf("body = %q, want the index.html content", rec.Body.String())
	}
	if called {
		t.Error("the root path must be served directly, not forwarded to the API handler")
	}
}

func TestSPAHandlerServesExistingAsset(t *testing.T) {
	dir := newWebDir(t)
	var called bool
	h := newSPAHandler(dir, &called)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), "console.log(1)") {
		t.Errorf("body = %q, want the asset content", rec.Body.String())
	}
}

// 未知路由回落到 index.html，交给前端路由处理。
func TestSPAHandlerFallsBackToIndexForUnknownRoute(t *testing.T) {
	dir := newWebDir(t)
	var called bool
	h := newSPAHandler(dir, &called)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dashboard/nodes", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), "INDEX") {
		t.Errorf("body = %q, want the index.html fallback", rec.Body.String())
	}
}

// 相对路径逃逸必须在 filepath.Clean 之后的第一步就被拦下。
// （紧随其后的 filepath.Rel 检查在当前实现下基本不可达——Clean 已经做过
//
//	归一化——保留它是纵深防御。）
func TestSPAHandlerRejectsRelativeTraversal(t *testing.T) {
	dir := newWebDir(t)
	var called bool
	h := newSPAHandler(dir, &called)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.URL.Path = "../../etc/passwd"

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d (path must not escape the web root)", rec.Code, http.StatusBadRequest)
	}
	if called {
		t.Error("a rejected traversal must not reach the API handler")
	}
}

// ============================================================================
// resolveJWTSecret
// ============================================================================

func TestResolveJWTSecretPrefersConfiguredValue(t *testing.T) {
	cfg := config.NewDefaultManagerConfig()
	cfg.JWT.Secret = "configured-secret-value"

	if got := resolveJWTSecret(cfg); got != "configured-secret-value" {
		t.Fatalf("resolveJWTSecret() = %q, want the configured secret", got)
	}
}

// 兜底密钥必须满足 NewAuthService 的最小长度校验，否则未设置 JWT_SECRET 时
// 服务会在启动阶段直接失败。
func TestResolveJWTSecretFallbackSatisfiesAuthServiceRequirement(t *testing.T) {
	cfg := config.NewDefaultManagerConfig()
	cfg.JWT.Secret = ""

	got := resolveJWTSecret(cfg)
	if got != insecureDevJWTSecret {
		t.Fatalf("resolveJWTSecret() = %q, want the insecure dev fallback", got)
	}
	if len(got) < service.MinJWTSecretLength {
		t.Fatalf("fallback secret is %d chars, but NewAuthService requires at least %d",
			len(got), service.MinJWTSecretLength)
	}
}
