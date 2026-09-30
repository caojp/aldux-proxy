package api

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// scrapeMetrics 抓取 /metrics 端点并返回 Prometheus 文本输出。
func scrapeMetrics(t *testing.T, mux *http.ServeMux) string {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	return rec.Body.String()
}

// metricValue 从 Prometheus 文本输出中取出指定指标 + 标签组合的数值。
// labels 传 "" 表示该指标没有标签。找不到时返回 -1。
func metricValue(body, metricName, labels string) float64 {
	prefix := metricName
	if labels != "" {
		prefix += "{" + labels + "}"
	}
	prefix += " "

	for _, line := range strings.Split(body, "\n") {
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(line[len(prefix):]), 64)
		if err != nil {
			return -1
		}
		return v
	}
	return -1
}

// 回归用例：InstrumentHandler 此前没有任何调用方，导致
// aldux_http_requests_total / aldux_http_request_duration_seconds /
// aldux_http_requests_in_flight 三个指标在线上始终为空。
// 本用例走完整路由装配，确认请求确实被计入。
func TestRegister_InstrumentsHTTPMetrics(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()

	mux := newMux(handler)

	// 发请求前，该标签组合不应存在。
	assert.Equal(t, -1.0, metricValue(scrapeMetrics(t, mux), "aldux_http_requests_total",
		`endpoint="/api/health",method="GET",status="OK"`))

	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := scrapeMetrics(t, mux)

	// endpoint 标签必须是路由模式，而不是原始请求路径。
	assert.Equal(t, 1.0, metricValue(body, "aldux_http_requests_total",
		`endpoint="/api/health",method="GET",status="OK"`))

	// 直方图必须记录了这次请求。
	assert.Equal(t, 1.0, metricValue(body, "aldux_http_request_duration_seconds_count",
		`endpoint="/api/health",method="GET"`))

	// 请求结束后 in-flight 必须回到 0。
	assert.Equal(t, 0.0, metricValue(body, "aldux_http_requests_in_flight", ""))
}

// 被方法守卫拒绝的请求同样会被计入——指标度量的是客户端实际收到的响应。
func TestRegister_InstrumentsRejectedRequests(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()

	mux := newMux(handler)

	// /api/health 只允许 GET。
	req := httptest.NewRequest(http.MethodPost, "/api/health", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	require.Equal(t, http.StatusMethodNotAllowed, rec.Code)

	assert.Equal(t, 1.0, metricValue(scrapeMetrics(t, mux), "aldux_http_requests_total",
		`endpoint="/api/health",method="POST",status="Method Not Allowed"`))
}

// /metrics 由 Register 单独挂载，不经过 mount()，因此抓取它自己不会产生
// endpoint="/metrics" 的计数——否则每次采集都会自我放大。
func TestRegister_MetricsEndpointIsNotSelfInstrumented(t *testing.T) {
	handler, _, cleanup := setupTestHandler()
	defer cleanup()

	mux := newMux(handler)
	body := scrapeMetrics(t, mux)

	assert.NotContains(t, body, `endpoint="/metrics"`)
	assert.Equal(t, -1.0, metricValue(body, "aldux_http_requests_total", `endpoint="/metrics"`))
}
