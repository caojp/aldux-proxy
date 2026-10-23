package service

import (
	"aldux-proxy/manager/internal/model"
	"aldux-proxy/manager/internal/repository"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// NodeService 节点服务
type NodeService struct {
	nodeRepo     repository.NodeRepositoryInterface
	connRepo     repository.ConnectionRepositoryInterface
	trafficRepo  repository.TrafficLogRepositoryInterface
	errorLogRepo repository.ErrorLogRepositoryInterface
	userRepo     repository.UserRepositoryInterface
	nodeClients  map[string]*NodeGRPCClient
	mu           sync.RWMutex
}

// NodeGRPCClient gRPC客户端包装
type NodeGRPCClient struct {
	NodeID      string
	Address     string
	LastContact time.Time
	// 实际的gRPC客户端连接
}

// NewNodeService 创建节点服务
func NewNodeService(
	nodeRepo repository.NodeRepositoryInterface,
	connRepo repository.ConnectionRepositoryInterface,
	trafficRepo repository.TrafficLogRepositoryInterface,
	errorLogRepo repository.ErrorLogRepositoryInterface,
	userRepo repository.UserRepositoryInterface,
) *NodeService {
	return &NodeService{
		nodeRepo:     nodeRepo,
		connRepo:     connRepo,
		trafficRepo:  trafficRepo,
		errorLogRepo: errorLogRepo,
		userRepo:     userRepo,
		nodeClients:  make(map[string]*NodeGRPCClient),
	}
}

// RegisterNode 注册节点
func (s *NodeService) RegisterNode(nodeID, nodeName, address string, port int, location string, maxConnections, maxBandwidth int64, metadata map[string]string) (*model.Node, string, error) {
	// 检查节点是否已存在
	existing, err := s.nodeRepo.GetByID(nodeID)
	if err == nil && existing != nil {
		// 更新现有节点
		existing.Name = nodeName
		existing.Address = address
		existing.Port = port
		existing.Location = location
		existing.MaxConnections = maxConnections
		existing.MaxBandwidth = maxBandwidth
		existing.Status = "online"
		existing.LastHeartbeat = time.Now()

		// 生成新的节点密钥
		nodeSecret := generateNodeSecret()
		existing.NodeSecret = hashNodeSecret(nodeSecret)

		if err := s.nodeRepo.Update(existing); err != nil {
			return nil, "", err
		}
		return existing, nodeSecret, nil
	}

	// 创建新节点
	nodeSecret := generateNodeSecret()
	node := &model.Node{
		ID:             nodeID,
		Name:           nodeName,
		Address:        address,
		Port:           port,
		Location:       location,
		NodeSecret:     hashNodeSecret(nodeSecret),
		MaxConnections: maxConnections,
		MaxBandwidth:   maxBandwidth,
		Status:         "online",
		LastHeartbeat:  time.Now(),
	}

	if err := s.nodeRepo.Create(node); err != nil {
		return nil, "", err
	}

	return node, nodeSecret, nil
}

// UpdateNodeHeartbeat 更新节点心跳
func (s *NodeService) UpdateNodeHeartbeat(nodeID string, cpuUsage, memoryUsage, networkRX, networkTX int64, loadAverage float64, activeConnections int64) error {
	return s.nodeRepo.UpdateHeartbeat(nodeID, cpuUsage, memoryUsage, networkRX, networkTX, loadAverage, activeConnections)
}

// GetNode 获取节点信息
func (s *NodeService) GetNode(nodeID string) (*model.Node, error) {
	return s.nodeRepo.GetByID(nodeID)
}

// GetOnlineNodes 获取所有在线节点
func (s *NodeService) GetOnlineNodes() ([]*model.Node, error) {
	return s.nodeRepo.GetOnlineNodes()
}

// GetOnlineCount 获取在线节点数量
func (s *NodeService) GetOnlineCount() (int64, error) {
	return s.nodeRepo.GetOnlineCount()
}

// ListNodes 获取节点列表
func (s *NodeService) ListNodes(page, pageSize int) ([]*model.Node, int64, error) {
	return s.nodeRepo.List(page, pageSize)
}

// DeleteNode 删除节点
func (s *NodeService) DeleteNode(nodeID string) error {
	return s.nodeRepo.Delete(nodeID)
}

// SetNodeMaintenance 设置节点维护模式
func (s *NodeService) SetNodeMaintenance(nodeID string, maintenance bool) error {
	status := "online"
	if maintenance {
		status = "maintenance"
	}
	return s.nodeRepo.SetNodeStatus(nodeID, status)
}

// ProcessTrafficReport 处理节点流量上报
func (s *NodeService) ProcessTrafficReport(nodeID string, connections []*model.UserConnection, totalUpload, totalDownload int64, periodStart, periodEnd time.Time) error {
	// 1. 更新连接流量（累加语义；node 上报的 connections 现为周期增量，不会重复膨胀）
	for _, conn := range connections {
		// 更新连接流量
		if err := s.connRepo.UpdateTraffic(conn.ConnectionID, conn.BytesUpload, conn.BytesDownload); err != nil {
			// 记录错误但继续处理
			fmt.Printf("Update connection traffic error: %v\n", err)
		}
	}

	// 1.5 按用户累加已用流量（周期增量 -> user.traffic_used）
	// 修复：此前 node 上报的流量只更新连接表与系统日志，从未累加到用户，
	// 导致 profile/界面「已用流量」永远为 0。
	userTraffic := make(map[string]struct{ upload, download int64 })
	for _, conn := range connections {
		if conn.Username == "" {
			continue
		}
		t := userTraffic[conn.Username]
		t.upload += conn.BytesUpload
		t.download += conn.BytesDownload
		userTraffic[conn.Username] = t
	}
	for username, t := range userTraffic {
		if t.upload == 0 && t.download == 0 {
			continue
		}
		if err := s.accumulateUserTraffic(username, t.upload, t.download); err != nil {
			fmt.Printf("Accumulate user traffic error for %s: %v\n", username, err)
		}
	}

	// 2. 记录流量日志
	trafficLog := &model.TrafficLog{
		NodeID:        nodeID,
		Username:      "SYSTEM", // 系统级汇总
		BytesUpload:   totalUpload,
		BytesDownload: totalDownload,
		PeriodStart:   periodStart,
		PeriodEnd:     periodEnd,
	}
	if err := s.trafficRepo.Create(trafficLog); err != nil {
		return fmt.Errorf("create traffic log error: %w", err)
	}

	return nil
}

// accumulateUserTraffic 累加用户流量（读-改-写，低频调用，单节点下无并发冲突）
func (s *NodeService) accumulateUserTraffic(username string, upload, download int64) error {
	user, err := s.userRepo.GetByUsername(username)
	if err != nil {
		return err
	}
	user.TrafficUsed += upload + download
	return s.userRepo.Update(user)
}

// ProcessLogReport 处理节点日志上报
func (s *NodeService) ProcessLogReport(nodeID string, logs []*model.ErrorLog) error {
	if len(logs) == 0 {
		return nil
	}

	// 批量创建错误日志
	return s.errorLogRepo.BatchCreate(logs)
}

// KickUserFromNode 从节点踢出用户
func (s *NodeService) KickUserFromNode(nodeID, username, reason string) (int64, error) {
	// 1. 关闭数据库中的连接记录
	connections, err := s.connRepo.GetActiveByUsername(username)
	if err != nil {
		return 0, err
	}

	kickedCount := int64(0)
	for _, conn := range connections {
		if conn.NodeID == nodeID {
			if err := s.connRepo.CloseConnection(conn.ConnectionID); err == nil {
				kickedCount++
			}
		}
	}

	// 2. 通过gRPC通知节点断开连接 (实际实现中需要调用gRPC)
	// s.mu.RLock()
	// client, ok := s.nodeClients[nodeID]
	// s.mu.RUnlock()
	// if ok {
	//     // 调用gRPC KickUser
	// }

	return kickedCount, nil
}

// KickUserFromAllNodes 从所有节点踢出用户
func (s *NodeService) KickUserFromAllNodes(username, reason string) (int64, error) {
	// 获取用户的所有活跃连接
	connections, err := s.connRepo.GetActiveByUsername(username)
	if err != nil {
		return 0, err
	}

	kickedCount := int64(0)
	for _, conn := range connections {
		if err := s.connRepo.CloseConnection(conn.ConnectionID); err == nil {
			kickedCount++
		}
	}

	return kickedCount, nil
}

// GetNodeConfig 获取节点配置
func (s *NodeService) GetNodeConfig(nodeID string) (*model.Node, map[string]string, error) {
	node, err := s.nodeRepo.GetByID(nodeID)
	if err != nil {
		return nil, nil, err
	}

	// 默认配置
	config := map[string]string{
		"heartbeat_interval":       "30",    // 30秒
		"traffic_report_interval":  "30",    // 30秒
		"log_report_interval":      "10",    // 10秒
		"max_connections_per_user": "10",    // 每个用户最大连接数
		"session_timeout":          "86400", // 24小时
		"enable_encryption":        "true",
		"enable_obfuscation":       "true",
	}

	// 可以从数据库获取自定义配置
	// ...

	return node, config, nil
}

// VerifyNodeSecret 验证节点密钥
func (s *NodeService) VerifyNodeSecret(nodeID, nodeSecret string) bool {
	node, err := s.nodeRepo.GetByID(nodeID)
	if err != nil {
		return false
	}
	return VerifyNodeSecret(nodeSecret, node.NodeSecret)
}

// generateNodeSecret 生成节点密钥
func generateNodeSecret() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// hashNodeSecret 哈希节点密钥 (使用bcrypt)
func hashNodeSecret(secret string) string {
	hashed, err := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.DefaultCost)
	if err != nil {
		// 如果哈希失败，返回原字符串（降级处理）
		return secret
	}
	return string(hashed)
}

// VerifyNodeSecret 验证节点密钥
func VerifyNodeSecret(secret, hashedSecret string) bool {
	// 先检查是否是bcrypt哈希（$2a$ 或 $2b$ 开头）
	if len(hashedSecret) < 4 || (hashedSecret[:4] != "$2a$" && hashedSecret[:4] != "$2b$") {
		// 不是bcrypt哈希，直接比较（兼容旧数据）
		return secret == hashedSecret
	}
	err := bcrypt.CompareHashAndPassword([]byte(hashedSecret), []byte(secret))
	return err == nil
}

// CheckNodeHealth 检查节点健康状态
func (s *NodeService) CheckNodeHealth(nodeID string) (bool, string) {
	node, err := s.nodeRepo.GetByID(nodeID)
	if err != nil {
		return false, "节点不存在"
	}

	// 检查最后心跳时间
	if time.Since(node.LastHeartbeat) > 5*time.Minute {
		// 更新状态为离线
		s.nodeRepo.SetNodeStatus(nodeID, "offline")
		return false, "节点心跳超时"
	}

	if node.Status != "online" {
		return false, fmt.Sprintf("节点状态: %s", node.Status)
	}

	return true, "节点正常"
}

// GetNodeStats 获取节点统计信息
func (s *NodeService) GetNodeStats(nodeID string) (map[string]interface{}, error) {
	node, err := s.nodeRepo.GetByID(nodeID)
	if err != nil {
		return nil, err
	}

	stats := map[string]interface{}{
		"node_id":            node.ID,
		"name":               node.Name,
		"status":             node.Status,
		"cpu_usage":          node.CPUUsage,
		"memory_usage":       node.MemoryUsage,
		"network_rx":         node.NetworkRX,
		"network_tx":         node.NetworkTX,
		"load_average":       node.LoadAverage,
		"active_connections": node.ActiveConnections,
		"last_heartbeat":     node.LastHeartbeat,
		"online":             node.IsOnline(),
	}

	return stats, nil
}

// RecordUserConnection 记录用户连接
func (s *NodeService) RecordUserConnection(connectionID, username, nodeID, remoteAddr string) error {
	// 检查用户是否可以连接
	// ... (可以在这里检查用户状态)

	conn := &model.UserConnection{
		ConnectionID: connectionID,
		Username:     username,
		NodeID:       nodeID,
		RemoteAddr:   remoteAddr,
		ConnectTime:  time.Now(),
		IsActive:     true,
	}

	return s.connRepo.Create(conn)
}

// CloseUserConnection 关闭用户连接
func (s *NodeService) CloseUserConnection(connectionID string) error {
	return s.connRepo.CloseConnection(connectionID)
}
