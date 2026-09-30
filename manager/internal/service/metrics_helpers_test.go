package service

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBoolLabel(t *testing.T) {
	assert.Equal(t, "true", boolLabel(true))
	assert.Equal(t, "false", boolLabel(false))
}

// 回归用例：旧实现每次 WriteHeader 都覆盖 rw.status，于是「先 200 后 500」
// 会把指标记成 500，而客户端实际收到的是 200。
func TestResponseWriter_FirstWriteHeaderWins(t *testing.T) {
	rec := httptest.NewRecorder()
	rw := &responseWriter{ResponseWriter: rec, status: http.StatusOK}

	rw.WriteHeader(http.StatusOK)
	rw.WriteHeader(http.StatusInternalServerError) // 应被忽略

	assert.Equal(t, http.StatusOK, rw.status)
	assert.Equal(t, http.StatusOK, rec.Code)
}

// 回归用例：Write 隐式产生 200，之后的 WriteHeader 不应再改变已记录的状态码。
func TestResponseWriter_WriteImpliesOK(t *testing.T) {
	rec := httptest.NewRecorder()
	rw := &responseWriter{ResponseWriter: rec, status: http.StatusOK}

	n, err := rw.Write([]byte("body"))
	require.NoError(t, err)
	assert.Equal(t, 4, n)

	rw.WriteHeader(http.StatusTeapot) // 应被忽略

	assert.Equal(t, http.StatusOK, rw.status)
	assert.Equal(t, http.StatusOK, rec.Code)
}

// 既没 WriteHeader 也没 Write 时，状态码应保持构造时的默认值 200
// （与 net/http 的隐式 200 行为一致）。
func TestResponseWriter_DefaultStatusIsOK(t *testing.T) {
	rw := &responseWriter{ResponseWriter: httptest.NewRecorder(), status: http.StatusOK}

	assert.Equal(t, http.StatusOK, rw.status)
}

// 旧实现显式传 Buckets: prometheus.DefBuckets，新实现省略该字段。
// client_golang 在 Buckets 为 nil 时默认填 DefBuckets，本用例锁定这一等价性，
// 避免日后有人以为「省略 = 丢了分桶配置」。
func TestHistogramVecUsesDefBuckets(t *testing.T) {
	ms := NewMetricsService()
	ms.httpRequestDuration.WithLabelValues("GET", "/x").Observe(0.5)

	families, err := ms.registry.Gather()
	require.NoError(t, err)

	for _, mf := range families {
		if mf.GetName() != "aldux_http_request_duration_seconds" {
			continue
		}

		metrics := mf.GetMetric()
		require.Len(t, metrics, 1)

		buckets := metrics[0].GetHistogram().GetBucket()
		require.Len(t, buckets, len(prometheus.DefBuckets))
		for i, b := range buckets {
			assert.Equal(t, prometheus.DefBuckets[i], b.GetUpperBound())
		}
		return
	}

	t.Fatal("未找到 aldux_http_request_duration_seconds")
}
