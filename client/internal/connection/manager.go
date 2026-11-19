package connection

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"aldux-proxy/pkg/security"

	"github.com/gorilla/websocket"
)

// ConnectionManager 连接管理器
type ConnectionManager struct {
	token         string
	currentNode   *NodeInfo
	conn          *websocket.Conn
	mu            sync.RWMutex
	tlsSkipVerify bool
	caCertFile    string

	// 证书钉扎（certpin 接入，2026-10-18）：requirePin 且配置指纹时校验服务器证书指纹
	pinFingerprints []string
	requirePin      bool

	isConnected bool

	totalUpload   int64
	totalDownload int64

	connectTime time.Time
}

// NodeInfo 节点信息
type NodeInfo struct {
	ID       string
	Name     string
	Address  string
	Port     int
	Location string
	WSPath   string
}

// NewConnectionManager 创建连接管理器
// pinFingerprints: 允许的服务器证书 SHA256 指纹（空则不校验）；requirePin: 强制启用指纹校验。
func NewConnectionManager(token string, tlsSkipVerify bool, caCertFile string, pinFingerprints []string, requirePin bool) *ConnectionManager {
	return &ConnectionManager{
		token:           token,
		tlsSkipVerify:   tlsSkipVerify,
		caCertFile:      caCertFile,
		pinFingerprints: pinFingerprints,
		requirePin:      requirePin,
	}
}

// createTLSConfig 创建TLS配置
func (cm *ConnectionManager) createTLSConfig() (*tls.Config, error) {
	tlsConfig := &tls.Config{
		InsecureSkipVerify: cm.tlsSkipVerify,
		MinVersion:         tls.VersionTLS12,
		CipherSuites: []uint16{
			tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
			tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
			tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305,
			tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305,
		},
	}

	// 如果提供了 CA 证书，加载它
	if cm.caCertFile != "" {
		caCert, err := os.ReadFile(cm.caCertFile)
		if err != nil {
			return nil, fmt.Errorf("failed to read CA certificate: %w", err)
		}

		caCertPool := x509.NewCertPool()
		if !caCertPool.AppendCertsFromPEM(caCert) {
			return nil, fmt.Errorf("failed to parse CA certificate")
		}

		tlsConfig.RootCAs = caCertPool
	}

	// 证书钉扎：requirePin 且配置指纹时强制校验服务器证书指纹（certpin 接入）
	if cm.requirePin {
		if len(cm.pinFingerprints) == 0 {
			return nil, fmt.Errorf("certificate pinning enabled (require_pin=true) but no pin_cert_fingerprints configured")
		}
		verifier := security.NewCertificatePinVerifier(cm.pinFingerprints, true)
		tlsConfig.VerifyPeerCertificate = func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			if len(rawCerts) == 0 {
				return fmt.Errorf("certificate pinning: empty certificate chain")
			}
			chain := make([]*x509.Certificate, 0, len(rawCerts))
			for _, raw := range rawCerts {
				cert, err := x509.ParseCertificate(raw)
				if err != nil {
					return fmt.Errorf("certificate pinning: failed to parse certificate: %w", err)
				}
				chain = append(chain, cert)
			}
			if err := verifier.VerifyCertificate(chain); err != nil {
				return fmt.Errorf("certificate pinning failed: %w", err)
			}
			return nil
		}
	}

	return tlsConfig, nil
}

// Connect 连接到节点
func (cm *ConnectionManager) Connect(node *NodeInfo) error {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	if cm.isConnected {
		cm.conn.Close()
		cm.isConnected = false
	}

	cm.currentNode = node

	// 构建WebSocket URL
	scheme := "wss"
	if node.Port == 80 || node.Port == 8080 {
		scheme = "ws"
	}

	// 处理地址格式
	address := node.Address
	if host, _, err := net.SplitHostPort(address); err == nil {
		address = host
	}

	wsPath := node.WSPath
	if wsPath == "" {
		wsPath = "/ws"
	}

	wsURL := fmt.Sprintf("%s://%s:%d%s?token=%s",
		scheme,
		address,
		node.Port,
		wsPath,
		cm.token,
	)

	fmt.Printf("Connecting to %s...\n", wsURL)

	// 创建TLS配置
	tlsConfig, err := cm.createTLSConfig()
	if err != nil {
		return fmt.Errorf("failed to create TLS config: %w", err)
	}

	// 创建WebSocket dialer
	dialer := websocket.Dialer{
		HandshakeTimeout: 30 * time.Second,
		TLSClientConfig:  tlsConfig,
	}

	// 自定义HTTP头
	headers := http.Header{}
	headers.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")

	conn, resp, err := dialer.Dial(wsURL, headers)
	if err != nil {
		// gorilla/websocket 在握手失败时会把 HTTP 响应返回给我们，
		// 但旧代码直接丢弃了（_），只留下 "bad handshake" 这种毫无信息量的错误。
		// 这里把响应体读出来拼进错误消息，方便排查 401/403/500 等。
		detail := ""
		if resp != nil {
			body := make([]byte, 512)
			n, _ := resp.Body.Read(body)
			resp.Body.Close()
			if n > 0 {
				detail = fmt.Sprintf(" (HTTP %d: %s)", resp.StatusCode, strings.TrimSpace(string(body[:n])))
			} else {
				detail = fmt.Sprintf(" (HTTP %d: empty body)", resp.StatusCode)
			}
		}
		return fmt.Errorf("failed to connect to node: %w%s", err, detail)
	}

	cm.conn = conn
	cm.isConnected = true
	cm.connectTime = time.Now()

	// 设置 pong 处理器：收到服务端 pong 后刷新读截止时间。
	//
	// 超时从 45s 放宽到 120s：服务端每 20s 发一次 ping，移动网络（4G/5G 切换、
	// 运营商 NAT 挂起）下客户端可能几十秒发不出 pong，45s 会把仍然可用的链路
	// 直接判死。真正的死连接由桌面端健康探测（连续 40s 失败）兜底。
	cm.conn.SetPongHandler(func(string) error {
		cm.conn.SetReadDeadline(time.Now().Add(120 * time.Second))
		return nil
	})
	// 初始读截止时间：防止握手后服务端无响应的空占位
	cm.conn.SetReadDeadline(time.Now().Add(120 * time.Second))

	fmt.Printf("Connected to node: %s (%s)\n", node.Name, node.Location)

	return nil
}

// Disconnect 断开连接
func (cm *ConnectionManager) Disconnect() {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	if cm.conn != nil {
		cm.conn.Close()
		cm.conn = nil
	}
	cm.isConnected = false
}

// IsConnected 检查是否已连接
func (cm *ConnectionManager) IsConnected() bool {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	return cm.isConnected
}

// GetConnection 获取WebSocket连接
func (cm *ConnectionManager) GetConnection() *websocket.Conn {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	return cm.conn
}

// GetCurrentNode 获取当前节点
func (cm *ConnectionManager) GetCurrentNode() *NodeInfo {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	return cm.currentNode
}

// UpdateTraffic 更新流量统计
func (cm *ConnectionManager) UpdateTraffic(upload, download int64) {
	atomic.AddInt64(&cm.totalUpload, upload)
	atomic.AddInt64(&cm.totalDownload, download)
}

// GetTraffic 获取流量统计
func (cm *ConnectionManager) GetTraffic() (int64, int64) {
	return atomic.LoadInt64(&cm.totalUpload), atomic.LoadInt64(&cm.totalDownload)
}

// GetConnectTime 获取连接时间
func (cm *ConnectionManager) GetConnectTime() time.Time {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	return cm.connectTime
}

// GetDuration 获取连接时长
func (cm *ConnectionManager) GetDuration() time.Duration {
	if !cm.IsConnected() {
		return 0
	}
	return time.Since(cm.GetConnectTime())
}

// SendMessage 发送消息
func (cm *ConnectionManager) SendMessage(messageType int, data []byte) error {
	cm.mu.RLock()
	conn := cm.conn
	cm.mu.RUnlock()

	if conn == nil {
		return fmt.Errorf("not connected")
	}

	return conn.WriteMessage(messageType, data)
}

// ReadMessage 读取消息
func (cm *ConnectionManager) ReadMessage() (int, []byte, error) {
	cm.mu.RLock()
	conn := cm.conn
	cm.mu.RUnlock()

	if conn == nil {
		return 0, nil, fmt.Errorf("not connected")
	}

	return conn.ReadMessage()
}

// SetPingHandler 设置ping处理器
func (cm *ConnectionManager) SetPingHandler(handler func(string) error) {
	cm.mu.RLock()
	conn := cm.conn
	cm.mu.RUnlock()

	if conn != nil {
		conn.SetPingHandler(handler)
	}
}

// SetPongHandler 设置pong处理器
func (cm *ConnectionManager) SetPongHandler(handler func(string) error) {
	cm.mu.RLock()
	conn := cm.conn
	cm.mu.RUnlock()

	if conn != nil {
		conn.SetPongHandler(handler)
	}
}

// SetCloseHandler 设置关闭处理器
func (cm *ConnectionManager) SetCloseHandler(handler func(code int, text string) error) {
	cm.mu.RLock()
	conn := cm.conn
	cm.mu.RUnlock()

	if conn != nil {
		conn.SetCloseHandler(handler)
	}
}
