package mobile_core

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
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
	mu sync.RWMutex

	// 配置
	managerAddr string

	// API 客户端（与 manager 通信）
	apiClient *manager.APIClient
	cfg       *config.Config

	// 连接管理器（与 node 通信）
	connManager *connection.ConnectionManager

	// WebSocket 连接
	wsConn     *tunnel.WebSocketConn
	muxSession *mux.MuxSession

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
	return c.loginResultLocked(), nil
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

	return c.loginResultLocked(), nil
}

// GetNodes 获取节点列表（返回 JSON 字符串）
//
// 返回 []MobileNodeInfo 的 JSON 序列化形式。gomobile 不支持导出
// []*Struct 返回值，故用 JSON 字符串传递，由移动端解析还原。
func (c *CoreClient) GetNodes() (string, error) {
	if c.apiClient == nil {
		return "", fmt.Errorf("not logged in")
	}
	nodes, err := c.apiClient.GetUserNodes()
	if err != nil {
		return "", err
	}
	return c.nodesToJSON(nodes), nil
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

	// 注意：这里不能调用 StopVPN()，因为它会再次获取 c.mu 造成死锁。
	c.stopVPNLocked()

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

// forward 通过隧道转发连接（供本地 SOCKS5/HTTP 代理使用）。
func (c *CoreClient) forward(network, addr string) (net.Conn, error) {
	c.mu.RLock()
	session := c.muxSession
	wsConn := c.wsConn
	c.mu.RUnlock()

	if session != nil && !session.IsClosed() {
		stream, err := session.OpenStream()
		if err != nil {
			return nil, fmt.Errorf("failed to open stream: %w", err)
		}
		return stream, nil
	}

	if wsConn != nil {
		return wsConn, nil
	}

	return nil, fmt.Errorf("no active connection")
}

// dialTunnel 为 TUN 中的一条 TCP 连接建立到目标的隧道流。
//
// 每条流都要先完成 SOCKS5 CONNECT 握手（节点端按 SOCKS5 会话解析流），
// 握手成功后返回的流即可当作到目标地址的连接直接读写。
func (c *CoreClient) dialTunnel(target string) (net.Conn, error) {
	host, portStr, err := net.SplitHostPort(target)
	if err != nil {
		return nil, fmt.Errorf("invalid target %q: %w", target, err)
	}
	port, err := strconv.ParseUint(portStr, 10, 16)
	if err != nil {
		return nil, fmt.Errorf("invalid target port %q: %w", portStr, err)
	}

	c.mu.RLock()
	session := c.muxSession
	c.mu.RUnlock()

	if session == nil || session.IsClosed() {
		return nil, fmt.Errorf("tunnel is not available")
	}

	stream, err := session.OpenStream()
	if err != nil {
		return nil, fmt.Errorf("failed to open stream: %w", err)
	}

	conn, err := proxy.Tunnel(stream, host, uint16(port))
	if err != nil {
		_ = stream.Close()
		return nil, err
	}
	return conn, nil
}

// dnsQueryOverTCP 通过隧道把一条 DNS 查询转发到 target（通常是 8.8.8.8:53）。
//
// 节点端目前未实现 UDP ASSOCIATE，而 Android 的 VpnService 会把 DNS 以 UDP
// 送进 TUN。这里改用 RFC 7766 的 TCP DNS（两字节长度前缀）走隧道，
// 这样无需改动节点即可让应用正常解析域名。
func (c *CoreClient) dnsQueryOverTCP(target string, query []byte) ([]byte, error) {
	if len(query) == 0 || len(query) > 65535 {
		return nil, fmt.Errorf("invalid DNS query length: %d", len(query))
	}

	conn, err := c.dialTunnel(target)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))

	var hdr [2]byte
	binary.BigEndian.PutUint16(hdr[:], uint16(len(query)))
	if _, err := conn.Write(hdr[:]); err != nil {
		return nil, err
	}
	if _, err := conn.Write(query); err != nil {
		return nil, err
	}

	if _, err := io.ReadFull(conn, hdr[:]); err != nil {
		return nil, err
	}
	size := int(binary.BigEndian.Uint16(hdr[:]))
	if size == 0 || size > 4096 {
		return nil, fmt.Errorf("invalid DNS response length: %d", size)
	}
	resp := make([]byte, size)
	if _, err := io.ReadFull(conn, resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// GetCaptcha 获取滑块验证码挑战（登录前即可调用）。
func (c *CoreClient) GetCaptcha() (*MobileCaptcha, error) {
	c.mu.RLock()
	api := c.apiClient
	c.mu.RUnlock()
	if api == nil {
		api = manager.NewAPIClient(c.cfg)
	}

	challenge, err := api.GetSliderCaptcha()
	if err != nil {
		return nil, err
	}
	return &MobileCaptcha{
		CaptchaID:    challenge.CaptchaID,
		Background:   challenge.Background,
		Slider:       challenge.Slider,
		SliderX:      int32(challenge.SliderX),
		SliderY:      int32(challenge.SliderY),
		SliderWidth:  int32(challenge.SliderWidth),
		SliderHeight: int32(challenge.SliderHeight),
	}, nil
}

// VerifyCaptcha 校验滑块位置，返回一次性 captcha token。
func (c *CoreClient) VerifyCaptcha(captchaID string, sliderX int32) (string, error) {
	c.mu.RLock()
	api := c.apiClient
	c.mu.RUnlock()
	if api == nil {
		api = manager.NewAPIClient(c.cfg)
	}
	return api.VerifySliderCaptcha(captchaID, int(sliderX))
}

// LoginWithCaptcha 使用移动端滑块验证得到的 token 登录。
func (c *CoreClient) LoginWithCaptcha(username, password, captchaToken string) (*MobileLoginResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.log("INFO", "正在登录 %s ...", username)

	c.apiClient = manager.NewAPIClient(c.cfg)
	if err := c.apiClient.LoginWithCaptcha(username, password, captchaToken); err != nil {
		c.log("ERROR", "登录失败: %v", err)
		return nil, err
	}

	c.log("INFO", "登录成功")
	c.tokenRefreshStop = c.apiClient.StartTokenRefresh()

	return c.loginResultLocked(), nil
}

// loginResultLocked 用当前 cfg 组装登录结果（调用方需持有 c.mu）。
//
// traffic_total 在不同接口/不同版本中单位不一致：密码登录返回 GB，
// Token 恢复与流量接口返回字节。这里用数值大小做归一化，统一为字节。
func (c *CoreClient) loginResultLocked() *MobileLoginResult {
	return &MobileLoginResult{
		Token:     c.cfg.Token,
		ExpiresAt: c.cfg.TokenExpires.Unix(),
		User: &MobileUserInfo{
			ID:           int64(c.cfg.UserInfo.ID),
			Username:     c.cfg.UserInfo.Username,
			Email:        c.cfg.UserInfo.Email,
			TrafficTotal: normalizeTrafficTotal(c.cfg.UserInfo.TrafficTotal),
			TrafficUsed:  c.cfg.UserInfo.TrafficUsed,
			Enabled:      c.cfg.UserInfo.Enabled,
			ExpiresAt:    c.cfg.UserInfo.ExpiresAt.Unix(),
		},
		Nodes: c.nodesToJSON(c.cfg.Nodes),
	}
}

// normalizeTrafficTotal 把「GB 单位」的旧格式流量配额转换为字节。
//
// 小于 1MiB 的数值不可能是真实字节数，视为 GB；已经是字节的值原样返回。
func normalizeTrafficTotal(total int64) int64 {
	if total > 0 && total < 1024*1024 {
		return total * 1024 * 1024 * 1024
	}
	return total
}

// GetProfile 刷新并返回当前用户资料（流量/到期时间）。
func (c *CoreClient) GetProfile() (*MobileUserInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.apiClient == nil {
		return nil, fmt.Errorf("not logged in")
	}
	info, err := c.apiClient.GetProfile()
	if err != nil {
		c.log("ERROR", "获取用户信息失败: %v", err)
		return nil, err
	}
	return &MobileUserInfo{
		ID:           int64(info.ID),
		Username:     info.Username,
		Email:        info.Email,
		TrafficTotal: info.TrafficTotal,
		TrafficUsed:  info.TrafficUsed,
		Enabled:      info.Enabled,
		ExpiresAt:    info.ExpiresAt.Unix(),
	}, nil
}

// ChangePassword 修改当前账号密码。
func (c *CoreClient) ChangePassword(oldPassword, newPassword string) error {
	c.mu.RLock()
	api := c.apiClient
	c.mu.RUnlock()
	if api == nil {
		return fmt.Errorf("not logged in")
	}
	if err := api.ChangePassword(oldPassword, newPassword); err != nil {
		c.log("ERROR", "修改密码失败: %v", err)
		return err
	}
	c.log("INFO", "密码修改成功")
	return nil
}

// CheckAppUpdate 查询服务端发布的最新移动端版本，返回 JSON 字符串。
func (c *CoreClient) CheckAppUpdate(currentVersion string) (string, error) {
	c.mu.RLock()
	api := c.apiClient
	c.mu.RUnlock()
	if api == nil {
		api = manager.NewAPIClient(c.cfg)
	}

	info, err := api.GetAppVersion(currentVersion)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(info)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// probeResult 网络探测结果（JSON 输出给移动端）。
type probeResult struct {
	OK        bool   `json:"ok"`
	LatencyMs int64  `json:"latencyMs"`
	Message   string `json:"message"`
}

func marshalProbe(ok bool, latencyMs int64, message string) string {
	raw, _ := json.Marshal(probeResult{OK: ok, LatencyMs: latencyMs, Message: message})
	return string(raw)
}

// ProbeTunnel 经隧道连接一个公网 HTTPS 站点，验证节点隧道是否可用。
func (c *CoreClient) ProbeTunnel() (string, error) {
	start := time.Now()
	conn, err := c.dialTunnel("www.baidu.com:443")
	if err != nil {
		return marshalProbe(false, 0, err.Error()), nil
	}
	_ = conn.Close()
	return marshalProbe(true, time.Since(start).Milliseconds(), ""), nil
}

// ProbeDNS 经隧道完成一次 TCP DNS 解析，验证 DNS 是否正常。
func (c *CoreClient) ProbeDNS(domain string) (string, error) {
	if strings.TrimSpace(domain) == "" {
		domain = "www.baidu.com"
	}
	start := time.Now()
	if _, err := c.dnsQueryOverTCP("8.8.8.8:53", buildDNSQuery(domain)); err != nil {
		return marshalProbe(false, 0, err.Error()), nil
	}
	return marshalProbe(true, time.Since(start).Milliseconds(), ""), nil
}

// ProbeLocalProxy 检测本地 SOCKS5/HTTP 混合代理端口是否在监听。
func (c *CoreClient) ProbeLocalProxy() (string, error) {
	start := time.Now()
	conn, err := net.DialTimeout("tcp", "127.0.0.1:1080", 2*time.Second)
	if err != nil {
		return marshalProbe(false, 0, "本地代理端口 1080 未监听（VPN 未启动）"), nil
	}
	_ = conn.Close()
	return marshalProbe(true, time.Since(start).Milliseconds(), ""), nil
}

// buildDNSQuery 构造一个最小的 A 记录查询报文（RFC 1035）。
func buildDNSQuery(domain string) []byte {
	buf := make([]byte, 12, 12+len(domain)+6)
	binary.BigEndian.PutUint16(buf[0:], uint16(time.Now().UnixNano()&0xFFFF))
	binary.BigEndian.PutUint16(buf[2:], 0x0100) // 标准查询，期望递归
	binary.BigEndian.PutUint16(buf[4:], 1)      // QDCOUNT

	for _, label := range strings.Split(strings.TrimSuffix(strings.TrimSpace(domain), "."), ".") {
		if label == "" || len(label) > 63 {
			continue
		}
		buf = append(buf, byte(len(label)))
		buf = append(buf, label...)
	}
	buf = append(buf, 0)          // QNAME 结束
	buf = append(buf, 0, 1)       // QTYPE A
	buf = append(buf, 0, 1)       // QCLASS IN
	return buf
}

// GetStats 获取统计信息
func (c *CoreClient) GetStats() *VPNStats {
	c.mu.RLock()
	defer c.mu.RUnlock()

	stats := &VPNStats{
		IsActive:    c.vpnActive,
		ConnectedAt: c.vpnStats.ConnectedAt,
	}
	if c.connManager != nil {
		upload, download := c.connManager.GetTraffic()
		stats.TotalUpload = upload
		stats.TotalDownload = download
	}
	if c.vpnAdapter != nil {
		stats.TotalUpload = c.vpnAdapter.upload.Load()
		stats.TotalDownload = c.vpnAdapter.download.Load()
	}
	return stats
}

// nodesToJSON 将节点列表序列化为 JSON 字符串。
//
// gomobile 不支持导出 []*Struct 类型的返回值/字段，这里把节点列表
// 序列化为 JSON 字符串返回，由移动端（Kotlin/Dart）解析还原。
func (c *CoreClient) nodesToJSON(nodes []*config.NodeInfo) string {
	out := make([]*MobileNodeInfo, 0, len(nodes))
	for _, node := range nodes {
		out = append(out, &MobileNodeInfo{
			ID:       node.ID,
			Name:     node.Name,
			Address:  node.Address,
			Port:     int32(node.Port),
			Location: node.Location,
			Status:   node.Status,
		})
	}
	b, err := json.Marshal(out)
	if err != nil {
		c.log("ERROR", "marshal nodes failed: %v", err)
		return "[]"
	}
	return string(b)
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
