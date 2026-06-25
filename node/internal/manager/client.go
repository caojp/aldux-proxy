package manager

import (
	"aldux-proxy/node/internal/config"
	"aldux-proxy/pkg/proto"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"math"
	"os"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/metadata"
)

// ManagerClient Manager客户端
type ManagerClient struct {
	config     *config.Config
	conn       *grpc.ClientConn
	nodeClient proto.NodeServiceClient
	authClient proto.AuthServiceClient

	nodeSecret string
	mu         sync.RWMutex

	lastHeartbeat time.Time
	lastConfig    *proto.Config
}

// NewManagerClient 创建Manager客户端
func NewManagerClient(cfg *config.Config) *ManagerClient {
	return &ManagerClient{
		config: cfg,
	}
}

// Connect 连接到Manager
func (c *ManagerClient) Connect() error {
	conn, err := c.connectWithRetry(c.config.ManagerAddress, 5, 2*time.Second)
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
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		conn, err := c.dialWithTLS(ctx, address)
		cancel()
		if err == nil {
			return conn, nil
		}
		lastErr = err

		delay := time.Duration(math.Pow(2, float64(i))) * baseDelay
		if delay > 30*time.Second {
			delay = 30 * time.Second
		}
		time.Sleep(delay)
	}
	return nil, lastErr
}

// dialWithTLS 创建带TLS支持的gRPC连接
func (c *ManagerClient) dialWithTLS(ctx context.Context, address string) (*grpc.ClientConn, error) {
	var creds credentials.TransportCredentials

	// 如果配置了TLS证书，使用TLS连接
	if c.config.GRPCCertFile != "" || c.config.GRPCSkipVerify {
		tlsConfig := &tls.Config{
			InsecureSkipVerify: c.config.GRPCSkipVerify,
			MinVersion:         tls.VersionTLS12,
		}

		// 如果提供了CA证书，加载它
		if c.config.GRPCCAFile != "" {
			caCert, err := os.ReadFile(c.config.GRPCCAFile)
			if err != nil {
				return nil, fmt.Errorf("failed to read CA certificate: %w", err)
			}

			caCertPool := x509.NewCertPool()
			if !caCertPool.AppendCertsFromPEM(caCert) {
				return nil, fmt.Errorf("failed to parse CA certificate")
			}

			tlsConfig.RootCAs = caCertPool
		}

		// 如果提供了客户端证书
		if c.config.GRPCCertFile != "" && c.config.GRPCKeyFile != "" {
			cert, err := tls.LoadX509KeyPair(c.config.GRPCCertFile, c.config.GRPCKeyFile)
			if err != nil {
				return nil, fmt.Errorf("failed to load client certificate: %w", err)
			}
			tlsConfig.Certificates = []tls.Certificate{cert}
		}

		creds = credentials.NewTLS(tlsConfig)
	} else {
		// 使用不安全连接（仅用于开发）
		creds = insecure.NewCredentials()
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

// retryWithBackoff 带重试的操作
func (c *ManagerClient) retryWithBackoff(operation string, fn func() error) error {
	var lastErr error
	maxRetries := 3
	baseDelay := 1 * time.Second

	for i := 0; i < maxRetries; i++ {
		if err := fn(); err == nil {
			return nil
		} else {
			lastErr = err
		}

		delay := time.Duration(math.Pow(2, float64(i))) * baseDelay
		if delay > 10*time.Second {
			delay = 10 * time.Second
		}
		time.Sleep(delay)
	}
	return fmt.Errorf("%s failed after %d retries: %w", operation, maxRetries, lastErr)
}

// Close 关闭连接
func (c *ManagerClient) Close() {
	if c.conn != nil {
		c.conn.Close()
	}
}

// getContext 获取带认证的context
func (c *ManagerClient) getContext(ctx context.Context) context.Context {
	return metadata.NewOutgoingContext(ctx, metadata.Pairs(
		"node-id", c.config.NodeID,
		"node-secret", c.nodeSecret,
	))
}

// Register 注册节点
func (c *ManagerClient) Register() (*proto.Config, error) {
	if c.nodeClient == nil {
		return nil, fmt.Errorf("node client is not connected")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	address := c.config.PublicAddress
	if address == "" {
		address = c.config.ListenAddress
	}

	resp, err := c.nodeClient.Register(ctx, &proto.RegisterRequest{
		NodeId:         c.config.NodeID,
		NodeName:       c.config.NodeName,
		Address:        address,
		Port:           8443,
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

	c.nodeSecret = resp.NodeSecret
	c.lastConfig = resp.Config

	// 更新配置
	c.config.HeartbeatInterval = resp.Config.HeartbeatInterval
	c.config.TrafficReportInterval = resp.Config.TrafficReportInterval
	c.config.LogReportInterval = resp.Config.LogReportInterval
	c.config.MaxConnectionsPerUser = resp.Config.MaxConnectionsPerUser
	c.config.SessionTimeout = resp.Config.SessionTimeout
	c.config.EnableEncryption = resp.Config.EnableEncryption
	c.config.EnableObfuscation = resp.Config.EnableObfuscation
	c.config.AllowedCiphers = resp.Config.AllowedCiphers

	return resp.Config, nil
}

// SendHeartbeat 发送心跳
func (c *ManagerClient) SendHeartbeat(stats *config.NodeStats) error {
	if c.nodeClient == nil {
		return fmt.Errorf("node client is not connected")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	ctx = c.getContext(ctx)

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

	c.lastHeartbeat = time.Now()
	return nil
}

// ReportTraffic 上报流量
func (c *ManagerClient) ReportTraffic(connections []*config.UserSession, totalUpload, totalDownload int64, periodStart, periodEnd time.Time) error {
	if c.nodeClient == nil {
		return fmt.Errorf("node client is not connected")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	ctx = c.getContext(ctx)

	protoConnections := make([]*proto.UserConnection, len(connections))
	for i, conn := range connections {
		protoConnections[i] = &proto.UserConnection{
			Username:     conn.Username,
			ConnectionId: conn.ConnectionID,
			RemoteAddr:   conn.RemoteAddr,
			BytesUpload:  conn.BytesUpload,
			BytesDownload: conn.BytesDownload,
			ConnectTime:  conn.ConnectTime.Unix(),
			LastActive:   conn.LastActive.Unix(),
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

	if c.nodeClient == nil {
		return fmt.Errorf("node client is not connected")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	ctx = c.getContext(ctx)

	protoLogs := make([]*proto.LogEntry, len(logs))
	for i, log := range logs {
		level := proto.LogEntry_DEBUG
		switch log.Level {
		case "INFO":
			level = proto.LogEntry_INFO
		case "WARN":
			level = proto.LogEntry_WARN
		case "ERROR":
			level = proto.LogEntry_ERROR
		case "FATAL":
			level = proto.LogEntry_FATAL
		}

		protoLogs[i] = &proto.LogEntry{
			Level:        level,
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

// VerifyToken 验证用户Token
func (c *ManagerClient) VerifyToken(token, clientIP string) (bool, string, int64, error) {
	if c.authClient == nil {
		return false, "", 0, fmt.Errorf("auth client is not connected")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	ctx = c.getContext(ctx)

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
	if c.authClient == nil {
		return false, true, true, 0, 0, 0, "auth client is not connected"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	ctx = c.getContext(ctx)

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
	if c.nodeClient == nil {
		return nil, fmt.Errorf("node client is not connected")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	ctx = c.getContext(ctx)

	resp, err := c.nodeClient.GetConfig(ctx, &proto.ConfigRequest{
		NodeId:     c.config.NodeID,
		NodeSecret: c.nodeSecret,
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
