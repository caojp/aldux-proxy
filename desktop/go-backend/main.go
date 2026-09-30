package main

import (
	"bufio"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

type ConnectRequest struct {
	ServerId      string `json:"serverId"`
	ServerName    string `json:"serverName"`
	ServerAddress string `json:"serverAddress"`
	ServerPort    int    `json:"serverPort"`
	ServerWsPath  string `json:"serverWsPath"`
	NodeApiUrl    string `json:"nodeApiUrl"`
	ManagerApiUrl string `json:"managerApiUrl"`
	SocksPort     int    `json:"socksPort"`
	HttpPort      int    `json:"httpPort"`
	ProxyType     string `json:"proxyType"`
}

type ConnectResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

type StatusResponse struct {
	Connected  bool   `json:"connected"`
	ServerName string `json:"serverName"`
}

type LogResponse struct {
	Logs []string `json:"logs"`
}

var (
	clientCmd       *exec.Cmd
	clientMutex     sync.Mutex
	logBuffer       []string
	logMutex        sync.Mutex
	isConnected     bool
	currentServer   string
	currentServerID string
	currentToken    string

	// 当前连接使用的本地端口与远端地址，供健康巡检使用
	currentSocksPort  int
	currentHttpPort   int
	currentProxyType  string
	currentManagerURL string
	// 最近一次断开的原因（用于向前端解释"为什么断了"）
	lastDisconnectReason string

	// SSE subscribers
	sseClients   map[chan string]struct{}
	sseClientsMu sync.Mutex
)

const maxLogs = 500

func maskToken(token string) string {
	if len(token) <= 8 {
		return "******"
	}
	return token[:4] + "..." + token[len(token)-4:]
}

func addLog(level, message string) {
	logMutex.Lock()
	timestamp := time.Now().Format("2006-01-02 15:04:05")
	logEntry := fmt.Sprintf("[%s] [%s] %s", timestamp, level, message)

	logBuffer = append(logBuffer, logEntry)
	if len(logBuffer) > maxLogs {
		logBuffer = logBuffer[1:]
	}
	logMutex.Unlock()

	// Broadcast log entry to all SSE subscribers
	broadcastSSE(fmt.Sprintf(`event: log\ndata: {"level":"%s","message":"%s","timestamp":"%s"}\n\n`,
		level, escapeJSONString(message), timestamp))
}

// escapeJSONString escapes a string for safe embedding inside a JSON string value.
func escapeJSONString(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	s = strings.ReplaceAll(s, "\n", "\\n")
	s = strings.ReplaceAll(s, "\r", "\\r")
	s = strings.ReplaceAll(s, "\t", "\\t")
	return s
}

// broadcastSSE sends an SSE-formatted message to all connected subscribers.
func broadcastSSE(data string) {
	sseClientsMu.Lock()
	defer sseClientsMu.Unlock()
	for ch := range sseClients {
		select {
		case ch <- data:
		default:
			// Drop message if client buffer is full (slow consumer)
		}
	}
}

// statusPayload 生成统一的 status 事件负载。
// 断开时会带上 reason，让前端能告诉用户"为什么断了"。
func statusPayload() string {
	clientMutex.Lock()
	connected := isConnected
	server := currentServer
	reason := ""
	if !connected {
		reason = lastDisconnectReason
	}
	clientMutex.Unlock()

	return fmt.Sprintf(`event: status\ndata: {"connected":%v,"serverName":"%s","reason":"%s"}\n\n`,
		connected, escapeJSONString(server), escapeJSONString(reason))
}

// broadcastStatus pushes the current connection status to all SSE subscribers.
func broadcastStatus() {
	broadcastSSE(statusPayload())
}

func setCORSHeaders(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With")
}

func main() {
	// Allow customizable listen port via -port flag. Default ":18080".
	// Examples: -port :18081  /  -port 18081
	portFlag := flag.String("port", ":18080", "Listen address for the backend API server (e.g. :18080 or 18081)")
	flag.Parse()

	addr := *portFlag
	if !strings.HasPrefix(addr, ":") {
		addr = ":" + addr
	}

	// Initialize SSE subscriber map
	sseClients = make(map[chan string]struct{})

	http.HandleFunc("/api/connect", handleConnect)
	http.HandleFunc("/api/disconnect", handleDisconnect)
	http.HandleFunc("/api/status", handleStatus)
	http.HandleFunc("/api/logs", handleLogs)
	http.HandleFunc("/api/logs/clear", handleClearLogs)
	http.HandleFunc("/api/token", handleToken)
	http.HandleFunc("/api/events", handleSSE)

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		setCORSHeaders(w)
		if r.URL.Path == "/" {
			w.Write([]byte("Aldux Proxy Desktop Backend"))
		}
	})

	addLog("INFO", fmt.Sprintf("Desktop backend API server started on %s", strings.TrimPrefix(addr, ":")))
	fmt.Println(fmt.Sprintf("Desktop backend API server started on %s", strings.TrimPrefix(addr, ":")))

	// 启动健康巡检，及时发现"隧道已断但进程还在"的情况
	go startHealthMonitor()

	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-shutdown
		clientMutex.Lock()
		cmd := clientCmd
		clientCmd = nil
		isConnected = false
		clientMutex.Unlock()
		if cmd != nil && cmd.Process != nil {
			addLog("INFO", "Stopping proxy client during backend shutdown")
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		}
		os.Exit(0)
	}()
	if err := http.ListenAndServe(addr, nil); err != nil {
		addLog("ERROR", fmt.Sprintf("Backend listen failed: %v", err))
		fmt.Println(fmt.Sprintf("Backend listen failed: %v", err))
		os.Exit(1)
	}
}

func handleToken(w http.ResponseWriter, r *http.Request) {
	setCORSHeaders(w)

	if r.Method != "GET" {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Method not allowed",
		})
		return
	}

	clientMutex.Lock()
	token := currentToken
	clientMutex.Unlock()

	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"token":   token,
	})
}

func handleConnect(w http.ResponseWriter, r *http.Request) {
	setCORSHeaders(w)

	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}

	if r.Method != "POST" {
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: false,
			Message: "Method not allowed",
		})
		return
	}

	var req ConnectRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: false,
			Message: "Invalid request",
		})
		return
	}

	token := extractBearerToken(r)
	if token == "" {
		token = req.ServerId
	}

	clientMutex.Lock()

	if isConnected {
		addLog("WARN", fmt.Sprintf("Already connected to %s, skipping connection", currentServer))
		clientMutex.Unlock()
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: true,
			Message: "Already connected",
		})
		return
	}

	addLog("INFO", fmt.Sprintf("Starting connection to server: %s (%s:%d)", req.ServerName, req.ServerAddress, req.ServerPort))
	addLog("INFO", fmt.Sprintf("Request parameters: ServerId=%s, ServerName=%s, ServerAddress=%s, ServerPort=%d", req.ServerId, req.ServerName, req.ServerAddress, req.ServerPort))

	// 记录本次连接参数，供健康巡检判断"隧道是否还活着"
	currentSocksPort = req.SocksPort
	currentHttpPort = req.HttpPort
	currentProxyType = req.ProxyType
	lastDisconnectReason = ""
	addLog("INFO", fmt.Sprintf("Request parameters: ServerWsPath=%s, NodeApiUrl=%s, ManagerApiUrl=%s", req.ServerWsPath, req.NodeApiUrl, req.ManagerApiUrl))
	addLog("INFO", fmt.Sprintf("Request parameters: SocksPort=%d, HttpPort=%d", req.SocksPort, req.HttpPort))
	addLog("INFO", fmt.Sprintf("Request parameters: ProxyType=%s", req.ProxyType))
	addLog("INFO", fmt.Sprintf("Token provided: %s", maskToken(token)))

	clientPath := getClientPath()
	if clientPath == "" {
		addLog("ERROR", "Client executable not found")
		clientMutex.Unlock()
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: false,
			Message: "Client executable not found",
		})
		return
	}

	managerUrl := req.ManagerApiUrl
	if managerUrl == "" {
		managerUrl = "https://www.aldus.cn:8443"
	}
	currentManagerURL = managerUrl

	addLog("INFO", fmt.Sprintf("Using client executable: %s", clientPath))

	if !isPortAvailable(req.SocksPort) {
		addLog("ERROR", fmt.Sprintf("SOCKS5 port %d is already in use", req.SocksPort))
		clientMutex.Unlock()
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: false,
			Message: fmt.Sprintf("SOCKS5 port %d is already in use", req.SocksPort),
		})
		return
	}
	if !isPortAvailable(req.HttpPort) {
		addLog("ERROR", fmt.Sprintf("HTTP port %d is already in use", req.HttpPort))
		clientMutex.Unlock()
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: false,
			Message: fmt.Sprintf("HTTP port %d is already in use", req.HttpPort),
		})
		return
	}

	addLog("INFO", fmt.Sprintf("Building client command: %s -manager %s -node %s -socks :%d -http :%d -proxy-type %s -tls-skip-verify",
		filepath.Base(clientPath), managerUrl, req.ServerId, req.SocksPort, req.HttpPort, req.ProxyType))

	cmd := exec.Command(
		clientPath,
		"-manager", managerUrl,
		"-node", req.ServerId,
		"-socks", fmt.Sprintf(":%d", req.SocksPort),
		"-http", fmt.Sprintf(":%d", req.HttpPort),
		"-proxy-type", req.ProxyType,
		"-tls-skip-verify",
	)
	cmd.Env = append(os.Environ(), "ALDUX_PROXY_TOKEN="+token)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		addLog("ERROR", fmt.Sprintf("Failed to create stdout pipe: %v", err))
		clientMutex.Unlock()
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: false,
			Message: fmt.Sprintf("Failed to start client: %v", err),
		})
		return
	}

	stderr, err := cmd.StderrPipe()
	if err != nil {
		addLog("ERROR", fmt.Sprintf("Failed to create stderr pipe: %v", err))
		clientMutex.Unlock()
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: false,
			Message: fmt.Sprintf("Failed to start client: %v", err),
		})
		return
	}

	if err := cmd.Start(); err != nil {
		addLog("ERROR", fmt.Sprintf("Failed to start client: %v", err))
		clientMutex.Unlock()
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: false,
			Message: fmt.Sprintf("Failed to start client: %v", err),
		})
		return
	}

	addLog("INFO", fmt.Sprintf("Client process started successfully, PID: %d", cmd.Process.Pid))

	clientCmd = cmd
	connected := false
	connectionError := ""

	addLog("INFO", "Waiting for client to connect (timeout: 30 seconds)...")

	clientMutex.Unlock()

	scanner := bufio.NewScanner(stdout)
	scanDone := make(chan struct{})

	go func() {
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line != "" {
				// 根据内容自动判断日志级别
				level := classifyLogLevel(line)
				addLog(level, line)
				if !connected {
					if strings.Contains(line, "Connected") && (strings.Contains(line, "successfully") || strings.Contains(line, "to node")) {
						addLog("INFO", fmt.Sprintf("Connection success detected for line: %s", line))

						addLog("INFO", fmt.Sprintf("Waiting for SOCKS5 port %d and HTTP port %d to be ready...", req.SocksPort, req.HttpPort))

						socksReady := waitForPort(req.SocksPort, 5*time.Second)
						httpReady := waitForPort(req.HttpPort, 5*time.Second)

						if socksReady && httpReady {
							addLog("INFO", fmt.Sprintf("SOCKS5 port %d and HTTP port %d are ready", req.SocksPort, req.HttpPort))
							connected = true
							clientMutex.Lock()
							isConnected = true
							currentServer = req.ServerName
							currentServerID = req.ServerId
							clientMutex.Unlock()
							broadcastStatus()

						} else {
							// Ports not ready → treat as hard failure, kill the half-started
							// client and make sure no system proxy is left pointing at it.
							addLog("ERROR", fmt.Sprintf("Proxy ports not ready: SOCKS5=%v, HTTP=%v", socksReady, httpReady))
							connectionError = "Proxy ports failed to start listening"
							// Do NOT set mutex isConnected=true; kill process and signal failure.
							if cmd.Process != nil {
								addLog("WARN", "Killing proxy client due to ports-not-ready failure")
								_ = cmd.Process.Kill()
							}
							// connected=true below is only used to exit the outer ticker loop ASAP
							// (will return success=false because connectionError != "").
							connected = true
						}
					}
					if strings.Contains(line, "Login failed") ||
						strings.Contains(line, "Token authentication failed") ||
						strings.Contains(line, "Failed to connect") ||
						strings.Contains(line, "Please provide -token") {
						connectionError = line
						// Auth / hard connect failure: rollback any proxy state, kill process.
						// Mutex isConnected is intentionally left false (we never set it above).
						if cmd.Process != nil {
							addLog("WARN", "Killing proxy client due to connection failure: "+line)
							_ = cmd.Process.Kill()
						}
						// Break the outer ticker loop early so we return a clear failure.
						connected = true
					}
				}
				if strings.Contains(line, "Token refreshed") {
					parts := strings.SplitN(line, "new token: ", 2)
					if len(parts) > 1 {
						newToken := strings.TrimSpace(strings.Split(parts[1], ",")[0])
						clientMutex.Lock()
						currentToken = newToken
						clientMutex.Unlock()
						addLog("INFO", fmt.Sprintf("Token refreshed, updating stored token: %s", maskToken(newToken)))
					}
				}
			}
		}
		close(scanDone)
	}()

	stderrScanner := bufio.NewScanner(stderr)
	go func() {
		for stderrScanner.Scan() {
			line := strings.TrimSpace(stderrScanner.Text())
			if line != "" {
				level := classifyLogLevel(line)
				// stderr 默认至少为 WARN
				if level == "INFO" {
					level = "WARN"
				}
				addLog(level, line)
			}
		}
	}()

	go func() {
		cmd.Wait()
		clientMutex.Lock()
		wasConnected := isConnected
		if !connected {
			connectionError = "Client process exited unexpectedly"
		}
		if wasConnected {
			addLog("WARN", "Client process exited unexpectedly while connected")
			lastDisconnectReason = "本地代理进程已退出"
		}
		// 始终清除状态，确保可以重新连接
		isConnected = false
		currentServer = ""
		currentServerID = ""
		clientCmd = nil
		clientMutex.Unlock()
		broadcastStatus()
		addLog("INFO", "Client process exited")
	}()

	timeout := time.After(30 * time.Second)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-scanDone:
			if connectionError != "" {
				addLog("ERROR", fmt.Sprintf("Connection failed: %s", connectionError))
				json.NewEncoder(w).Encode(ConnectResponse{
					Success: false,
					Message: connectionError,
				})
			} else if connected {
				addLog("INFO", "Proxy client connected successfully")
				json.NewEncoder(w).Encode(ConnectResponse{
					Success: true,
					Message: "Connected successfully",
				})
			}
			return
		case <-timeout:
			addLog("ERROR", "Connection timeout after 30 seconds")
			if cmd.Process != nil {
				cmd.Process.Kill()
			}
			json.NewEncoder(w).Encode(ConnectResponse{
				Success: false,
				Message: "Connection timeout",
			})
			return
		case <-ticker.C:
			if connected {
				if connectionError != "" {
					addLog("ERROR", fmt.Sprintf("Connection failed: %s", connectionError))
					json.NewEncoder(w).Encode(ConnectResponse{
						Success: false,
						Message: connectionError,
					})
				} else {
					addLog("INFO", "Proxy client connected successfully")
					json.NewEncoder(w).Encode(ConnectResponse{
						Success: true,
						Message: "Connected successfully",
					})
				}
				return
			}
		}
	}
}

func handleDisconnect(w http.ResponseWriter, r *http.Request) {
	setCORSHeaders(w)

	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}

	// Try to acquire the mutex without blocking.  If handleConnect is
	// currently holding it (e.g. process startup phase), we still need to
	// kill the client process and restore the proxy — the user wants to
	// terminate NOW, not after connect finishes.
	locked := clientMutex.TryLock()

	// Snapshot the client command pointer so we can kill it without holding
	// the mutex during Wait() (which could block and deadlock with connect).
	localCmd := clientCmd
	if !locked && localCmd != nil {
		// Mutex is held by handleConnect — still try to kill the process
		// directly.  Process.Kill is safe to call from another goroutine.
		addLog("WARN", "Disconnect called while connect is in progress, force-killing client process")
	}

	if localCmd != nil && localCmd.Process != nil {
		addLog("INFO", "Disconnecting client...")
		localCmd.Process.Kill()
		// Wait WITHOUT holding the mutex so handleConnect's goroutine can
		// also observe the exit.  Use a short timeout to avoid hanging.
		done := make(chan struct{})
		go func() {
			localCmd.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			addLog("WARN", "Client process Wait() timed out during disconnect")
		}
	}

	if locked {
		clientCmd = nil
		isConnected = false
		currentServer = ""
		currentServerID = ""
		lastDisconnectReason = ""
		clientMutex.Unlock()
	}
	// Even if we didn't get the lock, the cmd.Wait() goroutine in
	// handleConnect will clean up isConnected/clientCmd when the killed
	// process exits.

	broadcastStatus()
	addLog("INFO", "Client disconnected successfully")
	json.NewEncoder(w).Encode(ConnectResponse{
		Success: true,
		Message: "Disconnected",
	})
}

// classifyLogLevel 根据日志内容自动判断级别
func classifyLogLevel(line string) string {
	upper := strings.ToUpper(line)
	// ERROR 级别：包含错误、失败、异常等关键词
	if strings.Contains(upper, "ERROR") || strings.Contains(upper, "FAILED") ||
		strings.Contains(upper, "FAIL") || strings.Contains(upper, "PANIC") ||
		strings.Contains(upper, "UNSUPPORTED") || strings.Contains(upper, "REFUSED") ||
		strings.Contains(upper, "TIMEOUT") || strings.Contains(upper, "CONNECTION LOST") ||
		strings.Contains(upper, "NOT FOUND") || strings.Contains(upper, "CANNOT") ||
		strings.Contains(upper, "UNABLE TO") || strings.Contains(upper, "EXCEPTION") {
		return "ERROR"
	}
	// WARN 级别：包含警告、意外退出等
	if strings.Contains(upper, "WARN") || strings.Contains(upper, "UNEXPECTED") ||
		strings.Contains(upper, "ALREADY IN USE") || strings.Contains(upper, "DEPRECATED") {
		return "WARN"
	}
	return "INFO"
}

func handleStatus(w http.ResponseWriter, r *http.Request) {
	setCORSHeaders(w)

	clientMutex.Lock()
	connected := isConnected
	server := currentServer
	clientMutex.Unlock()

	json.NewEncoder(w).Encode(StatusResponse{
		Connected:  connected,
		ServerName: server,
	})
}

func handleLogs(w http.ResponseWriter, r *http.Request) {
	setCORSHeaders(w)

	logMutex.Lock()
	logs := make([]string, len(logBuffer))
	copy(logs, logBuffer)
	logMutex.Unlock()

	json.NewEncoder(w).Encode(LogResponse{
		Logs: logs,
	})
}

func handleClearLogs(w http.ResponseWriter, r *http.Request) {
	setCORSHeaders(w)

	logMutex.Lock()
	logBuffer = logBuffer[:0]
	logMutex.Unlock()

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]bool{"success": true})
}

// handleSSE implements Server-Sent Events streaming of connection status
// and log entries.  Clients connect via GET /api/events and receive
// "event: status" / "event: log" frames in real time.
func handleSSE(w http.ResponseWriter, r *http.Request) {
	setCORSHeaders(w)

	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported", http.StatusInternalServerError)
		return
	}

	// Set SSE headers
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	// Register subscriber channel (buffered to avoid dropping on slow consumers)
	msgCh := make(chan string, 64)
	sseClientsMu.Lock()
	sseClients[msgCh] = struct{}{}
	sseClientsMu.Unlock()

	// Send initial status snapshot so the UI renders immediately on connect.
	fmt.Fprint(w, statusPayload())
	flusher.Flush()

	// Keep the connection alive with periodic heartbeats (browsers may
	// close idle SSE connections after ~30-60s).
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	defer func() {
		sseClientsMu.Lock()
		delete(sseClients, msgCh)
		sseClientsMu.Unlock()
		close(msgCh)
	}()

	for {
		select {
		case <-r.Context().Done():
			return
		case msg, ok := <-msgCh:
			if !ok {
				return
			}
			fmt.Fprint(w, msg)
			flusher.Flush()
		case <-heartbeat.C:
			fmt.Fprint(w, ": heartbeat\n\n")
			flusher.Flush()
		}
	}
}

func extractBearerToken(r *http.Request) string {
	auth := r.Header.Get("Authorization")
	if strings.HasPrefix(auth, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
	}
	return ""
}

func isPortAvailable(port int) bool {
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return false
	}
	l.Close()
	return true
}

func waitForPort(port int, timeout time.Duration) bool {
	start := time.Now()
	for time.Since(start) < timeout {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 100*time.Millisecond)
		if err == nil {
			conn.Close()
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

// ========================================================================
// 健康巡检
//
// 只靠"子进程退出"判断断开是不够的：系统休眠、切换网络、节点重启
// 都可能让隧道失效，但客户端进程仍在运行，UI 会一直显示"已连接"。
// 这里定期做三层检查：进程存活 → 本地端口监听 → 穿透探测。
// 任一失败并连续出现，就置为断开并通过 SSE 上报 reason。
// ========================================================================

func portListening(port int) bool {
	if port <= 0 {
		return true
	}
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 800*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// probeThroughProxy 通过本地 HTTP 代理访问远端健康检查接口。
// 能成功说明"本地 → 节点 → 服务端"整条链路可用。
// 无法探测时返回 true（不作为失败依据，避免误报）。
func probeThroughProxy(httpPort int, target string) bool {
	if httpPort <= 0 || target == "" {
		return true
	}
	proxyURL, err := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", httpPort))
	if err != nil {
		return true
	}
	transport := &http.Transport{
		Proxy:                 http.ProxyURL(proxyURL),
		TLSClientConfig:       &tls.Config{InsecureSkipVerify: true},
		DialContext:           (&net.Dialer{Timeout: 4 * time.Second}).DialContext,
		ResponseHeaderTimeout: 8 * time.Second,
	}
	client := &http.Client{Transport: transport, Timeout: 12 * time.Second}
	resp, err := client.Get(target)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return true
}

func startHealthMonitor() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	portFailures := 0
	probeFailures := 0
	ticks := 0

	for range ticker.C {
		ticks++

		clientMutex.Lock()
		connected := isConnected
		cmd := clientCmd
		server := currentServer
		socksPort := currentSocksPort
		httpPort := currentHttpPort
		proxyType := currentProxyType
		managerURL := currentManagerURL
		clientMutex.Unlock()

		if !connected {
			portFailures = 0
			probeFailures = 0
			continue
		}

		reason := ""

		// 1) 子进程是否还在运行
		if cmd == nil || cmd.Process == nil {
			reason = "本地代理进程已退出"
		} else if cmd.ProcessState != nil && cmd.ProcessState.Exited() {
			reason = "本地代理进程已退出"
		}

		// 2) 本地代理端口是否还在监听（只看当前代理类型对应的端口）
		if reason == "" {
			if strings.EqualFold(proxyType, "socks5") {
				if !portListening(socksPort) {
					reason = fmt.Sprintf("本地 SOCKS5 端口 %d 已停止监听", socksPort)
				}
			} else {
				if !portListening(httpPort) {
					reason = fmt.Sprintf("本地 HTTP 端口 %d 已停止监听", httpPort)
				}
			}
		}

		if reason == "" {
			portFailures = 0
		} else {
			portFailures++
		}

		// 3) 穿透探测（每 6 个周期 ≈ 30 秒一次）；仅在 HTTP 代理模式下可用
		if reason == "" && ticks%6 == 0 && !strings.EqualFold(proxyType, "socks5") {
			target := ""
			if managerURL != "" {
				target = strings.TrimRight(managerURL, "/") + "/api/health"
			}
			if target != "" && !probeThroughProxy(httpPort, target) {
				probeFailures++
				if probeFailures >= 3 {
					reason = "与节点/服务端的连接已中断（连续探测失败）"
				}
			} else {
				probeFailures = 0
			}
		}

		// 端口/进程异常需连续 2 次、探测失败需连续 3 次才判定断开
		if reason == "" || (portFailures < 2 && probeFailures < 3) {
			continue
		}

		clientMutex.Lock()
		wasConnected := isConnected
		isConnected = false
		lastDisconnectReason = reason
		clientMutex.Unlock()

		if wasConnected {
			addLog("ERROR", fmt.Sprintf("代理连接已中断: %s（节点: %s）", reason, server))
			broadcastStatus()
		}
		portFailures = 0
		probeFailures = 0
	}
}

func getClientPath() string {
	clientName := "aldux-proxy-client"
	if runtime.GOOS == "windows" {
		clientName += ".exe"
	}
	possiblePaths := []string{
		clientName,
		filepath.Join("..", clientName),
		filepath.Join("..", "..", clientName),
		filepath.Join(filepath.Dir(os.Args[0]), clientName),
		filepath.Join(filepath.Dir(os.Args[0]), "..", clientName),
		filepath.Join(filepath.Dir(os.Args[0]), "..", "..", clientName),
	}

	for _, p := range possiblePaths {
		if _, err := os.Stat(p); err == nil {
			absPath, _ := filepath.Abs(p)
			return absPath
		}
	}

	pathEnv := os.Getenv("PATH")
	for _, dir := range filepath.SplitList(pathEnv) {
		fullPath := filepath.Join(dir, clientName)
		if _, err := os.Stat(fullPath); err == nil {
			return fullPath
		}
	}

	return ""
}
