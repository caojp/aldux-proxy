package main

import (
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"aldux-proxy/client/internal/config"
)

// handlerFunc 让普通函数满足 connHandler。
type handlerFunc func(net.Conn)

func (f handlerFunc) Handle(conn net.Conn) { f(conn) }

func TestSelectNode(t *testing.T) {
	nodes := []*config.NodeInfo{
		{ID: "n1", Name: "Node One"},
		{ID: "n2", Name: "Node Two"},
	}

	t.Run("空 ID 取第一个节点", func(t *testing.T) {
		got, err := selectNode(&config.Config{Nodes: nodes}, "")
		if err != nil {
			t.Fatalf("不应报错: %v", err)
		}
		if got.ID != "n1" {
			t.Errorf("got %q, want %q", got.ID, "n1")
		}
	})

	t.Run("按 ID 命中", func(t *testing.T) {
		got, err := selectNode(&config.Config{Nodes: nodes}, "n2")
		if err != nil {
			t.Fatalf("不应报错: %v", err)
		}
		if got.ID != "n2" {
			t.Errorf("got %q, want %q", got.ID, "n2")
		}
	})

	// 回归用例：旧实现找不到 ID 时会静默回退到第一个节点，连错节点。
	t.Run("ID 未命中应报错而不是静默回退", func(t *testing.T) {
		if _, err := selectNode(&config.Config{Nodes: nodes}, "missing"); err == nil {
			t.Error("未命中的节点 ID 应当报错")
		}
	})

	// 回归用例：旧实现直接索引 cfg.Nodes[0]，空列表会越界 panic。
	t.Run("节点列表为空应报错而不是 panic", func(t *testing.T) {
		if _, err := selectNode(&config.Config{}, ""); err == nil {
			t.Error("节点列表为空时应当报错")
		}
		if _, err := selectNode(&config.Config{}, "n1"); err == nil {
			t.Error("节点列表为空时应当报错")
		}
	})
}

func TestLoadConfigUsesDefaultsAndFlagOverrides(t *testing.T) {
	opts := &options{
		managerAddr:   "http://manager.example:9000",
		socksAddr:     ":11080",
		httpAddr:      ":18080",
		tlsSkipVerify: true,
		caCertFile:    "/tmp/ca.crt",
		username:      "alice",
		password:      "secret",
		nodeID:        "n2",
	}

	cfg, err := loadConfig(opts)
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}

	checks := []struct {
		name string
		got  string
		want string
	}{
		{"ManagerAddress", cfg.ManagerAddress, opts.managerAddr},
		{"SocksAddress", cfg.SocksAddress, opts.socksAddr},
		{"HTTPAddress", cfg.HTTPAddress, opts.httpAddr},
		{"Username", cfg.Username, opts.username},
		{"Password", cfg.Password, opts.password},
		{"SelectedNodeID", cfg.SelectedNodeID, opts.nodeID},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %q, want %q", c.name, c.got, c.want)
		}
	}

	if !cfg.TLSSkipVerify {
		t.Error("TLSSkipVerify 应为 true")
	}
	if cfg.CACertFile != opts.caCertFile {
		t.Errorf("CACertFile = %q, want %q", cfg.CACertFile, opts.caCertFile)
	}
}

func TestLoadConfigFromFileWithFlagOverrides(t *testing.T) {
	// 中和可能存在的同名环境变量，保证用例确定性。
	for _, key := range []string{"MANAGER_ADDRESS", "USERNAME", "PASSWORD", "SOCKS_ADDRESS",
		"HTTP_ADDRESS", "TLS_SKIP_VERIFY", "CA_CERT_FILE", "SELECTED_NODE_ID"} {
		t.Setenv(key, "")
	}

	path := filepath.Join(t.TempDir(), "client.yaml")
	content := `manager:
  address: http://from-file:8080
  username: file-user
  password: file-pass
proxy:
  socks_address: ":21080"
  http_address: ":28080"
tls:
  skip_verify: true
  ca_cert_file: /from/file/ca.crt
connection:
  selected_node_id: file-node
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("写入配置文件失败: %v", err)
	}

	cfg, err := loadConfig(&options{configPath: path})
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}

	if cfg.ManagerAddress != "http://from-file:8080" {
		t.Errorf("ManagerAddress = %q", cfg.ManagerAddress)
	}
	if cfg.Username != "file-user" {
		t.Errorf("Username = %q", cfg.Username)
	}
	if cfg.SocksAddress != ":21080" {
		t.Errorf("SocksAddress = %q", cfg.SocksAddress)
	}
	if !cfg.TLSSkipVerify {
		t.Error("TLSSkipVerify 应为 true")
	}
	if cfg.SelectedNodeID != "file-node" {
		t.Errorf("SelectedNodeID = %q", cfg.SelectedNodeID)
	}

	// 命令行参数必须覆盖文件内容。
	cfg, err = loadConfig(&options{configPath: path, username: "cli-user", nodeID: "cli-node"})
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.Username != "cli-user" {
		t.Errorf("命令行应覆盖文件: Username = %q", cfg.Username)
	}
	if cfg.SelectedNodeID != "cli-node" {
		t.Errorf("命令行应覆盖文件: SelectedNodeID = %q", cfg.SelectedNodeID)
	}
	if cfg.Password != "file-pass" {
		t.Errorf("未指定的项应保留文件值: Password = %q", cfg.Password)
	}
}

func TestLoadConfigReportsMissingFile(t *testing.T) {
	if _, err := loadConfig(&options{configPath: filepath.Join(t.TempDir(), "nope.yaml")}); err == nil {
		t.Error("配置文件不存在时应当报错")
	}
}

// noopForward 供代理启动用例使用：本用例不真正转发流量。
func noopForward(_, _ string) (net.Conn, error) { return nil, nil }

func TestStartProxiesToleratesOneFailure(t *testing.T) {
	// 预先占用一个端口，让其中一个代理启动失败。
	blocker, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("预占端口失败: %v", err)
	}
	defer blocker.Close()

	cfg := &config.Config{
		SocksAddress: blocker.Addr().String(), // 已被占用 → 失败
		HTTPAddress:  "127.0.0.1:0",           // 随机可用端口 → 成功
	}

	// 非严格模式：忽略失败，返回剩下那个可用代理。
	servers, err := startProxies(cfg, noopForward, false)
	if err != nil {
		t.Fatalf("非严格模式不应报错: %v", err)
	}
	if len(servers) != 1 {
		t.Errorf("应只剩 1 个可用代理, got %d", len(servers))
	}
	closeProxies(servers)

	// 严格模式：任一失败即整体失败。
	if _, err := startProxies(cfg, noopForward, true); err == nil {
		t.Error("严格模式下端口被占用应当报错")
	}
}

func TestStartProxiesFailsWhenAllPortsUnavailable(t *testing.T) {
	blocker1, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("预占端口失败: %v", err)
	}
	defer blocker1.Close()

	blocker2, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("预占端口失败: %v", err)
	}
	defer blocker2.Close()

	cfg := &config.Config{
		SocksAddress: blocker1.Addr().String(),
		HTTPAddress:  blocker2.Addr().String(),
	}

	if _, err := startProxies(cfg, noopForward, false); err == nil {
		t.Error("两个端口都不可用时应当报错")
	}
}

func TestProxyServerDispatchesAndStops(t *testing.T) {
	handled := make(chan struct{}, 1)

	ps, err := startProxyServer("Test proxy", "127.0.0.1:0", func(_ string, _ forwardFunc) connHandler {
		return handlerFunc(func(conn net.Conn) {
			_ = conn.Close()
			select {
			case handled <- struct{}{}:
			default:
			}
		})
	}, noopForward)
	if err != nil {
		t.Fatalf("startProxyServer: %v", err)
	}

	addr := ps.listener.Addr().String()

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		ps.Close()
		t.Fatalf("拨号失败: %v", err)
	}
	_ = conn.Close()

	select {
	case <-handled:
	case <-time.After(3 * time.Second):
		ps.Close()
		t.Fatal("入站连接未被分发到代理处理器")
	}

	// Close 之后监听必须停止。
	ps.Close()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		c, err := net.Dial("tcp", addr)
		if err != nil {
			return // 已停止监听
		}
		_ = c.Close()
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("Close 之后仍能建立连接，监听未停止")
}

func TestCloseProxiesHandlesNilEntries(t *testing.T) {
	// Close 是空实现安全的，收尾路径可能包含零值条目。
	closeProxies([]*proxyServer{nil, {}})
}
