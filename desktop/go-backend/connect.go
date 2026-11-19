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

	// exited 由 reapOnExit 在 cmd.Wait() 返回后关闭。
	// 全进程只有 reapOnExit 调用 Wait：其他需要"等进程退出"的路径只等这个 channel，
	// 避免并发 Wait 让第二次调用立即报 "Wait was already called"，
	// 导致旧进程端口还没释放就启动新进程（自动重连失败的根因之一）。
	exited   chan struct{}
	exitOnce sync.Once

	// diagMu 保护退出诊断信息：最后一行输出 + 是否被本地主动终止。
	diagMu     sync.Mutex
	lastOutput string
	killedBy   string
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

	errMsg, timedOut := launchAndWait(req, token, false)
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
// auto 为 true 表示本次调用来自自动重连：此时绝不能把 reconnecting 置 false，
// 否则 startAutoReconnect 会把「自己的重连」误判成「用户已接管」而静默退出。
//
// 锁语义：预检 + 启动阶段持有 clientMutex（串行化并发 connect / 自动重连），
// 之后释放锁等待 stdout 结果。用户手动接管时先释放锁终止残留客户端进程，再重新取锁继续。
func launchAndWait(req ConnectRequest, token string, auto bool) (errMsg string, timedOut bool) {
	clientMutex.Lock()

	// 用户手动接管：终止仍在运行的客户端进程（含正在自动重连的进程），
	// 避免端口被旧进程占用导致新连接失败，也避免旧进程被覆盖后失去跟踪变成孤儿。
	//
	// 这里刻意不用 reconnecting 作条件：handleConnect 在调用本函数之前已经执行过
	// cancelAutoReconnect()，届时 reconnecting 已为 false，判断它会导致接管分支
	// 永远不成立（旧客户端不会被终止）。
	// 自动重连自身（auto=true）不能走这个分支。
	if !auto && !isConnected {
		stale := currentProc
		staleCmd := clientCmd
		if stale != nil || (staleCmd != nil && staleCmd.Process != nil) {
			reconnecting = false
			clientMutex.Unlock()
			if stale != nil {
				stale.terminate("用户手动接管连接", disconnectWaitTimeout)
			} else {
				killProcess(staleCmd)
			}
			clientMutex.Lock()
		}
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
		proc.kill("连接判定超时")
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
	currentProc = proc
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

	return &clientProcess{
		cmd:    cmd,
		stdout: stdout,
		stderr: stderr,
		exited: make(chan struct{}),
	}, ""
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
		p.recordOutput(line)
		level := classifyLogLevel(line)
		if level == "INFO" {
			level = "WARN"
		}
		addLog(level, line)
	}
}

// handleStdoutLine 处理客户端 stdout 的一行。
func (p *clientProcess) handleStdoutLine(line string, req ConnectRequest, result *connectResult) {
	p.recordOutput(line)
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
		p.kill("客户端报告连接失败: " + line)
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
		p.kill("代理端口未就绪")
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

// recordOutput 记录客户端最后一行输出，用于退出时判断本地/远端原因。
func (p *clientProcess) recordOutput(line string) {
	p.diagMu.Lock()
	p.lastOutput = line
	p.diagMu.Unlock()
}

// kill 记录本地终止原因并发送 Kill 信号；不等待退出。
func (p *clientProcess) kill(reason string) {
	if p == nil || p.cmd == nil || p.cmd.Process == nil {
		return
	}
	p.diagMu.Lock()
	if p.killedBy == "" {
		p.killedBy = reason
	}
	p.diagMu.Unlock()
	_ = p.cmd.Process.Kill()
}

// terminate 杀进程并等待 reapOnExit 观察到退出，最多 timeout。
//
// 全进程只有 reapOnExit 调用 cmd.Wait()，这里只等 exited channel。
// 之前的实现会并发再调一次 cmd.Wait()，第二次会立即返回
// "exec: Wait was already called"，导致旧进程端口还没释放就启动新进程，
// 自动重连因此经常失败。
func (p *clientProcess) terminate(reason string, timeout time.Duration) {
	if p == nil || p.cmd == nil || p.cmd.Process == nil {
		return
	}
	p.kill(reason)
	select {
	case <-p.exited:
	case <-time.After(timeout):
		addLog("WARN", fmt.Sprintf("等待客户端进程退出超时（%s），继续后续流程", timeout))
	}
}

// lastOutputLine 返回客户端最后一行输出。
func (p *clientProcess) lastOutputLine() string {
	p.diagMu.Lock()
	defer p.diagMu.Unlock()
	return p.lastOutput
}

// exitDiagnosis 判断退出来源：本地主动终止，还是远端关闭/客户端自行退出。
func (p *clientProcess) exitDiagnosis() (reason, level string) {
	p.diagMu.Lock()
	lastOutput := p.lastOutput
	killedBy := p.killedBy
	p.diagMu.Unlock()

	if killedBy != "" {
		return fmt.Sprintf("本地主动终止（%s）", killedBy), "INFO"
	}

	switch {
	case strings.Contains(lastOutput, "Mux session is closed"):
		return "远端关闭了隧道会话（mux session closed），客户端随之退出", "ERROR"
	case strings.Contains(lastOutput, "Login failed"),
		strings.Contains(lastOutput, "Token authentication failed"):
		return "认证失败导致客户端退出", "ERROR"
	case strings.Contains(lastOutput, "Failed to connect"):
		return "客户端连接节点失败后退出", "ERROR"
	}
	return "客户端自行退出（远端关闭隧道或客户端异常崩溃）", "ERROR"
}

// reapOnExit 在子进程退出后清理连接状态，并记录可诊断的退出信息。
func (p *clientProcess) reapOnExit(result *connectResult) {
	go func() {
		// 唯一一次 cmd.Wait()：既回收进程，也为 terminate() 提供退出信号。
		waitErr := p.cmd.Wait()
		exitCode := -1
		if p.cmd.ProcessState != nil {
			exitCode = p.cmd.ProcessState.ExitCode()
		}
		p.exitOnce.Do(func() { close(p.exited) })

		exitReason, exitLevel := p.exitDiagnosis()
		pid := 0
		if p.cmd.Process != nil {
			pid = p.cmd.Process.Pid
		}
		// 即使是被本地主动终止也记一条：退出码 + 错误 + 来源 + 最后一行输出。
		addLog(exitLevel, fmt.Sprintf(
			"代理客户端进程已退出: pid=%d exitCode=%d waitErr=%v 退出类型=%s 最后输出=%q",
			pid, exitCode, waitErr, exitReason, p.lastOutputLine()))

		clientMutex.Lock()
		// 仅当退出的进程仍是当前连接进程时才清理状态：
		// 用户手动接管或新连接已启动后，旧进程的退出不得误清新连接的状态。
		isCurrent := clientCmd == p.cmd
		wasConnected := isCurrent && isConnected
		if isCurrent {
			if wasConnected {
				lastDisconnectReason = "本地代理进程已退出: " + exitReason
				lastDisconnectKind = "client"
			}
			// 始终清除状态，确保可以重新连接。
			isConnected = false
			currentServer = ""
			currentServerID = ""
			clientCmd = nil
			currentProc = nil
		}
		clientMutex.Unlock()

		if !isCurrent {
			// 旧进程（被接管/已被替换）退出，不触碰新连接状态，也不触发重连。
			return
		}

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
			if kind == "network" {
				lastDisconnectReason = "本地网络不可达，等待网络恢复后自动重连: " + exitReason
			}
			clientMutex.Unlock()
			if kind == "network" {
				addLog("ERROR", "网络连接异常：暂时无法访问服务器，请检查本地网络（网络恢复后会自动重连）")
				addLog("INFO", fmt.Sprintf("自动重连判定: 断开分类=%s 退出类型=%s，进入等待网络恢复", kind, exitReason))
				go startAutoReconnectAfterNetworkRecovery()
			} else {
				addLog("WARN", "本地代理与节点之间的连接已中断，正在自动重连...")
				addLog("INFO", fmt.Sprintf("自动重连判定: 断开分类=%s 退出类型=%s，将使用上次连接参数重试", kind, exitReason))
				go startAutoReconnect()
			}
		}
	}()
}

// updateTokenFromLine 从 "Token refreshed ... new token: xxx" 中取出新 token，
// 同步更新 currentToken 与 lastConnParams.token。
//
// lastConnParams 是自动重连用的参数快照。之前只更新 currentToken 而忘了同步它，
// 导致"客户端自己刷新了 token → Go 后端自动重连仍用过期 token → 服务端拒绝 →
// 前端弹登录过期"的连锁故障（日志可见：自动重连失败: 登录凭证已过期）。
func updateTokenFromLine(line string) {
	_, after, ok := strings.Cut(line, "new token: ")
	if !ok {
		return
	}
	newToken := strings.TrimSpace(strings.Split(after, ",")[0])

	clientMutex.Lock()
	currentToken = newToken
	if lastConnParams != nil {
		lastConnParams.token = newToken
	}
	clientMutex.Unlock()

	addLog("INFO", fmt.Sprintf("Token refreshed, updating stored token: %s (lastConnParams also synced)", maskToken(newToken)))
}

// killProcess 尽力杀掉子进程。Process.Kill 是并发安全的，无需加锁。
func killProcess(cmd *exec.Cmd) {
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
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
