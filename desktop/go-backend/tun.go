package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/xjasonlyu/tun2socks/v2/tunnel/statistic"
)

const (
	tunResolveTimeout = 10 * time.Second
	tunStopTimeout    = 20 * time.Second
)

// tunStatus 是 GET/POST /api/tun 共用的响应契约。
type tunStatus struct {
	Supported     bool   `json:"supported"`
	Platform      string `json:"platform"`
	Enabled       bool   `json:"enabled"`
	Starting      bool   `json:"starting"`
	InterfaceName string `json:"interfaceName"`
	Error         string `json:"error"`
}

type tunRequest struct {
	Enabled bool `json:"enabled"`
}

// tunConfig 只包含 helper 需要的数据，绝不包含代理登录 token。
type tunConfig struct {
	ControlAddress string
	ControlToken   string
	SocksAddress   string
	ServerHost     string
	ServerPort     int
	ServerIPs      []string
}

type tunManager struct {
	opMu sync.Mutex
	mu   sync.Mutex

	helper        *tunHelperProcess
	starting      bool
	interfaceName string
	lastError     string
}

var defaultTunManager tunManager

func validateTunConfig(cfg tunConfig) error {
	if cfg.SocksAddress == "" {
		return errors.New("local SOCKS5 address is required")
	}
	if _, err := net.ResolveTCPAddr("tcp", cfg.SocksAddress); err != nil {
		return fmt.Errorf("invalid local SOCKS5 address: %w", err)
	}
	if cfg.ServerHost == "" {
		return errors.New("proxy server address is required")
	}
	if cfg.ServerPort < 1 || cfg.ServerPort > 65535 {
		return fmt.Errorf("invalid proxy server port %d", cfg.ServerPort)
	}
	if len(cfg.ServerIPs) == 0 {
		return errors.New("no resolved proxy server IPv4 address")
	}
	seen := make(map[string]struct{}, len(cfg.ServerIPs))
	for _, value := range cfg.ServerIPs {
		ip, err := netip.ParseAddr(value)
		if err != nil || !ip.Is4() {
			return fmt.Errorf("invalid proxy server IPv4 address %q", value)
		}
		ip = ip.Unmap()
		if _, ok := seen[ip.String()]; ok {
			return fmt.Errorf("duplicate proxy server IPv4 address %q", value)
		}
		seen[ip.String()] = struct{}{}
	}
	return nil
}

func currentTunConfig() (tunConfig, error) {
	clientMutex.Lock()
	defer clientMutex.Unlock()

	if !isConnected {
		return tunConfig{}, errors.New("proxy must be connected before enabling TUN")
	}
	if lastConnParams == nil {
		return tunConfig{}, errors.New("connected proxy parameters are unavailable")
	}
	if currentSocksPort < 1 || currentSocksPort > 65535 {
		return tunConfig{}, fmt.Errorf("invalid local SOCKS5 port %d", currentSocksPort)
	}

	cfg := tunConfig{
		SocksAddress: localAddr(currentSocksPort),
		ServerHost:   lastConnParams.req.ServerAddress,
		ServerPort:   lastConnParams.req.ServerPort,
	}
	if cfg.ServerHost == "" {
		return tunConfig{}, errors.New("proxy server address is required")
	}
	if cfg.ServerPort < 1 || cfg.ServerPort > 65535 {
		return tunConfig{}, fmt.Errorf("invalid proxy server port %d", cfg.ServerPort)
	}
	return cfg, nil
}

// resolveTunServerIPs 在修改任何系统配置前完成 DNS 解析，避免默认路由切换后回环解析。
func resolveTunServerIPs(host string) ([]string, error) {
	host = strings.TrimSpace(host)
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	}
	if host == "" {
		return nil, errors.New("proxy server address is required")
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap()
		if !ip.Is4() {
			return nil, fmt.Errorf("proxy server %q has no IPv4 address", host)
		}
		return []string{ip.String()}, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), tunResolveTimeout)
	defer cancel()
	addresses, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("resolve proxy server %q: %w", host, err)
	}
	seen := make(map[string]struct{})
	result := make([]string, 0, len(addresses))
	for _, address := range addresses {
		ip, ok := netip.AddrFromSlice(address.IP)
		if !ok {
			continue
		}
		ip = ip.Unmap()
		if !ip.Is4() {
			continue
		}
		value := ip.String()
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("proxy server %q has no IPv4 address", host)
	}
	return result, nil
}

func newTunControlToken() (string, error) {
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		return "", fmt.Errorf("generate TUN control token: %w", err)
	}
	return hex.EncodeToString(value), nil
}

func (m *tunManager) status() tunStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	return tunStatus{
		Supported:     tunSupported,
		Platform:      runtime.GOOS,
		Enabled:       m.helper != nil,
		Starting:      m.starting,
		InterfaceName: m.interfaceName,
		Error:         m.lastError,
	}
}

func (m *tunManager) finishStart(h *tunHelperProcess, interfaceName string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.starting = false
	if err != nil {
		m.helper = nil
		m.interfaceName = ""
		m.lastError = err.Error()
		return
	}
	m.helper = h
	m.interfaceName = interfaceName
	m.lastError = ""
}

func (m *tunManager) start() error {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	m.mu.Lock()
	alreadyEnabled := m.helper != nil
	m.mu.Unlock()
	if alreadyEnabled {
		return nil
	}
	if !tunSupported {
		err := fmt.Errorf("TUN is not supported on %s", runtime.GOOS)
		m.finishStart(nil, "", err)
		return err
	}

	m.mu.Lock()
	m.starting = true
	m.interfaceName = ""
	m.lastError = ""
	m.mu.Unlock()

	cfg, err := currentTunConfig()
	if err == nil {
		cfg.ServerIPs, err = resolveTunServerIPs(cfg.ServerHost)
	}
	if err == nil {
		err = validateTunConfig(cfg)
	}
	if err != nil {
		m.finishStart(nil, "", err)
		return err
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		err = fmt.Errorf("listen for TUN helper control connection: %w", err)
		m.finishStart(nil, "", err)
		return err
	}
	cfg.ControlAddress = listener.Addr().String()
	cfg.ControlToken, err = newTunControlToken()
	if err != nil {
		_ = listener.Close()
		m.finishStart(nil, "", err)
		return err
	}

	h, interfaceName, err := launchTunHelper(cfg, listener)
	if err != nil {
		m.finishStart(nil, "", err)
		return err
	}
	m.finishStart(h, interfaceName, nil)
	// 会话流量从本次启用开始统计
	statistic.DefaultManager.ResetStatistic()
	go m.monitor(h)
	go tunConnectivitySelfCheck()
	addLog("INFO", fmt.Sprintf("TUN enabled on %s", interfaceName))
	return nil
}

// tunConnectivitySelfCheck 在启用后发一个 HTTPS 请求。
// 后端进程的流量此刻已经走 TUN，因此这条日志能区分 DNS 失败、TCP 失败和 HTTPS 失败。
func tunConnectivitySelfCheck() {
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get("https://www.gstatic.com/generate_204")
	if err != nil {
		addLog("WARN", fmt.Sprintf("TUN self-check failed: %v", err))
		return
	}
	defer resp.Body.Close()
	addLog("INFO", fmt.Sprintf("TUN self-check OK (HTTP %d)", resp.StatusCode))
}

func (m *tunManager) monitor(h *tunHelperProcess) {
	var reason string
	select {
	case <-h.exited:
		reason = "TUN helper process exited"
	case <-h.disconnected:
		reason = "TUN helper control connection closed"
		// 连接可能因 helper 收到退出信号而先关闭，给 defer 留出系统回滚时间。
		select {
		case <-h.exited:
		case <-time.After(tunStopTimeout):
		}
	}
	requested := h.stopRequested.Load()
	h.cleanup()

	m.mu.Lock()
	if m.helper == h {
		m.helper = nil
		m.interfaceName = ""
		if !requested {
			m.lastError = reason
		}
	}
	m.mu.Unlock()
	if !requested {
		addLog("ERROR", reason)
	}
}

func (m *tunManager) stop() error {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	m.mu.Lock()
	h := m.helper
	m.mu.Unlock()
	if h == nil {
		m.mu.Lock()
		m.interfaceName = ""
		m.lastError = ""
		m.mu.Unlock()
		return nil
	}

	h.stopRequested.Store(true)
	err := h.stop(tunStopTimeout)
	h.cleanup()

	m.mu.Lock()
	if m.helper == h {
		m.helper = nil
		m.interfaceName = ""
		if err != nil {
			m.lastError = err.Error()
		} else {
			m.lastError = ""
		}
	}
	m.mu.Unlock()
	if err == nil {
		addLog("INFO", "TUN disabled")
	}
	return err
}

func handleTun(w http.ResponseWriter, r *http.Request) {
	setCORSHeaders(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	switch r.Method {
	case http.MethodGet:
		writeJSON(w, defaultTunManager.status())
	case http.MethodPost:
		var req tunRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			status := defaultTunManager.status()
			status.Error = "Invalid request"
			writeJSON(w, status)
			return
		}
		var err error
		if req.Enabled {
			err = defaultTunManager.start()
		} else {
			err = defaultTunManager.stop()
		}
		if err != nil && err.Error() != "" {
			addLog("ERROR", fmt.Sprintf("TUN request failed: %v", err))
		}
		status := defaultTunManager.status()
		if err != nil && status.Error == "" {
			status.Error = err.Error()
		}
		writeJSON(w, status)
	default:
		status := defaultTunManager.status()
		status.Error = "Method not allowed"
		writeJSON(w, status)
	}
}

type tunTrafficStatus struct {
	Active        bool  `json:"active"`
	UploadTotal   int64 `json:"uploadTotal"`
	DownloadTotal int64 `json:"downloadTotal"`
	UploadRate    int64 `json:"uploadRate"`
	DownloadRate  int64 `json:"downloadRate"`
}

// handleTunTraffic 返回 TUN 会话的累计上下行字节和当前速率（字节/秒）。
func handleTunTraffic(w http.ResponseWriter, r *http.Request) {
	setCORSHeaders(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	snapshot := statistic.DefaultManager.Snapshot()
	upRate, downRate := statistic.DefaultManager.Now()
	writeJSON(w, tunTrafficStatus{
		Active:        defaultTunManager.status().Enabled,
		UploadTotal:   snapshot.UploadTotal,
		DownloadTotal: snapshot.DownloadTotal,
		UploadRate:    upRate,
		DownloadRate:  downRate,
	})
}
