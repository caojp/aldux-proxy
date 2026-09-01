package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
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
	defer logMutex.Unlock()

	timestamp := time.Now().Format("2006-01-02 15:04:05")
	logEntry := fmt.Sprintf("[%s] [%s] %s", timestamp, level, message)

	logBuffer = append(logBuffer, logEntry)
	if len(logBuffer) > maxLogs {
		logBuffer = logBuffer[1:]
	}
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

	http.HandleFunc("/api/connect", handleConnect)
	http.HandleFunc("/api/disconnect", handleDisconnect)
	http.HandleFunc("/api/status", handleStatus)
	http.HandleFunc("/api/logs", handleLogs)
	http.HandleFunc("/api/logs/clear", handleClearLogs)
	http.HandleFunc("/api/token", handleToken)

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		setCORSHeaders(w)
		if r.URL.Path == "/" {
			w.Write([]byte("Aldux Proxy Desktop Backend"))
		}
	})

	addLog("INFO", fmt.Sprintf("Desktop backend API server started on %s", strings.TrimPrefix(addr, ":")))
	fmt.Println(fmt.Sprintf("Desktop backend API server started on %s", strings.TrimPrefix(addr, ":")))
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

							// 设置系统代理
							// 默认使用 SOCKS5（能处理所有流量类型），除非明确指定 http
							if req.ProxyType == "http" {
								setWindowsProxy(true, req.HttpPort, "http")
							} else {
								setWindowsProxy(true, req.SocksPort, "socks5")
							}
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
							setWindowsProxy(false, 0, "")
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
						setWindowsProxy(false, 0, "")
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
		}
		// 始终清除状态，确保可以重新连接
		isConnected = false
		currentServer = ""
		currentServerID = ""
		clientCmd = nil
		clientMutex.Unlock()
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

	// 禁用系统代理
	setWindowsProxy(false, 0, "")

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
		clientMutex.Unlock()
	}
	// Even if we didn't get the lock, the cmd.Wait() goroutine in
	// handleConnect will clean up isConnected/clientCmd when the killed
	// process exits.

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

// setWindowsProxy 配置 Windows 系统代理
// 统一使用 HTTP 格式（127.0.0.1:port），混合代理端口自动检测 SOCKS5/HTTP 协议
func setWindowsProxy(enabled bool, port int, proxyType string) {
	regBase := `HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings`

	if enabled {
		// 统一使用 HTTP 格式，避免浏览器不识别 socks= 前缀
		proxyServer := fmt.Sprintf("127.0.0.1:%d", port)
		addLog("INFO", fmt.Sprintf("Setting system proxy: %s (type=%s)", proxyServer, proxyType))

		exec.Command("reg", "add", regBase, "/v", "ProxyEnable", "/t", "REG_DWORD", "/d", "1", "/f").Run()
		exec.Command("reg", "add", regBase, "/v", "ProxyServer", "/t", "REG_SZ", "/d", proxyServer, "/f").Run()
		exec.Command("reg", "add", regBase, "/v", "ProxyOverride", "/t", "REG_SZ", "/d", "localhost;127.0.0.1;<local>", "/f").Run()
		// 清理旧的非标准键
		exec.Command("reg", "delete", regBase, "/v", "SocksEnable", "/f").Run()
		exec.Command("reg", "delete", regBase, "/v", "SocksServer", "/f").Run()
	} else {
		addLog("INFO", "Disabling system proxy")
		exec.Command("reg", "add", regBase, "/v", "ProxyEnable", "/t", "REG_DWORD", "/d", "0", "/f").Run()
		exec.Command("reg", "add", regBase, "/v", "ProxyServer", "/t", "REG_SZ", "/d", "", "/f").Run()
		exec.Command("reg", "delete", regBase, "/v", "SocksEnable", "/f").Run()
		exec.Command("reg", "delete", regBase, "/v", "SocksServer", "/f").Run()
	}

	// 刷新系统代理设置
	exec.Command("rundll32.exe", "user32.dll,UpdatePerUserSystemParameters").Run()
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

func getClientPath() string {
	possiblePaths := []string{
		"aldux-proxy-client.exe",
		".\\aldux-proxy-client.exe",
		".\\..\\aldux-proxy-client.exe",
		".\\..\\..\\aldux-proxy-client.exe",
		filepath.Join(filepath.Dir(os.Args[0]), "aldux-proxy-client.exe"),
		filepath.Join(filepath.Dir(os.Args[0]), "..", "aldux-proxy-client.exe"),
		filepath.Join(filepath.Dir(os.Args[0]), "..", "..", "aldux-proxy-client.exe"),
	}

	for _, p := range possiblePaths {
		if _, err := os.Stat(p); err == nil {
			absPath, _ := filepath.Abs(p)
			return absPath
		}
	}

	pathEnv := os.Getenv("PATH")
	pathSeparator := ";"
	if strings.Contains(pathEnv, "/") {
		pathSeparator = ":"
	}

	for _, dir := range strings.Split(pathEnv, pathSeparator) {
		fullPath := filepath.Join(dir, "aldux-proxy-client.exe")
		if _, err := os.Stat(fullPath); err == nil {
			return fullPath
		}
	}

	return ""
}
