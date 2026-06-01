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
	httpRequestsTotal   *prometheus.CounterVec
	httpRequestDuration *prometheus.HistogramVec
	httpRequestsInFlight prometheus.Gauge

	// 用户指标
	userTotal         prometheus.Gauge
	userOnline        prometheus.Gauge
	userLoginAttempts *prometheus.CounterVec

	// 节点指标
	nodeTotal         prometheus.Gauge
	nodeOnline        prometheus.Gauge
	nodeHeartbeats    *prometheus.CounterVec
	nodeConnections   *prometheus.GaugeVec

	// 流量指标
	trafficUpload     *prometheus.CounterVec
	trafficDownload   *prometheus.CounterVec

	// 认证指标
	authTokenRefresh  *prometheus.CounterVec
	authTokenRevoked  prometheus.Counter

	// 系统指标
	systemUptime      prometheus.GaugeFunc
	startTime         time.Time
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

// registerMetrics 注册所有指标
func (ms *MetricsService) registerMetrics() {
	// HTTP请求计数器
	ms.httpRequestsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "aldux_http_requests_total",
			Help: "Total number of HTTP requests",
		},
		[]string{"method", "endpoint", "status"},
	)
	ms.registry.MustRegister(ms.httpRequestsTotal)

	// HTTP请求延迟
	ms.httpRequestDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "aldux_http_request_duration_seconds",
			Help:    "HTTP request duration in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "endpoint"},
	)
	ms.registry.MustRegister(ms.httpRequestDuration)

	// 进行中的HTTP请求
	ms.httpRequestsInFlight = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "aldux_http_requests_in_flight",
			Help: "Number of HTTP requests currently being processed",
		},
	)
	ms.registry.MustRegister(ms.httpRequestsInFlight)

	// 总用户数
	ms.userTotal = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "aldux_users_total",
			Help: "Total number of registered users",
		},
	)
	ms.registry.MustRegister(ms.userTotal)

	// 在线用户数
	ms.userOnline = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "aldux_users_online",
			Help: "Number of users currently online",
		},
	)
	ms.registry.MustRegister(ms.userOnline)

	// 登录尝试
	ms.userLoginAttempts = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "aldux_login_attempts_total",
			Help: "Total number of login attempts",
		},
		[]string{"success"},
	)
	ms.registry.MustRegister(ms.userLoginAttempts)

	// 总节点数
	ms.nodeTotal = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "aldux_nodes_total",
			Help: "Total number of registered nodes",
		},
	)
	ms.registry.MustRegister(ms.nodeTotal)

	// 在线节点数
	ms.nodeOnline = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "aldux_nodes_online",
			Help: "Number of nodes currently online",
		},
	)
	ms.registry.MustRegister(ms.nodeOnline)

	// 节点心跳
	ms.nodeHeartbeats = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "aldux_node_heartbeats_total",
			Help: "Total number of node heartbeats received",
		},
		[]string{"node_id", "status"},
	)
	ms.registry.MustRegister(ms.nodeHeartbeats)

	// 节点连接数
	ms.nodeConnections = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "aldux_node_connections",
			Help: "Number of active connections per node",
		},
		[]string{"node_id"},
	)
	ms.registry.MustRegister(ms.nodeConnections)

	// 上传流量
	ms.trafficUpload = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "aldux_traffic_upload_bytes_total",
			Help: "Total upload traffic in bytes",
		},
		[]string{"username", "node_id"},
	)
	ms.registry.MustRegister(ms.trafficUpload)

	// 下载流量
	ms.trafficDownload = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "aldux_traffic_download_bytes_total",
			Help: "Total download traffic in bytes",
		},
		[]string{"username", "node_id"},
	)
	ms.registry.MustRegister(ms.trafficDownload)

	// Token刷新
	ms.authTokenRefresh = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "aldux_token_refresh_total",
			Help: "Total number of token refreshes",
		},
		[]string{"success"},
	)
	ms.registry.MustRegister(ms.authTokenRefresh)

	// Token撤销
	ms.authTokenRevoked = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "aldux_token_revoked_total",
			Help: "Total number of revoked tokens",
		},
	)
	ms.registry.MustRegister(ms.authTokenRevoked)

	// 系统运行时间
	ms.systemUptime = prometheus.NewGaugeFunc(
		prometheus.GaugeOpts{
			Name: "aldux_system_uptime_seconds",
			Help: "System uptime in seconds",
		},
		func() float64 {
			return time.Since(ms.startTime).Seconds()
		},
	)
	ms.registry.MustRegister(ms.systemUptime)
}

// HTTPHandler 获取Prometheus HTTP处理器
func (ms *MetricsService) HTTPHandler() http.Handler {
	return promhttp.HandlerFor(ms.registry, promhttp.HandlerOpts{})
}

// InstrumentHandler 包装HTTP处理器以添加监控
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

// responseWriter 自定义ResponseWriter以捕获状态码
type responseWriter struct {
	http.ResponseWriter
	status int
}

func (rw *responseWriter) WriteHeader(status int) {
	rw.status = status
	rw.ResponseWriter.WriteHeader(status)
}

// RecordLoginAttempt 记录登录尝试
func (ms *MetricsService) RecordLoginAttempt(success bool) {
	status := "false"
	if success {
		status = "true"
	}
	ms.userLoginAttempts.WithLabelValues(status).Inc()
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
	status := "false"
	if success {
		status = "true"
	}
	ms.authTokenRefresh.WithLabelValues(status).Inc()
}

// RecordTokenRevoked 记录Token撤销
func (ms *MetricsService) RecordTokenRevoked() {
	ms.authTokenRevoked.Inc()
}
