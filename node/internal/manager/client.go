package manager

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"math"
	"net"
	"os"
	"strconv"
	"sync"
	"time"

	"aldux-proxy/node/internal/config"
	"aldux-proxy/pkg/proto"

	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/metadata"
)

// 连接、重试与调用超时参数，集中声明。
const (
	dialTimeout = 20 * time.Second

	// 调用超时：轻量查询用 short，可能涉及写库的动作用 long
	callTimeoutShort = 5 * time.Second
	callTimeoutLong  = 10 * time.Second

	// 建立连接的重试策略（指数退避，上限 30s）
	connectMaxRetries = 5
	connectBaseDelay  = 2 * time.Second
	connectMaxDelay   = 30 * time.Second
)

var (
	errNodeClientNotConnected = errors.New("node client is not connected")
	errAuthClientNotConnected = errors.New("auth client is not connected")
)

// ManagerClient Manager客户端
type ManagerClient struct {
	config     *config.Config
	conn       *grpc.ClientConn
	nodeClient proto.NodeServiceClient
	authClient proto.AuthServiceClient

	nodeSecret string
	mu         sync.RWMutex

	lastConfig *proto.Config
}

// NewManagerClient 创建Manager客户端
func NewManagerClient(cfg *config.Config) *ManagerClient {
	return &ManagerClient{
		config: cfg,
	}
}

// Connect 连接到Manager
func (c *ManagerClient) Connect() error {
	conn, err := c.connectWithRetry(c.config.ManagerAddress, connectMaxRetries, connectBaseDelay)
	if err != nil {
		return fmt.Errorf("failed to connect to manager: %w", err)
	}

	c.conn = conn
	c.nodeClient = proto.NewNodeServiceClient(conn)
	c.authClient = proto.NewAuthServiceClient(conn)

	return nil
}

// connectWithRetry 带重试的连接
func (c *ManagerClient) connectWithRetry(address string, maxRetries int, baseDelay time.Duration) (*grpc.ClientConn, error) {
	var lastErr error

	for i := 0; i < maxRetries; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), dialTimeout)
		conn, err := c.dialWithTLS(ctx, address)
		cancel()

		if err == nil {
			return conn, nil
		}
		lastErr = err

		time.Sleep(exponentialBackoff(i, baseDelay, connectMaxDelay))
	}

	return nil, lastErr
}

// exponentialBackoff 返回第 attempt 次重试前的等待时长：base * 2^attempt，上限 max。
func exponentialBackoff(attempt int, base, max time.Duration) time.Duration {
	delay := time.Duration(math.Pow(2, float64(attempt))) * base
	if delay > max {
		return max
	}
	return delay
}

// dialWithTLS 创建带TLS支持的gRPC连接
func (c *ManagerClient) dialWithTLS(ctx context.Context, address string) (*grpc.ClientConn, error) {
	creds, err := c.transportCredentials()
	if err != nil {
		return nil, err
	}

	return grpc.DialContext(ctx, address,
		grpc.WithTransportCredentials(creds),
		grpc.WithConnectParams(grpc.ConnectParams{
			Backoff: backoff.Config{
				BaseDelay:  1 * time.Second,
				Multiplier: 1.6,
				MaxDelay:   120 * time.Second,
			},
			MinConnectTimeout: 20 * time.Second,
		}),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{
			Time:                30 * time.Second,
			Timeout:             10 * time.Second,
			PermitWithoutStream: true,
		}),
		grpc.WithBlock(),
	)
}

// transportCredentials 依据配置构造传输凭据：配置了证书、CA 或显式跳过校验时启用 TLS，
// 否则退化为明文连接（仅用于开发）。
//
// 注意 CAFile 也必须参与判断：只配 ca_file（不带 cert_file、也不跳过校验）时，
// 旧条件会走到明文分支，把用户明确配置的 CA 静默丢弃。
func (c *ManagerClient) transportCredentials() (credentials.TransportCredentials, error) {
	if c.config.GRPC.CertFile == "" && c.config.GRPC.CAFile == "" && !c.config.GRPC.SkipVerify {
		return insecure.NewCredentials(), nil
	}

	tlsConfig := &tls.Config{
		InsecureSkipVerify: c.config.GRPC.SkipVerify,
		MinVersion:         tls.VersionTLS12,
	}

	// 如果提供了CA证书，加载它
	if c.config.GRPC.CAFile != "" {
		caCert, err := os.ReadFile(c.config.GRPC.CAFile)
		if err != nil {
			return nil, fmt.Errorf("failed to read CA certificate: %w", err)
		}

		caCertPool := x509.NewCertPool()
		if !caCertPool.AppendCertsFromPEM(caCert) {
			return nil, errors.New("failed to parse CA certificate")
		}

		tlsConfig.RootCAs = caCertPool
	}

	// 如果提供了客户端证书
	if c.config.GRPC.CertFile != "" && c.config.GRPC.KeyFile != "" {
		cert, err := tls.LoadX509KeyPair(c.config.GRPC.CertFile, c.config.GRPC.KeyFile)
		if err != nil {
			return nil, fmt.Errorf("failed to load client certificate: %w", err)
		}
		tlsConfig.Certificates = []tls.Certificate{cert}
	}

	return credentials.NewTLS(tlsConfig), nil
}

// Close 关闭连接。可重复调用，关闭后各 RPC 方法会返回未连接错误。
func (c *ManagerClient) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.conn == nil {
		return
	}

	c.conn.Close()
	c.conn = nil
	c.nodeClient = nil
	c.authClient = nil
}

// ensureNodeClient 确认 NodeService 客户端可用
func (c *ManagerClient) ensureNodeClient() error {
	if c.nodeClient == nil {
		return errNodeClientNotConnected
	}
	return nil
}

// ensureAuthClient 确认 AuthService 客户端可用
func (c *ManagerClient) ensureAuthClient() error {
	if c.authClient == nil {
		return errAuthClientNotConnected
	}
	return nil
}

// callContext 返回带节点认证元数据与超时的 context，以及配套的 cancel。
func (c *ManagerClient) callContext(timeout time.Duration) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	return c.getContext(ctx), cancel
}

// getContext 获取带认证的context
func (c *ManagerClient) getContext(ctx context.Context) context.Context {
	c.mu.RLock()
	secret := c.nodeSecret
	c.mu.RUnlock()

	return metadata.NewOutgoingContext(ctx, metadata.Pairs(
		"node-id", c.config.NodeID,
		"node-secret", secret,
	))
}

// Register 注册节点
func (c *ManagerClient) Register() (*proto.Config, error) {
	if err := c.ensureNodeClient(); err != nil {
		return nil, err
	}

	ctx, cancel := c.callContext(callTimeoutLong)
	defer cancel()

	address := c.config.PublicAddress
	if address == "" {
		address = c.config.ListenAddress
	}

	// 从 ListenAddress 中解析实际监听端口，而不是硬编码 8443。
	// 节点可以配置任意监听端口（如 :8443、:443、:8080），写死 8443 会导致
	// manager 把错误的端口写进 DB，客户端连接时端口不匹配。
	listenPort := 8443
	if _, port, err := net.SplitHostPort(c.config.ListenAddress); err == nil && port != "" {
		if p, err := strconv.Atoi(port); err == nil {
			listenPort = p
		}
	}

	resp, err := c.nodeClient.Register(ctx, &proto.RegisterRequest{
		NodeId:         c.config.NodeID,
		NodeName:       c.config.NodeName,
		Address:        address,
		Port:           int32(listenPort),
		Location:       c.config.Location,
		MaxConnections: c.config.MaxConnections,
		MaxBandwidth:   c.config.MaxBandwidth,
	})
	if err != nil {
		return nil, fmt.Errorf("registration failed: %w", err)
	}

	if !resp.Success {
		return nil, fmt.Errorf("registration rejected: %s", resp.Message)
	}

	// 保存 manager 下发的节点密钥，后续所有 gRPC 调用都需要它做认证。
	// 旧代码漏了这一步，导致 Register 之后的 Heartbeat / VerifyToken / ReportTraffic
	// 全部因为 node-secret 为空而被 manager 拒绝（"invalid node credentials"）。
	c.mu.Lock()
	c.nodeSecret = resp.NodeSecret
	c.mu.Unlock()

	c.applyServerConfig(resp.Config)

	return resp.Config, nil
}

// applyServerConfig 把 Manager 下发的动态配置写入本地配置，并记录最近一次下发的配置。
func (c *ManagerClient) applyServerConfig(cfg *proto.Config) {
	c.lastConfig = cfg

	c.config.HeartbeatInterval = cfg.HeartbeatInterval
	c.config.TrafficReportInterval = cfg.TrafficReportInterval
	c.config.LogReportInterval = cfg.LogReportInterval
	c.config.MaxConnectionsPerUser = cfg.MaxConnectionsPerUser
	c.config.SessionTimeout = cfg.SessionTimeout
	c.config.EnableEncryption = cfg.EnableEncryption
	c.config.EnableObfuscation = cfg.EnableObfuscation
	c.config.AllowedCiphers = cfg.AllowedCiphers
}

// SendHeartbeat 发送心跳
func (c *ManagerClient) SendHeartbeat(stats *config.NodeStats) error {
	if err := c.ensureNodeClient(); err != nil {
		return err
	}

	ctx, cancel := c.callContext(callTimeoutShort)
	defer cancel()

	resp, err := c.nodeClient.Heartbeat(ctx, &proto.HeartbeatRequest{
		NodeId:            c.config.NodeID,
		Timestamp:         time.Now().Unix(),
		ActiveConnections: stats.ActiveConnections,
		CpuUsage:          stats.CPUUsage,
		MemoryUsage:       stats.MemoryUsage,
		NetworkRx:         stats.NetworkRX,
		NetworkTx:         stats.NetworkTX,
		LoadAverage:       stats.LoadAverage,
	})
	if err != nil {
		return fmt.Errorf("heartbeat failed: %w", err)
	}

	if !resp.Success {
		return fmt.Errorf("heartbeat rejected: %s", resp.Message)
	}

	return nil
}

// ReportTraffic 上报流量
func (c *ManagerClient) ReportTraffic(connections []*config.UserSession, totalUpload, totalDownload int64, periodStart, periodEnd time.Time) error {
	if err := c.ensureNodeClient(); err != nil {
		return err
	}

	ctx, cancel := c.callContext(callTimeoutLong)
	defer cancel()

	protoConnections := make([]*proto.UserConnection, len(connections))
	for i, conn := range connections {
		protoConnections[i] = &proto.UserConnection{
			Username:      conn.Username,
			ConnectionId:  conn.ConnectionID,
			RemoteAddr:    conn.RemoteAddr,
			BytesUpload:   conn.BytesUpload,
			BytesDownload: conn.BytesDownload,
			ConnectTime:   conn.ConnectTime.Unix(),
			LastActive:    conn.LastActive.Unix(),
		}
	}

	resp, err := c.nodeClient.ReportTraffic(ctx, &proto.TrafficReport{
		NodeId:        c.config.NodeID,
		ReportTime:    time.Now().Unix(),
		Connections:   protoConnections,
		TotalUpload:   totalUpload,
		TotalDownload: totalDownload,
		PeriodStart:   periodStart.Unix(),
		PeriodEnd:     periodEnd.Unix(),
	})
	if err != nil {
		return fmt.Errorf("traffic report failed: %w", err)
	}

	if !resp.Success {
		return fmt.Errorf("traffic report rejected: %s", resp.Message)
	}

	return nil
}

// ReportLogs 上报日志
func (c *ManagerClient) ReportLogs(logs []*LogEntry) error {
	if len(logs) == 0 {
		return nil
	}

	if err := c.ensureNodeClient(); err != nil {
		return err
	}

	ctx, cancel := c.callContext(callTimeoutLong)
	defer cancel()

	protoLogs := make([]*proto.LogEntry, len(logs))
	for i, log := range logs {
		protoLogs[i] = &proto.LogEntry{
			Level:        toProtoLevel(log.Level),
			Message:      log.Message,
			Username:     log.Username,
			ConnectionId: log.ConnectionID,
			Timestamp:    log.Timestamp.Unix(),
			Module:       log.Module,
			Metadata:     log.Metadata,
		}
	}

	resp, err := c.nodeClient.ReportLogs(ctx, &proto.LogReport{
		NodeId:     c.config.NodeID,
		ReportTime: time.Now().Unix(),
		Logs:       protoLogs,
	})
	if err != nil {
		return fmt.Errorf("log report failed: %w", err)
	}

	if !resp.Success {
		return fmt.Errorf("log report rejected: %s", resp.Message)
	}

	return nil
}

// toProtoLevel 把本地日志级别映射为 proto 枚举，未知级别按 DEBUG 处理（不上报）。
func toProtoLevel(level string) proto.LogEntry_Level {
	switch level {
	case "INFO":
		return proto.LogEntry_INFO
	case "WARN":
		return proto.LogEntry_WARN
	case "ERROR":
		return proto.LogEntry_ERROR
	case "FATAL":
		return proto.LogEntry_FATAL
	default:
		return proto.LogEntry_DEBUG
	}
}

// VerifyToken 验证用户Token
func (c *ManagerClient) VerifyToken(token, clientIP string) (bool, string, int64, error) {
	if err := c.ensureAuthClient(); err != nil {
		return false, "", 0, err
	}

	ctx, cancel := c.callContext(callTimeoutShort)
	defer cancel()

	resp, err := c.authClient.VerifyToken(ctx, &proto.VerifyTokenRequest{
		NodeId:   c.config.NodeID,
		Token:    token,
		ClientIp: clientIP,
	})
	if err != nil {
		return false, "", 0, fmt.Errorf("token verification failed: %w", err)
	}

	if !resp.Valid {
		return false, "", 0, fmt.Errorf("token invalid: %s", resp.Error)
	}

	return true, resp.Username, resp.UserId, nil
}

// CheckUserStatus 检查用户状态
func (c *ManagerClient) CheckUserStatus(username string) (bool, bool, bool, int64, int64, int64, string) {
	if err := c.ensureAuthClient(); err != nil {
		return false, true, true, 0, 0, 0, err.Error()
	}

	ctx, cancel := c.callContext(callTimeoutShort)
	defer cancel()

	resp, err := c.authClient.CheckUserStatus(ctx, &proto.CheckUserStatusRequest{
		Username: username,
	})
	if err != nil {
		return false, true, true, 0, 0, 0, "check failed"
	}

	return resp.Enabled, resp.Expired, resp.TrafficExceeded, resp.TrafficUsed, resp.TrafficLimit, resp.ExpiresAt, resp.Message
}

// GetConfig 获取配置
func (c *ManagerClient) GetConfig() (*proto.Config, error) {
	if err := c.ensureNodeClient(); err != nil {
		return nil, err
	}

	ctx, cancel := c.callContext(callTimeoutLong)
	defer cancel()

	c.mu.RLock()
	secret := c.nodeSecret
	c.mu.RUnlock()

	resp, err := c.nodeClient.GetConfig(ctx, &proto.ConfigRequest{
		NodeId:     c.config.NodeID,
		NodeSecret: secret,
	})
	if err != nil {
		return nil, fmt.Errorf("get config failed: %w", err)
	}

	if !resp.Success {
		return nil, fmt.Errorf("get config rejected: %s", resp.Message)
	}

	if resp.HasUpdate {
		c.lastConfig = resp.Config
	}

	return resp.Config, nil
}

// LogEntry 日志条目
type LogEntry struct {
	Level        string
	Message      string
	Username     string
	ConnectionID string
	Timestamp    time.Time
	Module       string
	Metadata     map[string]string
}
