package mobile_core

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"aldux-proxy/client/internal/config"
	"aldux-proxy/client/internal/connection"
	"aldux-proxy/client/internal/manager"
	"aldux-proxy/pkg/mux"
	"aldux-proxy/pkg/proxy"
	"aldux-proxy/pkg/tunnel"
)

// CoreClient 移动端核心客户端
type CoreClient struct {
	mu sync.Mutex

	// 配置
	managerAddr string

	// API 客户端（与 manager 通信）
	apiClient *manager.APIClient
	cfg       *config.Config

	// 连接管理器（与 node 通信）
	connManager *connection.ConnectionManager

	// WebSocket 连接
	wsConn     *tunnel.WebSocketConn
	muxSession *mux.Session

	// VPN 状态
	vpnActive   bool
	vpnStopChan chan struct{}
	vpnStats    *VPNStats
	vpnAdapter  *vpnAdapter

	// 回调
	statusCallback StatusCallback
	logCallback    LogCallback

	// Token 刷新
	tokenRefreshStop chan struct{}
}

// StatusCallback 状态回调接口（gomobile 导出）
type StatusCallback interface {
	OnStatusChanged(status string)
	OnTrafficUpdate(upload, download int64)
}

// LogCallback 日志回调接口（gomobile 导出）
type LogCallback interface {
	OnLog(level, message string)
}

// NewClient 创建客户端实例
func NewClient(managerAddr string) *CoreClient {
	cfg := config.DefaultConfig()
	cfg.ManagerAddress = managerAddr

	return &CoreClient{
		managerAddr: managerAddr,
		cfg:         cfg,
		vpnStats:    &VPNStats{},
	}
}

// SetCallbacks 设置回调
func (c *CoreClient) SetCallbacks(status StatusCallback, log LogCallback) {
	c.statusCallback = status
	c.logCallback = log
}

func (c *CoreClient) log(level, format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	if c.logCallback != nil {
		c.logCallback.OnLog(level, msg)
	}
}

func (c *CoreClient) notifyStatus(status string) {
	if c.statusCallback != nil {
		c.statusCallback.OnStatusChanged(status)
	}
}

// Login 登录 manager
func (c *CoreClient) Login(username, password string) (*MobileLoginResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.log("INFO", "正在登录 %s ...", username)

	c.apiClient = manager.NewAPIClient(c.cfg)
	if err := c.apiClient.Login(username, password); err != nil {
		c.log("ERROR", "登录失败: %v", err)
		return nil, err
	}

	c.log("INFO", "登录成功")

	// 启动 Token 自动刷新
	c.tokenRefreshStop = c.apiClient.StartTokenRefresh()

	// 转换数据
	result := &MobileLoginResult{
		Token:     c.cfg.Token,
		ExpiresAt: c.cfg.TokenExpires.Unix(),
		User: &MobileUserInfo{
			ID:           int64(c.cfg.UserInfo.ID),
			Username:     c.cfg.UserInfo.Username,
			Email:        c.cfg.UserInfo.Email,
			TrafficTotal: c.cfg.UserInfo.TrafficTotal,
			TrafficUsed:  c.cfg.UserInfo.TrafficUsed,
			Enabled:      c.cfg.UserInfo.Enabled,
			ExpiresAt:    c.cfg.UserInfo.ExpiresAt.Unix(),
		},
		Nodes: c.convertNodes(c.cfg.Nodes),
	}

	return result, nil
}

// LoginWithToken 使用 Token 登录
func (c *CoreClient) LoginWithToken(token string) (*MobileLoginResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.log("INFO", "使用 Token 认证...")

	c.apiClient = manager.NewAPIClient(c.cfg)
	if err := c.apiClient.InitWithToken(token); err != nil {
		c.log("ERROR", "Token 认证失败: %v", err)
		return nil, err
	}

	c.log("INFO", "Token 认证成功")
	c.tokenRefreshStop = c.apiClient.StartTokenRefresh()

	result := &MobileLoginResult{
		Token:     c.cfg.Token,
		ExpiresAt: c.cfg.TokenExpires.Unix(),
		User: &MobileUserInfo{
			ID:           int64(c.cfg.UserInfo.ID),
			Username:     c.cfg.UserInfo.Username,
			Email:        c.cfg.UserInfo.Email,
			TrafficTotal: c.cfg.UserInfo.TrafficTotal,
			TrafficUsed:  c.cfg.UserInfo.TrafficUsed,
			Enabled:      c.cfg.UserInfo.Enabled,
			ExpiresAt:    c.cfg.UserInfo.ExpiresAt.Unix(),
		},
		Nodes: c.convertNodes(c.cfg.Nodes),
	}

	return result, nil
}

// GetNodes 获取节点列表
func (c *CoreClient) GetNodes() ([]*MobileNodeInfo, error) {
	if c.apiClient == nil {
		return nil, fmt.Errorf("not logged in")
	}
	nodes, err := c.apiClient.GetUserNodes()
	if err != nil {
		return nil, err
	}
	return c.convertNodes(nodes), nil
}

// ConnectNode 连接到指定节点
func (c *CoreClient) ConnectNode(nodeID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.apiClient == nil {
		return fmt.Errorf("not logged in")
	}

	// 查找节点
	var selectedNode *config.NodeInfo
	for _, node := range c.cfg.Nodes {
		if node.ID == nodeID {
			selectedNode = node
			break
		}
	}
	if selectedNode == nil {
		return fmt.Errorf("node not found: %s", nodeID)
	}

	c.log("INFO", "正在连接节点 %s (%s)...", selectedNode.Name, selectedNode.Location)
	c.notifyStatus("connecting")

	// 创建连接管理器（证书钉扎：移动端暂未配置指纹，传空不启用）
	c.connManager = connection.NewConnectionManager(c.cfg.Token, c.cfg.TLSSkipVerify, c.cfg.CACertFile, nil, false)

	nodeInfo := &connection.NodeInfo{
		ID:       selectedNode.ID,
		Name:     selectedNode.Name,
		Address:  selectedNode.Address,
		Port:     selectedNode.Port,
		Location: selectedNode.Location,
		WSPath:   selectedNode.WSPath,
	}

	if err := c.connManager.Connect(nodeInfo); err != nil {
		c.log("ERROR", "连接节点失败: %v", err)
		c.notifyStatus("error")
		return err
	}

	// 创建 WebSocket 包装
	ws := c.connManager.GetConnection()
	if ws == nil {
		c.notifyStatus("error")
		return fmt.Errorf("websocket connection is nil")
	}

	c.wsConn = tunnel.NewWebSocketConn(ws)
	c.wsConn.StartObfuscation()

	// 创建多路复用会话
	session, err := mux.NewClientSession(c.wsConn)
	if err != nil {
		c.log("WARN", "多路复用失败，使用直连模式: %v", err)
		// 回退到直连模式
		c.muxSession = nil
	} else {
		c.muxSession = session
		c.log("INFO", "多路复用会话已建立")
	}

	c.log("INFO", "节点连接成功")
	c.notifyStatus("connected")

	return nil
}

// Disconnect 断开节点连接
func (c *CoreClient) Disconnect() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.vpnActive {
		c.StopVPN()
	}

	if c.muxSession != nil {
		c.muxSession.Close()
		c.muxSession = nil
	}

	if c.wsConn != nil {
		c.wsConn.StopObfuscation()
		c.wsConn.Close()
		c.wsConn = nil
	}

	if c.connManager != nil {
		c.connManager.Disconnect()
		c.connManager = nil
	}

	if c.tokenRefreshStop != nil {
		close(c.tokenRefreshStop)
		c.tokenRefreshStop = nil
	}

	c.notifyStatus("disconnected")
}

// forward 通过隧道转发连接
func (c *CoreClient) forward(network, addr string) (net.Conn, error) {
	if c.muxSession != nil && !c.muxSession.IsClosed() {
		stream, err := c.muxSession.OpenStream()
		if err != nil {
			return nil, fmt.Errorf("failed to open stream: %w", err)
		}
		return stream, nil
	}

	if c.wsConn != nil {
		return c.wsConn, nil
	}

	return nil, fmt.Errorf("no active connection")
}

// GetStats 获取统计信息
func (c *CoreClient) GetStats() *VPNStats {
	c.mu.Lock()
	defer c.mu.Unlock()

	stats := &VPNStats{
		IsActive: c.vpnActive,
	}
	if c.connManager != nil {
		upload, download := c.connManager.GetTraffic()
		stats.TotalUpload = upload
		stats.TotalDownload = download
	}
	return stats
}

// convertNodes 转换节点信息
func (c *CoreClient) convertNodes(nodes []*config.NodeInfo) []*MobileNodeInfo {
	result := make([]*MobileNodeInfo, len(nodes))
	for i, node := range nodes {
		result[i] = &MobileNodeInfo{
			ID:       node.ID,
			Name:     node.Name,
			Address:  node.Address,
			Port:     int32(node.Port),
			Location: node.Location,
			Status:   node.Status,
		}
	}
	return result
}

// startLocalProxy 启动本地 SOCKS5 代理（内部使用，用于 VPN 模式）
func (c *CoreClient) startLocalProxy() (net.Listener, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:1080")
	if err != nil {
		return nil, err
	}

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				break
			}
			go func(conn net.Conn) {
				pr := proxy.NewMixedProxy("127.0.0.1:1080", c.forward)
				pr.Handle(conn)
			}(conn)
		}
	}()

	c.log("INFO", "本地代理已启动: 127.0.0.1:1080")
	return listener, nil
}

// keepAlive 保持连接
func (c *CoreClient) keepAlive(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if c.muxSession != nil && c.muxSession.IsClosed() {
				c.log("ERROR", "多路复用会话已断开")
				c.notifyStatus("disconnected")
				return
			}
		}
	}
}
