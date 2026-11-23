package manager

import (
	"aldux-proxy/client/internal/config"
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// APIClient Manager API客户端
type APIClient struct {
	config     *config.Config
	httpClient *http.Client
}

// LoginResponse 登录响应
type LoginResponse struct {
	Success bool       `json:"success"`
	Message string     `json:"message"`
	Data    *LoginData `json:"data"`
}

type LoginData struct {
	Token     string      `json:"token"`
	ExpiresAt int64       `json:"expires_at"`
	UserInfo  *UserInfo   `json:"user_info"`
	Nodes     []*NodeInfo `json:"nodes"`
}

type UserInfo struct {
	ID           uint   `json:"id"`
	Username     string `json:"username"`
	Email        string `json:"email"`
	TrafficTotal int64  `json:"traffic_total"`
	TrafficUsed  int64  `json:"traffic_used"`
	Enabled      bool   `json:"enabled"`
	ExpiresAt    int64  `json:"expires_at"`
}

type NodeInfo struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Address  string `json:"address"`
	Port     int    `json:"port"`
	Location string `json:"location"`
	Status   string `json:"status"`
	WSPath   string `json:"ws_path"`
}

// NewAPIClient 创建API客户端
func NewAPIClient(cfg *config.Config) *APIClient {
	// 配置HTTP客户端
	transport := &http.Transport{}
	if cfg.TLSSkipVerify {
		transport.TLSClientConfig = &tls.Config{
			InsecureSkipVerify: true,
		}
	}

	return &APIClient{
		config: cfg,
		httpClient: &http.Client{
			Timeout:   30 * time.Second,
			Transport: transport,
		},
	}
}

// CaptchaChallenge 滑块验证码挑战数据。
//
// background / slider 为 PNG 的 data URL 或 base64 字符串，移动端直接渲染。
type CaptchaChallenge struct {
	CaptchaID    string `json:"captcha_id"`
	Background   string `json:"background"`
	Slider       string `json:"slider"`
	SliderX      int    `json:"slider_x"`
	SliderY      int    `json:"slider_y"`
	SliderWidth  int    `json:"slider_width"`
	SliderHeight int    `json:"slider_height"`
}

type captchaChallengeResponse struct {
	Success bool             `json:"success"`
	Message string           `json:"message"`
	Data    CaptchaChallenge `json:"data"`
}

type captchaVerifyResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    struct {
		Token string `json:"token"`
	} `json:"data"`
}

// GetSliderCaptcha 获取滑块验证码挑战（背景图 + 拼图块 + 目标位置）。
func (c *APIClient) GetSliderCaptcha() (*CaptchaChallenge, error) {
	getURL := fmt.Sprintf("%s/api/v1/captcha/slider", c.config.ManagerAddress)
	resp, err := c.httpClient.Get(getURL)
	if err != nil {
		return nil, fmt.Errorf("get captcha failed: %w", err)
	}
	defer resp.Body.Close()

	var challenge captchaChallengeResponse
	if err := json.NewDecoder(resp.Body).Decode(&challenge); err != nil {
		return nil, fmt.Errorf("decode captcha failed: %w", err)
	}
	if !challenge.Success || challenge.Data.CaptchaID == "" {
		return nil, fmt.Errorf("get captcha failed: %s", challenge.Message)
	}
	return &challenge.Data, nil
}

// VerifySliderCaptcha 提交滑块位置，返回一次性 captcha token。
func (c *APIClient) VerifySliderCaptcha(captchaID string, sliderX int) (string, error) {
	verifyBody, _ := json.Marshal(map[string]interface{}{
		"captcha_id": captchaID,
		"slider_x":   sliderX,
	})
	verifyURL := fmt.Sprintf("%s/api/v1/captcha/slider/verify", c.config.ManagerAddress)
	verifyResp, err := c.httpClient.Post(verifyURL, "application/json", bytes.NewBuffer(verifyBody))
	if err != nil {
		return "", fmt.Errorf("verify captcha failed: %w", err)
	}
	defer verifyResp.Body.Close()

	var verified captchaVerifyResponse
	if err := json.NewDecoder(verifyResp.Body).Decode(&verified); err != nil {
		return "", fmt.Errorf("decode captcha verify failed: %w", err)
	}
	if !verified.Success || verified.Data.Token == "" {
		return "", fmt.Errorf("verify captcha failed: %s", verified.Message)
	}
	return verified.Data.Token, nil
}

// fetchCaptchaToken 获取并校验滑块验证码，返回登录所需的 captcha_token。
//
// 无交互界面的客户端（CLI / 桌面）直接使用服务端返回的 slider_x 完成校验，
// 拿到一次性 token 后随登录请求提交。
func (c *APIClient) fetchCaptchaToken() (string, error) {
	challenge, err := c.GetSliderCaptcha()
	if err != nil {
		return "", err
	}
	return c.VerifySliderCaptcha(challenge.CaptchaID, challenge.SliderX)
}

// Login 用户登录（内部自动完成滑块验证码）。
func (c *APIClient) Login(username, password string) error {
	captchaToken, err := c.fetchCaptchaToken()
	if err != nil {
		return err
	}
	return c.LoginWithCaptcha(username, password, captchaToken)
}

// LoginWithCaptcha 使用外部传入的 captcha token 登录。
//
// 移动端有自己的滑块 UI，会先调用 GetSliderCaptcha/VerifySliderCaptcha，
// 再把 token 传进来，避免重复生成验证码。
func (c *APIClient) LoginWithCaptcha(username, password, captchaToken string) error {
	url := fmt.Sprintf("%s/api/v1/auth/login", c.config.ManagerAddress)

	reqBody, _ := json.Marshal(map[string]string{
		"username":      username,
		"password":      password,
		"captcha_token": captchaToken,
		"client":        "desktop",
	})

	resp, err := c.httpClient.Post(url, "application/json", bytes.NewBuffer(reqBody))
	if err != nil {
		return fmt.Errorf("login request failed: %w", err)
	}
	defer resp.Body.Close()

	var loginResp LoginResponse
	if err := json.NewDecoder(resp.Body).Decode(&loginResp); err != nil {
		return fmt.Errorf("failed to decode response: %w", err)
	}

	if !loginResp.Success {
		return fmt.Errorf("login failed: %s", loginResp.Message)
	}

	c.config.Token = loginResp.Data.Token
	c.config.TokenExpires = time.Unix(loginResp.Data.ExpiresAt, 0)
	c.config.Username = username

	c.config.UserInfo = &config.UserInfo{
		ID:           loginResp.Data.UserInfo.ID,
		Username:     loginResp.Data.UserInfo.Username,
		Email:        loginResp.Data.UserInfo.Email,
		TrafficTotal: loginResp.Data.UserInfo.TrafficTotal,
		TrafficUsed:  loginResp.Data.UserInfo.TrafficUsed,
		Enabled:      loginResp.Data.UserInfo.Enabled,
		ExpiresAt:    time.Unix(loginResp.Data.UserInfo.ExpiresAt, 0),
	}

	c.config.Nodes = make([]*config.NodeInfo, len(loginResp.Data.Nodes))
	for i, node := range loginResp.Data.Nodes {
		wsPath := node.WSPath
		if wsPath == "" {
			wsPath = "/ws"
		}
		c.config.Nodes[i] = &config.NodeInfo{
			ID:       node.ID,
			Name:     node.Name,
			Address:  node.Address,
			Port:     node.Port,
			Location: node.Location,
			Status:   node.Status,
			WSPath:   wsPath,
		}
	}

	return nil
}

// RefreshToken 刷新Token
func (c *APIClient) RefreshToken() error {
	if c.config.Token == "" {
		return fmt.Errorf("no token to refresh")
	}

	url := fmt.Sprintf("%s/api/v1/auth/refresh", c.config.ManagerAddress)

	req, _ := http.NewRequest("POST", url, nil)
	req.Header.Set("Authorization", "Bearer "+c.config.Token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("refresh request failed: %w", err)
	}
	defer resp.Body.Close()

	var refreshResp struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
		Data    struct {
			Token     string `json:"token"`
			ExpiresAt int64  `json:"expires_at"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&refreshResp); err != nil {
		return fmt.Errorf("failed to decode response: %w", err)
	}

	if !refreshResp.Success {
		return fmt.Errorf("refresh failed: %s", refreshResp.Message)
	}

	c.config.Token = refreshResp.Data.Token
	c.config.TokenExpires = time.Unix(refreshResp.Data.ExpiresAt, 0)

	return nil
}

// InitWithToken 使用已有 Token 初始化会话（跳过密码登录）
func (c *APIClient) InitWithToken(token string) error {
	if token == "" {
		return fmt.Errorf("token is required")
	}
	c.config.Token = token

	if _, err := c.GetProfile(); err != nil {
		return fmt.Errorf("token validation failed: %w", err)
	}
	if _, err := c.GetUserNodes(); err != nil {
		return fmt.Errorf("failed to fetch nodes: %w", err)
	}
	if c.config.TokenExpires.IsZero() {
		c.config.TokenExpires = time.Now().Add(24 * time.Hour)
	}
	return nil
}

// GetUserNodes 获取当前用户可用节点
func (c *APIClient) GetUserNodes() ([]*config.NodeInfo, error) {
	if c.config.Token == "" {
		return nil, fmt.Errorf("not logged in")
	}

	url := fmt.Sprintf("%s/api/v1/user/nodes", c.config.ManagerAddress)

	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+c.config.Token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("get user nodes request failed: %w", err)
	}
	defer resp.Body.Close()

	var nodesResp struct {
		Success bool        `json:"success"`
		Message string      `json:"message"`
		Data    []*NodeInfo `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&nodesResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	if !nodesResp.Success {
		return nil, fmt.Errorf("get user nodes failed: %s", nodesResp.Message)
	}

	c.config.Nodes = make([]*config.NodeInfo, len(nodesResp.Data))
	for i, node := range nodesResp.Data {
		wsPath := node.WSPath
		if wsPath == "" {
			wsPath = "/ws"
		}
		c.config.Nodes[i] = &config.NodeInfo{
			ID:       node.ID,
			Name:     node.Name,
			Address:  node.Address,
			Port:     node.Port,
			Location: node.Location,
			Status:   node.Status,
			WSPath:   wsPath,
		}
	}

	return c.config.Nodes, nil
}

// GetNodes 获取节点列表
func (c *APIClient) GetNodes() ([]*config.NodeInfo, error) {
	if c.config.Token == "" {
		return nil, fmt.Errorf("not logged in")
	}

	url := fmt.Sprintf("%s/api/v1/nodes/online", c.config.ManagerAddress)

	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+c.config.Token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("get nodes request failed: %w", err)
	}
	defer resp.Body.Close()

	var nodesResp struct {
		Success bool        `json:"success"`
		Message string      `json:"message"`
		Data    []*NodeInfo `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&nodesResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	if !nodesResp.Success {
		return nil, fmt.Errorf("get nodes failed: %s", nodesResp.Message)
	}

	c.config.Nodes = make([]*config.NodeInfo, len(nodesResp.Data))
	for i, node := range nodesResp.Data {
		wsPath := node.WSPath
		if wsPath == "" {
			wsPath = "/ws"
		}
		c.config.Nodes[i] = &config.NodeInfo{
			ID:       node.ID,
			Name:     node.Name,
			Address:  node.Address,
			Port:     node.Port,
			Location: node.Location,
			Status:   node.Status,
			WSPath:   wsPath,
		}
	}

	return c.config.Nodes, nil
}

// GetProfile 获取用户信息
func (c *APIClient) GetProfile() (*config.UserInfo, error) {
	if c.config.Token == "" {
		return nil, fmt.Errorf("not logged in")
	}

	url := fmt.Sprintf("%s/api/v1/user/profile", c.config.ManagerAddress)

	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+c.config.Token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("get profile request failed: %w", err)
	}
	defer resp.Body.Close()

	var profileResp struct {
		Success bool      `json:"success"`
		Message string    `json:"message"`
		Data    *UserInfo `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&profileResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	if !profileResp.Success {
		return nil, fmt.Errorf("get profile failed: %s", profileResp.Message)
	}

	c.config.UserInfo = &config.UserInfo{
		ID:           profileResp.Data.ID,
		Username:     profileResp.Data.Username,
		Email:        profileResp.Data.Email,
		TrafficTotal: profileResp.Data.TrafficTotal,
		TrafficUsed:  profileResp.Data.TrafficUsed,
		Enabled:      profileResp.Data.Enabled,
		ExpiresAt:    time.Unix(profileResp.Data.ExpiresAt, 0),
	}

	return c.config.UserInfo, nil
}

// ChangePassword 修改密码
func (c *APIClient) ChangePassword(oldPassword, newPassword string) error {
	if c.config.Token == "" {
		return fmt.Errorf("not logged in")
	}

	url := fmt.Sprintf("%s/api/v1/user/password", c.config.ManagerAddress)

	reqBody, _ := json.Marshal(map[string]string{
		"old_password": oldPassword,
		"new_password": newPassword,
	})

	req, _ := http.NewRequest("POST", url, bytes.NewBuffer(reqBody))
	req.Header.Set("Authorization", "Bearer "+c.config.Token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("change password request failed: %w", err)
	}
	defer resp.Body.Close()

	var changeResp struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&changeResp); err != nil {
		return fmt.Errorf("failed to decode response: %w", err)
	}

	if !changeResp.Success {
		return fmt.Errorf("change password failed: %s", changeResp.Message)
	}

	return nil
}

// IsTokenExpired 检查Token是否过期
func (c *APIClient) IsTokenExpired() bool {
	return time.Now().After(c.config.TokenExpires.Add(-5 * time.Minute))
}

// AppVersionInfo 移动端版本信息（字段名与移动端 JSON 解析保持一致）。
type AppVersionInfo struct {
	Current     string `json:"current"`
	Latest      string `json:"latest"`
	HasUpdate   bool   `json:"hasUpdate"`
	DownloadURL string `json:"downloadUrl"`
	Notes       string `json:"notes"`
	ReleasedAt  string `json:"releasedAt"`
}

// GetAppVersion 查询服务端发布的最新移动端版本，并与 currentVersion 比较。
func (c *APIClient) GetAppVersion(currentVersion string) (*AppVersionInfo, error) {
	url := fmt.Sprintf("%s/api/v1/app/version", c.config.ManagerAddress)
	resp, err := c.httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("check update failed: %w", err)
	}
	defer resp.Body.Close()

	var payload struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
		Data    struct {
			Version     string `json:"version"`
			DownloadURL string `json:"download_url"`
			Notes       string `json:"notes"`
			ReleasedAt  string `json:"released_at"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("decode version response failed: %w", err)
	}
	if !payload.Success || payload.Data.Version == "" {
		return nil, fmt.Errorf("check update failed: %s", payload.Message)
	}

	return &AppVersionInfo{
		Current:     currentVersion,
		Latest:      payload.Data.Version,
		HasUpdate:   isNewerVersion(currentVersion, payload.Data.Version),
		DownloadURL: payload.Data.DownloadURL,
		Notes:       payload.Data.Notes,
		ReleasedAt:  payload.Data.ReleasedAt,
	}, nil
}

// isNewerVersion 逐段比较 x.y.z 版本号，latest 大于 current 时返回 true。
//
// 缺失的版本段按 0 处理（1.0 与 1.0.0 视为相同），避免误报更新。
func isNewerVersion(current, latest string) bool {
	currentParts := strings.Split(strings.TrimPrefix(current, "v"), ".")
	latestParts := strings.Split(strings.TrimPrefix(latest, "v"), ".")

	total := len(currentParts)
	if len(latestParts) > total {
		total = len(latestParts)
	}
	for i := 0; i < total; i++ {
		var c, l int
		if i < len(currentParts) {
			fmt.Sscanf(currentParts[i], "%d", &c)
		}
		if i < len(latestParts) {
			fmt.Sscanf(latestParts[i], "%d", &l)
		}
		if l > c {
			return true
		}
		if l < c {
			return false
		}
	}
	return false
}

// StartTokenRefresh 启动自动Token刷新
func (c *APIClient) StartTokenRefresh() chan struct{} {
	stopChan := make(chan struct{})

	go func() {
		// 每30分钟检查一次，或者在Token过期前10分钟刷新
		ticker := time.NewTicker(30 * time.Minute)
		defer ticker.Stop()

		for {
			select {
			case <-stopChan:
				return
			case <-ticker.C:
				// 检查是否需要刷新（剩余时间小于一半时刷新）
				remaining := time.Until(c.config.TokenExpires)
				if remaining < 12*time.Hour {
					if err := c.RefreshToken(); err != nil {
						fmt.Printf("Failed to refresh token: %v\n", err)
					} else {
						fmt.Printf("Token refreshed, new token: %s, expires at: %s\n", c.config.Token, c.config.TokenExpires.Format(time.RFC3339))
					}
				}
			}
		}
	}()

	return stopChan
}
