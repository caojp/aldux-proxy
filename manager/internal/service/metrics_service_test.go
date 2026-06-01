package service

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
)

func TestNewMetricsService(t *testing.T) {
	ms := NewMetricsService()
	assert.NotNil(t, ms)
	assert.NotNil(t, ms.registry)
	assert.NotZero(t, ms.startTime)
}

func TestMetricsService_HTTPHandler(t *testing.T) {
	ms := NewMetricsService()
	handler := ms.HTTPHandler()
	assert.NotNil(t, handler)

	req := httptest.NewRequest("GET", "/metrics", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "aldux_system_uptime_seconds")
}

func TestMetricsService_RecordLoginAttempt(t *testing.T) {
	ms := NewMetricsService()

	ms.RecordLoginAttempt(true)
	ms.RecordLoginAttempt(false)
	ms.RecordLoginAttempt(true)

	count := testutil.ToFloat64(ms.userLoginAttempts.WithLabelValues("true"))
	assert.Equal(t, 2.0, count)

	countFalse := testutil.ToFloat64(ms.userLoginAttempts.WithLabelValues("false"))
	assert.Equal(t, 1.0, countFalse)
}

func TestMetricsService_SetUserTotal(t *testing.T) {
	ms := NewMetricsService()

	ms.SetUserTotal(100)
	count := testutil.ToFloat64(ms.userTotal)
	assert.Equal(t, 100.0, count)

	ms.SetUserTotal(150)
	count = testutil.ToFloat64(ms.userTotal)
	assert.Equal(t, 150.0, count)
}

func TestMetricsService_SetUserOnline(t *testing.T) {
	ms := NewMetricsService()

	ms.SetUserOnline(25)
	count := testutil.ToFloat64(ms.userOnline)
	assert.Equal(t, 25.0, count)

	ms.SetUserOnline(30)
	count = testutil.ToFloat64(ms.userOnline)
	assert.Equal(t, 30.0, count)
}

func TestMetricsService_SetNodeTotal(t *testing.T) {
	ms := NewMetricsService()

	ms.SetNodeTotal(10)
	count := testutil.ToFloat64(ms.nodeTotal)
	assert.Equal(t, 10.0, count)
}

func TestMetricsService_SetNodeOnline(t *testing.T) {
	ms := NewMetricsService()

	ms.SetNodeOnline(8)
	count := testutil.ToFloat64(ms.nodeOnline)
	assert.Equal(t, 8.0, count)
}

func TestMetricsService_RecordNodeHeartbeat(t *testing.T) {
	ms := NewMetricsService()

	ms.RecordNodeHeartbeat("node-001", "success")
	ms.RecordNodeHeartbeat("node-001", "success")
	ms.RecordNodeHeartbeat("node-002", "success")
	ms.RecordNodeHeartbeat("node-001", "timeout")

	count := testutil.ToFloat64(ms.nodeHeartbeats.WithLabelValues("node-001", "success"))
	assert.Equal(t, 2.0, count)

	count2 := testutil.ToFloat64(ms.nodeHeartbeats.WithLabelValues("node-002", "success"))
	assert.Equal(t, 1.0, count2)

	count3 := testutil.ToFloat64(ms.nodeHeartbeats.WithLabelValues("node-001", "timeout"))
	assert.Equal(t, 1.0, count3)
}

func TestMetricsService_SetNodeConnections(t *testing.T) {
	ms := NewMetricsService()

	ms.SetNodeConnections("node-001", 50)
	ms.SetNodeConnections("node-002", 75)

	count := testutil.ToFloat64(ms.nodeConnections.WithLabelValues("node-001"))
	assert.Equal(t, 50.0, count)

	count2 := testutil.ToFloat64(ms.nodeConnections.WithLabelValues("node-002"))
	assert.Equal(t, 75.0, count2)
}

func TestMetricsService_RecordTraffic(t *testing.T) {
	ms := NewMetricsService()

	ms.RecordTraffic("user1", "node-001", 1024, 2048)
	ms.RecordTraffic("user1", "node-001", 512, 1024)
	ms.RecordTraffic("user2", "node-001", 2048, 4096)

	upload := testutil.ToFloat64(ms.trafficUpload.WithLabelValues("user1", "node-001"))
	assert.Equal(t, 1536.0, upload)

	download := testutil.ToFloat64(ms.trafficDownload.WithLabelValues("user1", "node-001"))
	assert.Equal(t, 3072.0, download)

	upload2 := testutil.ToFloat64(ms.trafficUpload.WithLabelValues("user2", "node-001"))
	assert.Equal(t, 2048.0, upload2)
}

func TestMetricsService_RecordTokenRefresh(t *testing.T) {
	ms := NewMetricsService()

	ms.RecordTokenRefresh(true)
	ms.RecordTokenRefresh(true)
	ms.RecordTokenRefresh(false)

	count := testutil.ToFloat64(ms.authTokenRefresh.WithLabelValues("true"))
	assert.Equal(t, 2.0, count)

	countFalse := testutil.ToFloat64(ms.authTokenRefresh.WithLabelValues("false"))
	assert.Equal(t, 1.0, countFalse)
}

func TestMetricsService_RecordTokenRevoked(t *testing.T) {
	ms := NewMetricsService()

	ms.RecordTokenRevoked()
	ms.RecordTokenRevoked()

	count := testutil.ToFloat64(ms.authTokenRevoked)
	assert.Equal(t, 2.0, count)
}

func TestMetricsService_InstrumentHandler(t *testing.T) {
	ms := NewMetricsService()

	testHandler := func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	}

	instrumented := ms.InstrumentHandler("/api/test", testHandler)

	req := httptest.NewRequest("GET", "/api/test", nil)
	w := httptest.NewRecorder()

	instrumented(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "OK", w.Body.String())

	count := testutil.ToFloat64(ms.httpRequestsTotal.WithLabelValues("GET", "/api/test", "OK"))
	assert.Equal(t, 1.0, count)
}

func TestMetricsService_InstrumentHandler_Error(t *testing.T) {
	ms := NewMetricsService()

	testHandler := func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("Error"))
	}

	instrumented := ms.InstrumentHandler("/api/error", testHandler)

	req := httptest.NewRequest("POST", "/api/error", nil)
	w := httptest.NewRecorder()

	instrumented(w, req)

	assert.Equal(t, http.StatusInternalServerError, w.Code)

	count := testutil.ToFloat64(ms.httpRequestsTotal.WithLabelValues("POST", "/api/error", "Internal Server Error"))
	assert.Equal(t, 1.0, count)
}

func TestMetricsService_InstrumentHandler_InFlight(t *testing.T) {
	ms := NewMetricsService()

	wait := make(chan struct{})
	testHandler := func(w http.ResponseWriter, r *http.Request) {
		<-wait
		w.WriteHeader(http.StatusOK)
	}

	instrumented := ms.InstrumentHandler("/api/wait", testHandler)

	req := httptest.NewRequest("GET", "/api/wait", nil)
	w := httptest.NewRecorder()

	done := make(chan struct{})
	go func() {
		instrumented(w, req)
		close(done)
	}()

	time.Sleep(10 * time.Millisecond)
	inFlight := testutil.ToFloat64(ms.httpRequestsInFlight)
	assert.Equal(t, 1.0, inFlight)

	close(wait)
	<-done

	inFlight = testutil.ToFloat64(ms.httpRequestsInFlight)
	assert.Equal(t, 0.0, inFlight)
}

func TestMetricsService_SystemUptime(t *testing.T) {
	ms := NewMetricsService()

	time.Sleep(50 * time.Millisecond)

	uptime := testutil.ToFloat64(ms.systemUptime)
	assert.Greater(t, uptime, 0.0)
	assert.GreaterOrEqual(t, uptime, 0.05)
}

func TestResponseWriter_WriteHeader(t *testing.T) {
	rec := httptest.NewRecorder()
	rw := &responseWriter{ResponseWriter: rec, status: http.StatusOK}

	rw.WriteHeader(http.StatusNotFound)
	assert.Equal(t, http.StatusNotFound, rw.status)
	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestMetricsService_MetricsRegistration(t *testing.T) {
	ms := NewMetricsService()

	ms.SetUserTotal(1)
	ms.SetUserOnline(1)
	ms.SetNodeTotal(1)
	ms.SetNodeOnline(1)
	ms.RecordLoginAttempt(true)
	ms.RecordNodeHeartbeat("node-001", "success")
	ms.SetNodeConnections("node-001", 1)
	ms.RecordTraffic("user1", "node-001", 1, 1)
	ms.RecordTokenRefresh(true)
	ms.RecordTokenRevoked()

	testHandler := func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}
	instrumented := ms.InstrumentHandler("/api/test", testHandler)
	req := httptest.NewRequest("GET", "/api/test", nil)
	w := httptest.NewRecorder()
	instrumented(w, req)

	metricFamilies, err := ms.registry.Gather()
	assert.NoError(t, err)

	expectedMetrics := []string{
		"aldux_http_requests_total",
		"aldux_http_request_duration_seconds",
		"aldux_http_requests_in_flight",
		"aldux_users_total",
		"aldux_users_online",
		"aldux_login_attempts_total",
		"aldux_nodes_total",
		"aldux_nodes_online",
		"aldux_node_heartbeats_total",
		"aldux_node_connections",
		"aldux_traffic_upload_bytes_total",
		"aldux_traffic_download_bytes_total",
		"aldux_token_refresh_total",
		"aldux_token_revoked_total",
		"aldux_system_uptime_seconds",
	}

	foundMetrics := make(map[string]bool)
	for _, mf := range metricFamilies {
		foundMetrics[*mf.Name] = true
	}

	for _, expected := range expectedMetrics {
		assert.True(t, foundMetrics[expected], "Expected metric %s not found", expected)
	}
}

func TestMetricsService_MultipleOperations(t *testing.T) {
	ms := NewMetricsService()

	ms.SetUserTotal(100)
	ms.SetUserOnline(25)
	ms.SetNodeTotal(10)
	ms.SetNodeOnline(8)
	ms.RecordLoginAttempt(true)
	ms.RecordLoginAttempt(false)
	ms.RecordNodeHeartbeat("node-001", "success")
	ms.RecordTraffic("user1", "node-001", 1000, 2000)
	ms.RecordTokenRefresh(true)
	ms.RecordTokenRevoked()

	userTotal := testutil.ToFloat64(ms.userTotal)
	assert.Equal(t, 100.0, userTotal)

	userOnline := testutil.ToFloat64(ms.userOnline)
	assert.Equal(t, 25.0, userOnline)

	nodeTotal := testutil.ToFloat64(ms.nodeTotal)
	assert.Equal(t, 10.0, nodeTotal)

	nodeOnline := testutil.ToFloat64(ms.nodeOnline)
	assert.Equal(t, 8.0, nodeOnline)

	loginSuccess := testutil.ToFloat64(ms.userLoginAttempts.WithLabelValues("true"))
	assert.Equal(t, 1.0, loginSuccess)
}

func TestMetricsService_UniqueMetrics(t *testing.T) {
	ms := NewMetricsService()

	for i := 0; i < 100; i++ {
		ms.RecordLoginAttempt(true)
	}

	count := testutil.ToFloat64(ms.userLoginAttempts.WithLabelValues("true"))
	assert.Equal(t, 100.0, count)
}

func TestMetricsService_ConcurrentAccess(t *testing.T) {
	ms := NewMetricsService()
	done := make(chan bool)

	for i := 0; i < 10; i++ {
		go func() {
			for j := 0; j < 100; j++ {
				ms.RecordLoginAttempt(true)
			}
			done <- true
		}()
	}

	for i := 0; i < 10; i++ {
		<-done
	}

	count := testutil.ToFloat64(ms.userLoginAttempts.WithLabelValues("true"))
	assert.Equal(t, 1000.0, count)
}
