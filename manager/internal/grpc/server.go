package grpc

import (
	"aldux-proxy/manager/internal/model"
	"aldux-proxy/manager/internal/service"
	"aldux-proxy/pkg/proto"
	"aldux-proxy/pkg/utils"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"os"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// NodeGRPCServer gRPC服务端
type NodeGRPCServer struct {
	proto.UnimplementedNodeServiceServer
	proto.UnimplementedAuthServiceServer

	userService *service.UserService
	nodeService *service.NodeService
	authService *service.AuthService

	nodeClients map[string]*NodeClientConn
	mu          sync.RWMutex
}

// NodeClientConn 节点客户端连接
type NodeClientConn struct {
	NodeID      string
	LastContact time.Time
	// Breaker 节点级熔断器：配置下发连续失败达到阈值后熔断该节点的推送，
	// 避免对已断开的节点反复发起无效写入（架构评审 1.2 熔断遗留项）。
	Breaker *utils.CircuitBreaker
}

// NewNodeGRPCServer 创建gRPC服务端
func NewNodeGRPCServer(
	userService *service.UserService,
	nodeService *service.NodeService,
	authService *service.AuthService,
) *NodeGRPCServer {
	return &NodeGRPCServer{
		userService: userService,
		nodeService: nodeService,
		authService: authService,
		nodeClients: make(map[string]*NodeClientConn),
	}
}

// Start 启动gRPC服务
func (s *NodeGRPCServer) Start(address string) error {
	return s.StartWithTLS(address, "", "", "")
}

// StartWithTLS 启动带TLS的gRPC服务
func (s *NodeGRPCServer) StartWithTLS(address, certFile, keyFile, caCertFile string) error {
	lis, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("failed to listen: %w", err)
	}

	var opts []grpc.ServerOption
	opts = append(opts,
		grpc.UnaryInterceptor(s.unaryInterceptor),
		grpc.StreamInterceptor(s.streamInterceptor),
	)

	// 如果提供了证书，启用TLS
	if certFile != "" && keyFile != "" {
		creds, err := loadTLSCredentials(certFile, keyFile, caCertFile)
		if err != nil {
			return fmt.Errorf("failed to load TLS credentials: %w", err)
		}
		opts = append(opts, grpc.Creds(creds))
		fmt.Println("gRPC server running with TLS enabled")
	}

	server := grpc.NewServer(opts...)

	proto.RegisterNodeServiceServer(server, s)
	proto.RegisterAuthServiceServer(server, s)

	fmt.Printf("gRPC server starting on %s...\n", address)
	return server.Serve(lis)
}

// loadTLSCredentials 加载TLS凭证
func loadTLSCredentials(certFile, keyFile, caCertFile string) (credentials.TransportCredentials, error) {
	// 加载服务器证书
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("failed to load server certificate: %w", err)
	}

	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
		CipherSuites: []uint16{
			tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,
			tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
			tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
			tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
			tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305,
			tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305,
		},
	}

	// 如果提供了CA证书，启用客户端证书验证
	if caCertFile != "" {
		caCert, err := os.ReadFile(caCertFile)
		if err != nil {
			return nil, fmt.Errorf("failed to read CA certificate: %w", err)
		}

		caCertPool := x509.NewCertPool()
		if !caCertPool.AppendCertsFromPEM(caCert) {
			return nil, fmt.Errorf("failed to parse CA certificate")
		}

		tlsConfig.ClientCAs = caCertPool
		tlsConfig.ClientAuth = tls.RequireAndVerifyClientCert
	}

	return credentials.NewTLS(tlsConfig), nil
}

// unaryInterceptor 一元拦截器
func (s *NodeGRPCServer) unaryInterceptor(
	ctx context.Context,
	req interface{},
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler,
) (interface{}, error) {
	// 跳过注册接口的认证
	if info.FullMethod == "/aldux.proto.NodeService/Register" {
		return handler(ctx, req)
	}

	// 验证节点身份
	if err := s.validateNodeAuth(ctx); err != nil {
		return nil, err
	}

	return handler(ctx, req)
}

// streamInterceptor 流拦截器
func (s *NodeGRPCServer) streamInterceptor(
	srv interface{},
	ss grpc.ServerStream,
	info *grpc.StreamServerInfo,
	handler grpc.StreamHandler,
) error {
	// 验证节点身份
	if err := s.validateNodeAuth(ss.Context()); err != nil {
		return err
	}

	return handler(srv, ss)
}

// validateNodeAuth 验证节点身份
func (s *NodeGRPCServer) validateNodeAuth(ctx context.Context) error {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return status.Error(codes.Unauthenticated, "no metadata provided")
	}

	nodeIDs := md.Get("node-id")
	nodeSecrets := md.Get("node-secret")

	if len(nodeIDs) == 0 || len(nodeSecrets) == 0 {
		return status.Error(codes.Unauthenticated, "node credentials missing")
	}

	nodeID := nodeIDs[0]
	nodeSecret := nodeSecrets[0]

	if !s.nodeService.VerifyNodeSecret(nodeID, nodeSecret) {
		return status.Error(codes.Unauthenticated, "invalid node credentials")
	}

	return nil
}

// getNodeIDFromContext 从context获取节点ID
func (s *NodeGRPCServer) getNodeIDFromContext(ctx context.Context) string {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ""
	}
	nodeIDs := md.Get("node-id")
	if len(nodeIDs) == 0 {
		return ""
	}
	return nodeIDs[0]
}

// Register 节点注册
func (s *NodeGRPCServer) Register(ctx context.Context, req *proto.RegisterRequest) (*proto.RegisterResponse, error) {
	node, nodeSecret, err := s.nodeService.RegisterNode(
		req.NodeId,
		req.NodeName,
		req.Address,
		int(req.Port),
		req.Location,
		req.MaxConnections,
		req.MaxBandwidth,
		req.Metadata,
	)
	if err != nil {
		return &proto.RegisterResponse{
			Success: false,
			Message: err.Error(),
		}, nil
	}

	_, config, err := s.nodeService.GetNodeConfig(node.ID)
	if err != nil {
		return &proto.RegisterResponse{
			Success: false,
			Message: "failed to get config",
		}, nil
	}

	return &proto.RegisterResponse{
		Success:    true,
		Message:    "node registered successfully",
		NodeSecret: nodeSecret,
		Config: &proto.Config{
			Version:               1,
			HeartbeatInterval:     30,
			TrafficReportInterval: 30,
			LogReportInterval:     10,
			MaxConnectionsPerUser: 10,
			SessionTimeout:        86400,
			EnableEncryption:      true,
			EnableObfuscation:     true,
			AllowedCiphers:        []string{"aes-256-gcm", "chacha20-poly1305"},
			Settings:              config,
		},
	}, nil
}

// Heartbeat 心跳检测
func (s *NodeGRPCServer) Heartbeat(ctx context.Context, req *proto.HeartbeatRequest) (*proto.HeartbeatResponse, error) {
	nodeID := s.getNodeIDFromContext(ctx)
	if nodeID == "" {
		return &proto.HeartbeatResponse{
			Success: false,
			Message: "node not found",
		}, nil
	}

	err := s.nodeService.UpdateNodeHeartbeat(
		nodeID,
		req.CpuUsage,
		req.MemoryUsage,
		req.NetworkRx,
		req.NetworkTx,
		req.LoadAverage,
		req.ActiveConnections,
	)
	if err != nil {
		return &proto.HeartbeatResponse{
			Success: false,
			Message: err.Error(),
		}, nil
	}

	return &proto.HeartbeatResponse{
		Success:         true,
		Message:         "heartbeat received",
		ServerTimestamp: time.Now().Unix(),
		ConfigUpdated:   false,
	}, nil
}

// ReportTraffic 流量上报
func (s *NodeGRPCServer) ReportTraffic(ctx context.Context, req *proto.TrafficReport) (*proto.ReportResponse, error) {
	nodeID := s.getNodeIDFromContext(ctx)

	// 转换连接数据
	connections := make([]*model.UserConnection, len(req.Connections))
	for i, conn := range req.Connections {
		connections[i] = &model.UserConnection{
			Username:      conn.Username,
			ConnectionID:  conn.ConnectionId,
			RemoteAddr:    conn.RemoteAddr,
			BytesUpload:   conn.BytesUpload,
			BytesDownload: conn.BytesDownload,
			ConnectTime:   time.Unix(conn.ConnectTime, 0),
		}
	}

	err := s.nodeService.ProcessTrafficReport(
		nodeID,
		connections,
		req.TotalUpload,
		req.TotalDownload,
		time.Unix(req.PeriodStart, 0),
		time.Unix(req.PeriodEnd, 0),
	)
	if err != nil {
		return &proto.ReportResponse{
			Success: false,
			Message: err.Error(),
		}, nil
	}

	return &proto.ReportResponse{
		Success:        true,
		Message:        "traffic report processed",
		ProcessedCount: int64(len(req.Connections)),
	}, nil
}

// ReportLogs 日志上报
func (s *NodeGRPCServer) ReportLogs(ctx context.Context, req *proto.LogReport) (*proto.ReportResponse, error) {
	nodeID := s.getNodeIDFromContext(ctx)

	// 转换日志数据
	logs := make([]*model.ErrorLog, len(req.Logs))
	for i, log := range req.Logs {
		level := "DEBUG"
		switch log.Level {
		case proto.LogEntry_INFO:
			level = "INFO"
		case proto.LogEntry_WARN:
			level = "WARN"
		case proto.LogEntry_ERROR:
			level = "ERROR"
		case proto.LogEntry_FATAL:
			level = "FATAL"
		}

		metadataStr := ""
		if len(log.Metadata) > 0 {
			metadataStr = fmt.Sprintf("%v", log.Metadata)
		}
		logs[i] = &model.ErrorLog{
			NodeID:       nodeID,
			Username:     log.Username,
			ConnectionID: log.ConnectionId,
			Level:        level,
			Message:      log.Message,
			Module:       log.Module,
			Metadata:     metadataStr,
			Timestamp:    time.Unix(log.Timestamp, 0),
			CreatedAt:    time.Now(),
		}
	}

	err := s.nodeService.ProcessLogReport(nodeID, logs)
	if err != nil {
		return &proto.ReportResponse{
			Success: false,
			Message: err.Error(),
		}, nil
	}

	return &proto.ReportResponse{
		Success:        true,
		Message:        "log report processed",
		ProcessedCount: int64(len(req.Logs)),
	}, nil
}

// GetConfig 获取配置
func (s *NodeGRPCServer) GetConfig(ctx context.Context, req *proto.ConfigRequest) (*proto.ConfigResponse, error) {
	nodeID := s.getNodeIDFromContext(ctx)

	_, config, err := s.nodeService.GetNodeConfig(nodeID)
	if err != nil {
		return &proto.ConfigResponse{
			Success: false,
			Message: err.Error(),
		}, nil
	}

	return &proto.ConfigResponse{
		Success:   true,
		Message:   "config retrieved",
		HasUpdate: true,
		Config: &proto.Config{
			Version:               1,
			HeartbeatInterval:     30,
			TrafficReportInterval: 30,
			LogReportInterval:     10,
			MaxConnectionsPerUser: 10,
			SessionTimeout:        86400,
			EnableEncryption:      true,
			EnableObfuscation:     true,
			AllowedCiphers:        []string{"aes-256-gcm", "chacha20-poly1305"},
			Settings:              config,
		},
	}, nil
}

// KickUser 踢出用户 (Manager -> Node)
func (s *NodeGRPCServer) KickUser(ctx context.Context, req *proto.KickUserRequest) (*proto.KickUserResponse, error) {
	nodeID := s.getNodeIDFromContext(ctx)

	kickedCount, err := s.nodeService.KickUserFromNode(nodeID, req.Username, req.Reason)
	if err != nil {
		return &proto.KickUserResponse{
			Success: false,
			Message: err.Error(),
		}, nil
	}

	return &proto.KickUserResponse{
		Success:           true,
		Message:           "user kicked",
		KickedConnections: kickedCount,
	}, nil
}

// PushConfig 配置推送 (服务端流)
func (s *NodeGRPCServer) PushConfig(req *proto.PushConfigRequest, stream proto.NodeService_PushConfigServer) error {
	nodeID := req.NodeId

	// 记录节点连接（每节点一个熔断器：连续 5 次下发失败开路，30s 后允许重试）
	conn := &NodeClientConn{
		NodeID:      nodeID,
		LastContact: time.Now(),
		Breaker:     utils.NewCircuitBreaker(5, 30*time.Second),
	}
	s.mu.Lock()
	s.nodeClients[nodeID] = conn
	s.mu.Unlock()

	// 熔断检查：开路状态下拒绝下发，避免对故障节点反复推送
	if !conn.Breaker.Allow() {
		return status.Errorf(codes.Unavailable, "node %s circuit breaker open (state=%s), skip config push",
			nodeID, conn.Breaker.StateName())
	}

	// 获取配置
	_, config, err := s.nodeService.GetNodeConfig(nodeID)
	if err != nil {
		if sendErr := stream.Send(&proto.ConfigUpdate{
			Type:      proto.ConfigUpdate_FULL,
			Timestamp: time.Now().Unix(),
			Data:      map[string]string{"error": err.Error()},
		}); sendErr != nil {
			conn.Breaker.Failure()
			return sendErr
		}
		conn.Breaker.Success()
		return nil
	}

	// 发送完整配置
	if err := stream.Send(&proto.ConfigUpdate{
		Type:      proto.ConfigUpdate_FULL,
		Timestamp: time.Now().Unix(),
		Config: &proto.Config{
			Version:               1,
			HeartbeatInterval:     30,
			TrafficReportInterval: 30,
			LogReportInterval:     10,
			MaxConnectionsPerUser: 10,
			SessionTimeout:        86400,
			EnableEncryption:      true,
			EnableObfuscation:     true,
			AllowedCiphers:        []string{"aes-256-gcm", "chacha20-poly1305"},
			Settings:              config,
		},
		Data: map[string]string{"status": "ok"},
	}); err != nil {
		conn.Breaker.Failure()
		return err
	}

	conn.Breaker.Success()
	return nil
}

// VerifyToken 验证用户Token
func (s *NodeGRPCServer) VerifyToken(ctx context.Context, req *proto.VerifyTokenRequest) (*proto.VerifyTokenResponse, error) {
	valid, username, userID := s.authService.ValidateToken(req.Token)
	if !valid {
		return &proto.VerifyTokenResponse{
			Valid: false,
			Error: "invalid token",
		}, nil
	}

	user, err := s.userService.GetUserByUsername(username)
	if err != nil {
		return &proto.VerifyTokenResponse{
			Valid: false,
			Error: "user not found",
		}, nil
	}

	// 检查用户状态
	if !user.Enabled {
		return &proto.VerifyTokenResponse{
			Valid: false,
			Error: "user disabled",
		}, nil
	}

	if user.IsExpired() {
		return &proto.VerifyTokenResponse{
			Valid: false,
			Error: "user expired",
		}, nil
	}

	if user.IsTrafficExceeded() {
		return &proto.VerifyTokenResponse{
			Valid: false,
			Error: "traffic exceeded",
		}, nil
	}

	return &proto.VerifyTokenResponse{
		Valid:     true,
		Username:  username,
		UserId:    int64(userID),
		ExpiresAt: time.Now().Add(24 * time.Hour).Unix(),
		UserMetadata: map[string]string{
			"client_ip": req.ClientIp,
		},
	}, nil
}

// CheckUserStatus 检查用户状态
func (s *NodeGRPCServer) CheckUserStatus(ctx context.Context, req *proto.CheckUserStatusRequest) (*proto.CheckUserStatusResponse, error) {
	user, err := s.userService.GetUserByUsername(req.Username)
	if err != nil {
		return &proto.CheckUserStatusResponse{
			Enabled:         false,
			Expired:         true,
			TrafficExceeded: true,
			Message:         "user not found",
		}, nil
	}

	canConnect, message := user.CanConnectMessage()
	if !canConnect && message == "" {
		message = "user cannot connect"
	}

	return &proto.CheckUserStatusResponse{
		Enabled:         user.Enabled,
		Expired:         user.IsExpired(),
		TrafficExceeded: user.IsTrafficExceeded(),
		TrafficUsed:     user.TrafficUsed,
		TrafficLimit:    user.TrafficTotal,
		ExpiresAt:       user.ExpiresAt.Unix(),
		Message:         message,
	}, nil
}
