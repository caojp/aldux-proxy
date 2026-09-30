package service

import (
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// MetricsService Prometheus监控服务
type MetricsService struct {
	registry *prometheus.Registry

	// HTTP请求指标
	httpRequestsTotal    *prometheus.CounterVec
	httpRequestDuration  *prometheus.HistogramVec
	httpRequestsInFlight prometheus.Gauge

	// 用户指标
	userTotal         prometheus.Gauge
	userOnline        prometheus.Gauge
	userLoginAttempts *prometheus.CounterVec

	// 节点指标
	nodeTotal       prometheus.Gauge
	nodeOnline      prometheus.Gauge
	nodeHeartbeats  *prometheus.CounterVec
	nodeConnections *prometheus.GaugeVec

	// 流量指标
	trafficUpload   *prometheus.CounterVec
	trafficDownload *prometheus.CounterVec

	// 认证指标
	authTokenRefresh *prometheus.CounterVec
	authTokenRevoked prometheus.Counter

	// 系统指标
	systemUptime prometheus.GaugeFunc
	startTime    time.Time
}

// NewMetricsService 创建监控服务
func NewMetricsService() *MetricsService {
	ms := &MetricsService{
		registry:  prometheus.NewRegistry(),
		startTime: time.Now(),
	}

	// 注册指标
	ms.registerMetrics()

	return ms
}

// registerMetrics 注册所有指标。
//
// Prometheus 的每个指标都必须「先构造、再注册到 registry」，两步永远成对出现。
// 旧实现为此把这两行写了 13 遍（147 行）；下面这组构造器把两步合成一步，
// 新增指标只需再加一行。指标名与 Help 文本与旧实现逐字一致。
func (ms *MetricsService) registerMetrics() {
	// ---- HTTP 请求 ----
	ms.httpRequestsTotal = ms.counterVec("aldux_http_requests_total",
		"Total number of HTTP requests", "method", "endpoint", "status")
	ms.httpRequestDuration = ms.histogramVec("aldux_http_request_duration_seconds",
		"HTTP request duration in seconds", "method", "endpoint")
	ms.httpRequestsInFlight = ms.gauge("aldux_http_requests_in_flight",
		"Number of HTTP requests currently being processed")

	// ---- 用户 ----
	ms.userTotal = ms.gauge("aldux_users_total", "Total number of registered users")
	ms.userOnline = ms.gauge("aldux_users_online", "Number of users currently online")
	ms.userLoginAttempts = ms.counterVec("aldux_login_attempts_total",
		"Total number of login attempts", "success")

	// ---- 节点 ----
	ms.nodeTotal = ms.gauge("aldux_nodes_total", "Total number of registered nodes")
	ms.nodeOnline = ms.gauge("aldux_nodes_online", "Number of nodes currently online")
	ms.nodeHeartbeats = ms.counterVec("aldux_node_heartbeats_total",
		"Total number of node heartbeats received", "node_id", "status")
	ms.nodeConnections = ms.gaugeVec("aldux_node_connections",
		"Number of active connections per node", "node_id")

	// ---- 流量 ----
	ms.trafficUpload = ms.counterVec("aldux_traffic_upload_bytes_total",
		"Total upload traffic in bytes", "username", "node_id")
	ms.trafficDownload = ms.counterVec("aldux_traffic_download_bytes_total",
		"Total download traffic in bytes", "username", "node_id")

	// ---- 认证 ----
	ms.authTokenRefresh = ms.counterVec("aldux_token_refresh_total",
		"Total number of token refreshes", "success")
	ms.authTokenRevoked = ms.counter("aldux_token_revoked_total",
		"Total number of revoked tokens")

	// ---- 系统 ----
	ms.systemUptime = ms.gaugeFunc("aldux_system_uptime_seconds",
		"System uptime in seconds",
		func() float64 { return time.Since(ms.startTime).Seconds() })
}

// 下面这组构造器把「构造指标 → 注册到 registry」合成一步。

func (ms *MetricsService) gauge(name, help string) prometheus.Gauge {
	m := prometheus.NewGauge(prometheus.GaugeOpts{Name: name, Help: help})
	ms.registry.MustRegister(m)
	return m
}

func (ms *MetricsService) counter(name, help string) prometheus.Counter {
	m := prometheus.NewCounter(prometheus.CounterOpts{Name: name, Help: help})
	ms.registry.MustRegister(m)
	return m
}

func (ms *MetricsService) counterVec(name, help string, labels ...string) *prometheus.CounterVec {
	m := prometheus.NewCounterVec(prometheus.CounterOpts{Name: name, Help: help}, labels)
	ms.registry.MustRegister(m)
	return m
}

func (ms *MetricsService) gaugeVec(name, help string, labels ...string) *prometheus.GaugeVec {
	m := prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: name, Help: help}, labels)
	ms.registry.MustRegister(m)
	return m
}

// histogramVec 使用默认分桶。
// 旧实现显式写了 Buckets: prometheus.DefBuckets，而 client_golang 在 Buckets 为 nil
// 时本来就默认填 DefBuckets，因此省略该字段与旧行为等价。
func (ms *MetricsService) histogramVec(name, help string, labels ...string) *prometheus.HistogramVec {
	m := prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: name, Help: help}, labels)
	ms.registry.MustRegister(m)
	return m
}

func (ms *MetricsService) gaugeFunc(name, help string, f func() float64) prometheus.GaugeFunc {
	m := prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: name, Help: help}, f)
	ms.registry.MustRegister(m)
	return m
}

// HTTPHandler 获取Prometheus HTTP处理器
func (ms *MetricsService) HTTPHandler() http.Handler {
	return promhttp.HandlerFor(ms.registry, promhttp.HandlerOpts{})
}

// InstrumentHandler 包装HTTP处理器以添加监控。
// endpoint 应传路由模式（而非原始路径），否则带 ID 的路径会造成标签基数爆炸。
func (ms *MetricsService) InstrumentHandler(endpoint string, handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ms.httpRequestsInFlight.Inc()
		defer ms.httpRequestsInFlight.Dec()

		// 使用自定义ResponseWriter来捕获状态码
		rw := &responseWriter{ResponseWriter: w, status: http.StatusOK}

		handler(rw, r)

		duration := time.Since(start).Seconds()
		ms.httpRequestDuration.WithLabelValues(r.Method, endpoint).Observe(duration)
		ms.httpRequestsTotal.WithLabelValues(r.Method, endpoint, http.StatusText(rw.status)).Inc()
	}
}

// responseWriter 自定义ResponseWriter以捕获状态码。
//
// 注意：本包装器不实现 http.Flusher / http.Hijacker。manager 目前没有任何
// 流式（SSE）或协议升级端点，因此无影响；若日后新增这类端点，需在此转发相应接口，
// 否则 handler 内部的 `w.(http.Flusher)` 类型断言会失败。
type responseWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (rw *responseWriter) WriteHeader(status int) {
	// 与 net/http 语义一致：只认第一次 WriteHeader。
	// 旧实现每次都覆盖 rw.status，于是「先 200 后 500」会把指标记成 500，
	// 而客户端实际收到的是 200。
	if rw.wroteHeader {
		return
	}
	rw.wroteHeader = true
	rw.status = status
	rw.ResponseWriter.WriteHeader(status)
}

// Write 隐式产生 200，与 net/http 一致：此后调用 WriteHeader 不再生效。
func (rw *responseWriter) Write(b []byte) (int, error) {
	if !rw.wroteHeader {
		rw.wroteHeader = true
		rw.status = http.StatusOK
	}
	return rw.ResponseWriter.Write(b)
}

// boolLabel 把布尔值转成指标标签值。
// 旧实现在 RecordLoginAttempt 与 RecordTokenRefresh 里各写了一遍相同的 if。
func boolLabel(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

// RecordLoginAttempt 记录登录尝试
func (ms *MetricsService) RecordLoginAttempt(success bool) {
	ms.userLoginAttempts.WithLabelValues(boolLabel(success)).Inc()
}

// SetUserTotal 设置总用户数
func (ms *MetricsService) SetUserTotal(count int64) {
	ms.userTotal.Set(float64(count))
}

// SetUserOnline 设置在线用户数
func (ms *MetricsService) SetUserOnline(count int64) {
	ms.userOnline.Set(float64(count))
}

// SetNodeTotal 设置总节点数
func (ms *MetricsService) SetNodeTotal(count int64) {
	ms.nodeTotal.Set(float64(count))
}

// SetNodeOnline 设置在线节点数
func (ms *MetricsService) SetNodeOnline(count int64) {
	ms.nodeOnline.Set(float64(count))
}

// RecordNodeHeartbeat 记录节点心跳
func (ms *MetricsService) RecordNodeHeartbeat(nodeID string, status string) {
	ms.nodeHeartbeats.WithLabelValues(nodeID, status).Inc()
}

// SetNodeConnections 设置节点连接数
func (ms *MetricsService) SetNodeConnections(nodeID string, count int64) {
	ms.nodeConnections.WithLabelValues(nodeID).Set(float64(count))
}

// RecordTraffic 记录流量
func (ms *MetricsService) RecordTraffic(username, nodeID string, uploadBytes, downloadBytes int64) {
	ms.trafficUpload.WithLabelValues(username, nodeID).Add(float64(uploadBytes))
	ms.trafficDownload.WithLabelValues(username, nodeID).Add(float64(downloadBytes))
}

// RecordTokenRefresh 记录Token刷新
func (ms *MetricsService) RecordTokenRefresh(success bool) {
	ms.authTokenRefresh.WithLabelValues(boolLabel(success)).Inc()
}

// RecordTokenRevoked 记录Token撤销
func (ms *MetricsService) RecordTokenRevoked() {
	ms.authTokenRevoked.Inc()
}
