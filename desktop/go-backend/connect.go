package main

// 连接流程
//
// handleConnect 原来是单文件里最长的函数（311 行），并且把三件事揉在一起：
// 参数校验、子进程生命周期、以及"从 stdout 里判断连接是否成功"。
// 更严重的是，它用两个裸的局部变量（connected / connectionError）在
// **三个 goroutine 之间**传递结果，既没有同步，也构成数据竞争。
//
// 这里拆成：
//   - connectResult     跨 goroutine 传递连接结果（带锁，"先到先得"）
//   - handleConnect     编排：校验 → 预检 → 启动 → 等结果 → 响应
//   - launchClient      构造并启动子进程，接好 stdout/stderr
//   - watchStdout       逐行解析 stdout，判定连接成功/失败
//   - reapOnExit        进程退出后的状态清理

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// connectResult 在 handleConnect 的多个 goroutine 之间传递"连接结果是否已确定"。
//
// 语义是"先到先得"：settle 的第一次调用生效，之后全部是空操作。
// 这正好覆盖了旧代码里 `if !connected { connectionError = ... }` 的意图，
// 但不再有数据竞争。
type connectResult struct {
	mu      sync.Mutex
	settled bool
	errMsg  string // 空字符串表示成功
}

// settle 记录最终结果。返回 true 表示本次调用是第一个到的。
func (c *connectResult) settle(errMsg string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.settled {
		return false
	}
	c.settled = true
	c.errMsg = errMsg
	return true
}

// snapshot 读取当前结果。
func (c *connectResult) snapshot() (settled bool, errMsg string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.settled, c.errMsg
}

// clientProcess 是一次代理客户端子进程的运行句柄。
// 把 cmd 与两条输出管道绑在一起，避免在函数之间传四个返回值。
type clientProcess struct {
	cmd    *exec.Cmd
	stdout io.ReadCloser
	stderr io.ReadCloser
}

// connParams 是"上次成功连接"的完整参数，供健康巡检触发自动重连时复用。
// 在 confirmPortsReady 判定连接成功时保存。
type connParams struct {
	req   ConnectRequest
	token string
}

// handleConnect 处理一次连接请求：校验 → 预检 → 启动客户端 → 等待结果 → 响应。
func handleConnect(w http.ResponseWriter, r *http.Request) {
	setCORSHeaders(w)

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}
	if r.Method != http.MethodPost {
		writeConnectResult(w, false, "Method not allowed")
		return
	}

	var req ConnectRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeConnectResult(w, false, "Invalid request")
		return
	}

	token := extractBearerToken(r)
	if token == "" {
		token = req.ServerId
	}

	// 用户手动发起连接 → 取消可能正在进行的自动重连
	cancelAutoReconnect()

	// 已连接时直接短路（保持原有语义；launchAndWait 内部仍有兜底检查）
	clientMutex.Lock()
	alreadyConnected := isConnected
	alreadyServer := currentServer
	clientMutex.Unlock()
	if alreadyConnected {
		addLog("WARN", fmt.Sprintf("Already connected to %s, skipping connection", alreadyServer))
		writeConnectResult(w, true, "Already connected")
		return
	}

	errMsg, timedOut := launchAndWait(req, token)
	if timedOut {
		addLog("ERROR", fmt.Sprintf("Connection timeout after %d seconds", int(connectTimeout.Seconds())))
		writeConnectResult(w, false, "Connection timeout")
		return
	}
	if errMsg != "" {
		addLog("ERROR", fmt.Sprintf("Connection failed: %s", errMsg))
		writeConnectResult(w, false, errMsg)
		return
	}

	addLog("INFO", "Proxy client connected successfully")
	writeConnectResult(w, true, "Connected successfully")
}

// launchAndWait 完成"启动客户端并等待连接结果"的完整流程，
// 供手动连接（handleConnect）与自动重连（startAutoReconnect）共用。
// 返回 errMsg 为空表示成功；timedOut 为 true 表示超过 connectTimeout 仍未判定。
//
// 锁语义：预检 + 启动阶段持有 clientMutex（串行化并发 connect / 自动重连），
// 之后释放锁等待 stdout 结果。用户手动接管时会在锁内终止正在重连的进程。
func launchAndWait(req ConnectRequest, token string) (errMsg string, timedOut bool) {
	clientMutex.Lock()

	// 用户手动接管：终止正在自动重连的客户端进程，避免端口被旧进程占用导致启动失败。
	if reconnecting && clientCmd != nil && clientCmd.Process != nil {
		reconnecting = false
		stale := clientCmd
		clientMutex.Unlock()
		terminateProcess(stale, disconnectWaitTimeout)
		clientMutex.Lock()
	}

	if isConnected {
		server := currentServer
		clientMutex.Unlock()
		addLog("WARN", fmt.Sprintf("Already connected to %s, skipping connection", server))
		return "", false
	}

	if token != "" {
		// 记录本次连接 token：连接成功后保存进 lastConnParams，供自动重连使用。
		currentToken = token
	}
	logConnectRequest(req, token)

	proc, perr := prepareAndLaunch(req, token)
	if perr != "" {
		addLog("ERROR", perr)
		clientMutex.Unlock()
		return perr, false
	}
	clientMutex.Unlock()

	result := &connectResult{}
	addLog("INFO", fmt.Sprintf("Waiting for client to connect (timeout: %d seconds)...", int(connectTimeout.Seconds())))

	scanDone := proc.watchStdout(req, result)
	proc.reapOnExit(result)

	errMsg, timedOut = waitForConnectResult(result, scanDone, time.After(connectTimeout))
	if timedOut {
		// 超时未判定：杀掉半启动的客户端，避免残留进程占用端口。
		addLog("ERROR", fmt.Sprintf("Connection timeout after %d seconds", int(connectTimeout.Seconds())))
		killProcess(proc.cmd)
	}
	return errMsg, timedOut
}

// prepareAndLaunch 在持有 clientMutex 的前提下完成启动前检查并拉起子进程。
// 返回非空 errMsg 表示失败——调用方负责响应并释放锁（见 failConnectPreflight）。
//
// 副作用：成功时会把 currentManagerURL 与 clientCmd 写成新值。
func prepareAndLaunch(req ConnectRequest, token string) (*clientProcess, string) {
	clientPath := getClientPath()
	if clientPath == "" {
		return nil, "Client executable not found"
	}

	managerURL := req.ManagerApiUrl
	if managerURL == "" {
		managerURL = defaultManagerURL
	}
	currentManagerURL = managerURL
	addLog("INFO", fmt.Sprintf("Using client executable: %s", clientPath))

	if errMsg := checkPortsAvailable(req.SocksPort, req.HttpPort); errMsg != "" {
		return nil, errMsg
	}

	proc, errMsg := launchClient(clientPath, managerURL, token, req)
	if errMsg != "" {
		return nil, errMsg
	}

	addLog("INFO", fmt.Sprintf("Client process started successfully, PID: %d", proc.cmd.Process.Pid))
	clientCmd = proc.cmd
	return proc, ""
}

// waitForConnectResult 等待连接结果落定。
// 三种出口：stdout 读完、结果被任意一方确定、或超时。
// 返回的 errMsg 为空表示成功；timedOut 为 true 时调用方需要杀掉进程。
func waitForConnectResult(result *connectResult, scanDone <-chan struct{}, timeout <-chan time.Time) (errMsg string, timedOut bool) {
	ticker := time.NewTicker(connectPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-scanDone:
			settled, msg := result.snapshot()
			if !settled {
				// stdout 已结束但没有任何一方给出结论：进程没来得及报告就没了。
				// 旧实现在这种情况下会返回一个空 body，前端 res.json() 直接抛错。
				return "Client process exited before reporting status", false
			}
			return msg, false
		case <-ticker.C:
			if settled, msg := result.snapshot(); settled {
				return msg, false
			}
		case <-timeout:
			return "", true
		}
	}
}

// logConnectRequest 打印本次连接的全部参数，并记录给健康巡检用的运行时状态。
// 调用方需持有 clientMutex。
func logConnectRequest(req ConnectRequest, token string) {
	addLog("INFO", fmt.Sprintf("Starting connection to server: %s (%s:%d)", req.ServerName, req.ServerAddress, req.ServerPort))
	addLog("INFO", fmt.Sprintf("Request parameters: ServerId=%s, ServerName=%s, ServerAddress=%s, ServerPort=%d", req.ServerId, req.ServerName, req.ServerAddress, req.ServerPort))

	// 记录本次连接参数，供健康巡检判断"隧道是否还活着"。
	currentSocksPort = req.SocksPort
	currentHttpPort = req.HttpPort
	currentProxyType = req.ProxyType
	lastDisconnectReason = ""

	addLog("INFO", fmt.Sprintf("Request parameters: ServerWsPath=%s, NodeApiUrl=%s, ManagerApiUrl=%s", req.ServerWsPath, req.NodeApiUrl, req.ManagerApiUrl))
	addLog("INFO", fmt.Sprintf("Request parameters: SocksPort=%d, HttpPort=%d", req.SocksPort, req.HttpPort))
	addLog("INFO", fmt.Sprintf("Request parameters: ProxyType=%s", req.ProxyType))
	addLog("INFO", fmt.Sprintf("Token provided: %s", maskToken(token)))
}

// checkPortsAvailable 确认 SOCKS5 / HTTP 两个本地端口都空闲，返回失败原因。
func checkPortsAvailable(socksPort, httpPort int) string {
	if !isPortAvailable(socksPort) {
		return fmt.Sprintf("SOCKS5 port %d is already in use", socksPort)
	}
	if !isPortAvailable(httpPort) {
		return fmt.Sprintf("HTTP port %d is already in use", httpPort)
	}
	return ""
}

// launchClient 构造并启动代理客户端子进程，接好 stdout/stderr 管道。
// 返回非空 errMsg 时保证没有子进程残留。
//
// 注意：返回值同时用于日志和 HTTP 响应。旧实现里这两处文案不一致
// （日志说 "Failed to create stdout pipe"，响应却说 "Failed to start client"），
// 这里统一成更精确的那一条。渲染层不依赖具体文案。
func launchClient(clientPath, managerURL, token string, req ConnectRequest) (*clientProcess, string) {
	addLog("INFO", fmt.Sprintf("Building client command: %s -manager %s -node %s -socks :%d -http :%d -proxy-type %s -tls-skip-verify",
		filepath.Base(clientPath), managerURL, req.ServerId, req.SocksPort, req.HttpPort, req.ProxyType))

	cmd := exec.Command(
		clientPath,
		"-manager", managerURL,
		"-node", req.ServerId,
		"-socks", fmt.Sprintf(":%d", req.SocksPort),
		"-http", fmt.Sprintf(":%d", req.HttpPort),
		"-proxy-type", req.ProxyType,
		"-tls-skip-verify",
	)
	cmd.Env = append(os.Environ(), "ALDUX_PROXY_TOKEN="+token)

	// 管道必须在 Start 之前接好。
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Sprintf("Failed to create stdout pipe: %v", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Sprintf("Failed to create stderr pipe: %v", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Sprintf("Failed to start client: %v", err)
	}

	return &clientProcess{cmd: cmd, stdout: stdout, stderr: stderr}, ""
}

// watchStdout 启动 stdout/stderr 的读取协程，返回 stdout 读完后的关闭信号。
func (p *clientProcess) watchStdout(req ConnectRequest, result *connectResult) <-chan struct{} {
	go p.watchStderr()

	scanDone := make(chan struct{})
	go func() {
		defer close(scanDone)

		scanner := bufio.NewScanner(p.stdout)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}
			p.handleStdoutLine(line, req, result)
		}
	}()
	return scanDone
}

// watchStderr 把 stderr 的每一行写入日志，级别至少为 WARN。
func (p *clientProcess) watchStderr() {
	scanner := bufio.NewScanner(p.stderr)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		level := classifyLogLevel(line)
		if level == "INFO" {
			level = "WARN"
		}
		addLog(level, line)
	}
}

// handleStdoutLine 处理客户端 stdout 的一行。
func (p *clientProcess) handleStdoutLine(line string, req ConnectRequest, result *connectResult) {
	addLog(classifyLogLevel(line), line)

	// Token 刷新是长期运行的行为：连接判定结束之后仍必须继续处理。
	if strings.Contains(line, "Token refreshed") {
		updateTokenFromLine(line)
	}

	// 连接结果只认第一次。
	if settled, _ := result.snapshot(); settled {
		return
	}

	if isConnectSuccessLine(line) {
		p.confirmPortsReady(line, req, result)
		return
	}
	if isConnectFailureLine(line) {
		result.settle(line)
		addLog("WARN", "Killing proxy client due to connection failure: "+line)
		killProcess(p.cmd)
	}
}

// isConnectSuccessLine 判断这一行是否表示隧道已建立。
func isConnectSuccessLine(line string) bool {
	return strings.Contains(line, "Connected") &&
		(strings.Contains(line, "successfully") || strings.Contains(line, "to node"))
}

// isConnectFailureLine 判断这一行是否表示认证/连接硬失败。
func isConnectFailureLine(line string) bool {
	for _, marker := range []string{
		"Login failed",
		"Token authentication failed",
		"Failed to connect",
		"Please provide -token",
	} {
		if strings.Contains(line, marker) {
			return true
		}
	}
	return false
}

// confirmPortsReady 在客户端自报"已连接"之后，确认本地代理端口真的起来了。
//
// 端口没起来就视为硬失败：杀掉半启动的客户端，避免留下一个指向它的系统代理。
func (p *clientProcess) confirmPortsReady(line string, req ConnectRequest, result *connectResult) {
	addLog("INFO", fmt.Sprintf("Connection success detected for line: %s", line))
	addLog("INFO", fmt.Sprintf("Waiting for SOCKS5 port %d and HTTP port %d to be ready...", req.SocksPort, req.HttpPort))

	socksReady := waitForPort(req.SocksPort, portReadyWait)
	httpReady := waitForPort(req.HttpPort, portReadyWait)

	if !socksReady || !httpReady {
		addLog("ERROR", fmt.Sprintf("Proxy ports not ready: SOCKS5=%v, HTTP=%v", socksReady, httpReady))
		result.settle("Proxy ports failed to start listening")
		addLog("WARN", "Killing proxy client due to ports-not-ready failure")
		killProcess(p.cmd)
		return
	}

	addLog("INFO", fmt.Sprintf("SOCKS5 port %d and HTTP port %d are ready", req.SocksPort, req.HttpPort))

	// 先写共享状态再落定结果：这样外层一旦观察到"已落定"，
	// isConnected 一定已经是 true，不会出现"报成功但状态还是断开"的窗口。
	clientMutex.Lock()
	isConnected = true
	currentServer = req.ServerName
	currentServerID = req.ServerId
	lastConnParams = &connParams{req: req, token: currentToken}
	clientMutex.Unlock()

	result.settle("")
	broadcastStatus()
}

// reapOnExit 在子进程退出后清理连接状态。
func (p *clientProcess) reapOnExit(result *connectResult) {
	go func() {
		_ = p.cmd.Wait()

		clientMutex.Lock()
		// 仅当退出的进程仍是当前连接进程时才清理状态：
		// 用户手动接管或新连接已启动后，旧进程的退出不得误清新连接的状态。
		if clientCmd != p.cmd {
			clientMutex.Unlock()
			return
		}
		wasConnected := isConnected
		if wasConnected {
			lastDisconnectReason = "本地代理进程已退出"
			lastDisconnectKind = "client"
		}
		// 始终清除状态，确保可以重新连接。
		isConnected = false
		currentServer = ""
		currentServerID = ""
		clientCmd = nil
		clientMutex.Unlock()

		// 进程在结果确定之前就退出 → 归因为"意外退出"。
		// 结果已确定时这次调用是空操作（先到先得）。
		result.settle("Client process exited unexpectedly")

		if wasConnected {
			addLog("WARN", "Client process exited unexpectedly while connected")
		}
		broadcastStatus()
		addLog("INFO", "Client process exited")

		// 意外退出（此前已连接）→ 与 markDisconnected 对齐：先判断网络，
		// 网络正常判定为"客户端/隧道掉线"并自动重连；网络问题只记日志（前端弹窗）。
		if wasConnected {
			kind := "client"
			if !diagnoseNetwork(healthProbeTarget(currentManagerURL)) {
				kind = "network"
			}
			clientMutex.Lock()
			lastDisconnectKind = kind
			clientMutex.Unlock()
			if kind == "network" {
				addLog("ERROR", "网络连接异常：无法访问服务器，请检查本地网络（已停止，等网络恢复后手动重试）")
			} else {
				addLog("WARN", "本地代理与节点之间的连接已中断，正在自动重连...")
				go startAutoReconnect()
			}
		}
	}()
}

// updateTokenFromLine 从 "Token refreshed ... new token: xxx" 中取出新 token。
func updateTokenFromLine(line string) {
	_, after, ok := strings.Cut(line, "new token: ")
	if !ok {
		return
	}
	newToken := strings.TrimSpace(strings.Split(after, ",")[0])

	clientMutex.Lock()
	currentToken = newToken
	clientMutex.Unlock()

	addLog("INFO", fmt.Sprintf("Token refreshed, updating stored token: %s", maskToken(newToken)))
}

// killProcess 尽力杀掉子进程。Process.Kill 是并发安全的，无需加锁。
func killProcess(cmd *exec.Cmd) {
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

// terminateProcess 杀掉子进程并等待其退出，最多等待 timeout。
//
// 刻意不持有 clientMutex：让 handleConnect 的 Wait 协程也能观察到退出，
// 否则两个 Wait 会互相阻塞。
func terminateProcess(cmd *exec.Cmd, timeout time.Duration) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()

	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(timeout):
		addLog("WARN", "Client process Wait() timed out during disconnect")
	}
}

// getClientPath 定位代理客户端可执行文件。
// 查找顺序：当前目录 → 上级目录 → 可执行文件所在目录的对应层级 → PATH。
func getClientPath() string {
	clientName := "aldux-proxy-client"
	if runtime.GOOS == "windows" {
		clientName += ".exe"
	}

	exeDir := filepath.Dir(os.Args[0])
	// 相对当前工作目录、以及相对可执行文件所在目录的三种深度。
	relatives := []string{".", "..", filepath.Join("..", "..")}

	candidates := []string{clientName}
	for _, rel := range relatives {
		candidates = append(candidates, filepath.Join(rel, clientName))
	}
	for _, rel := range relatives {
		candidates = append(candidates, filepath.Join(exeDir, rel, clientName))
	}

	for _, p := range candidates {
		if _, err := os.Stat(p); err != nil {
			continue
		}
		if abs, err := filepath.Abs(p); err == nil {
			return abs
		}
		return p
	}

	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		fullPath := filepath.Join(dir, clientName)
		if _, err := os.Stat(fullPath); err == nil {
			return fullPath
		}
	}

	return ""
}
