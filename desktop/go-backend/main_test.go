package main

import (
	"os"
	"os/exec"
	"testing"
	"time"
)

// TestMain 复现 main() 对 SSE 订阅表的初始化。
// subscribeSSE 直接写入该 map，nil map 会 panic——生产代码里 main() 在
// ListenAndServe 之前就建好了它，测试必须做同样的事。
func TestMain(m *testing.M) {
	sseClients = make(map[chan string]struct{})
	os.Exit(m.Run())
}

// connGlobals 是连接相关全局状态的一份快照。
// handleConnect / handleDisconnect / 自动重连会写这些包级变量，测试之间必须隔离。
type connGlobals struct {
	cmd          *exec.Cmd
	proc         *clientProcess
	connected    bool
	server       string
	serverID     string
	token        string
	socksPort    int
	httpPort     int
	proxyType    string
	manager      string
	reason       string
	kind         string
	reconnecting bool
	connParams   *connParams
}

func saveConnGlobals() connGlobals {
	clientMutex.Lock()
	defer clientMutex.Unlock()

	return connGlobals{
		cmd:          clientCmd,
		proc:         currentProc,
		connected:    isConnected,
		server:       currentServer,
		serverID:     currentServerID,
		token:        currentToken,
		socksPort:    currentSocksPort,
		httpPort:     currentHttpPort,
		proxyType:    currentProxyType,
		manager:      currentManagerURL,
		reason:       lastDisconnectReason,
		kind:         lastDisconnectKind,
		reconnecting: reconnecting,
		connParams:   lastConnParams,
	}
}

func (g connGlobals) restore() {
	clientMutex.Lock()
	defer clientMutex.Unlock()

	clientCmd = g.cmd
	currentProc = g.proc
	isConnected = g.connected
	currentServer = g.server
	currentServerID = g.serverID
	currentToken = g.token
	currentSocksPort = g.socksPort
	currentHttpPort = g.httpPort
	currentProxyType = g.proxyType
	currentManagerURL = g.manager
	lastDisconnectReason = g.reason
	lastDisconnectKind = g.kind
	reconnecting = g.reconnecting
	lastConnParams = g.connParams
}

// setConnected 直接改写"是否已连接"，供测试构造前置状态。
func setConnected(connected bool, server string) {
	clientMutex.Lock()
	isConnected = connected
	currentServer = server
	clientMutex.Unlock()
}

// resetLogs 清空日志缓冲区，避免测试之间的日志互相干扰。
func resetLogs() {
	logMutex.Lock()
	logBuffer = nil
	logMutex.Unlock()
}

// waitFor 轮询等待条件成立，超时则让测试失败。
// SSE 是异步推送的，断言前必须给它一点时间。
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}
