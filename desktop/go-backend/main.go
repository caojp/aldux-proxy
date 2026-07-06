package main

import (
	"bufio"
	"encoding/json"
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

	addr := ":18080"
	addLog("INFO", fmt.Sprintf("Desktop backend API server started on %s", strings.TrimPrefix(addr, ":")))
	fmt.Println(fmt.Sprintf("Desktop backend API server started on %s", strings.TrimPrefix(addr, ":")))
	http.ListenAndServe(addr, nil)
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
		addLog("INFO", fmt.Sprintf("Already connected to %s, skipping connection", currentServer))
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

	if req.ProxyType == "socks5" && !isPortAvailable(req.SocksPort) {
		addLog("ERROR", fmt.Sprintf("SOCKS5 port %d is already in use", req.SocksPort))
		clientMutex.Unlock()
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: false,
			Message: fmt.Sprintf("Port %d is already in use", req.SocksPort),
		})
		return
	}
	if req.ProxyType == "http" && !isPortAvailable(req.HttpPort) {
		addLog("ERROR", fmt.Sprintf("HTTP port %d is already in use", req.HttpPort))
		clientMutex.Unlock()
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: false,
			Message: fmt.Sprintf("Port %d is already in use", req.HttpPort),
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
				addLog("INFO", line)
				if !connected {
					if strings.Contains(line, "Connected") && (strings.Contains(line, "successfully") || strings.Contains(line, "to node")) {
						addLog("INFO", fmt.Sprintf("Connection success detected for line: %s", line))
						
						checkSocks := false
						checkHttp := false
						if req.ProxyType == "socks5" {
							checkSocks = true
							addLog("INFO", fmt.Sprintf("Waiting for SOCKS5 port %d to be ready...", req.SocksPort))
						} else {
							checkHttp = true
							addLog("INFO", fmt.Sprintf("Waiting for HTTP port %d to be ready...", req.HttpPort))
						}
						
						socksReady := true
						httpReady := true
						if checkSocks {
							socksReady = waitForPort(req.SocksPort, 5*time.Second)
						}
						if checkHttp {
							httpReady = waitForPort(req.HttpPort, 5*time.Second)
						}
						
						if socksReady && httpReady {
							if req.ProxyType == "socks5" {
								addLog("INFO", fmt.Sprintf("SOCKS5 port %d is ready", req.SocksPort))
							} else {
								addLog("INFO", fmt.Sprintf("HTTP port %d is ready", req.HttpPort))
							}
							connected = true
							clientMutex.Lock()
							isConnected = true
							currentServer = req.ServerName
							currentServerID = req.ServerId
							clientMutex.Unlock()
						} else {
							addLog("ERROR", fmt.Sprintf("Proxy ports not ready: SOCKS5=%v, HTTP=%v", socksReady, httpReady))
							connectionError = "Proxy ports failed to start listening"
							connected = true
						}
					}
					if strings.Contains(line, "Login failed") ||
						strings.Contains(line, "Token authentication failed") ||
						strings.Contains(line, "Failed to connect") ||
						strings.Contains(line, "Please provide -token") {
						connectionError = line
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
				if strings.Contains(line, "ERROR") || strings.Contains(line, "error") {
					addLog("ERROR", line)
				} else if strings.Contains(line, "WARN") || strings.Contains(line, "warn") {
					addLog("WARN", line)
				}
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
		// 只有在非主动断开连接的情况下才清除状态
		// 如果之前已经连接成功，进程退出说明连接异常断开
		if wasConnected {
			addLog("WARN", "Client process exited unexpectedly while connected")
			// 不立即清除状态，让前端轮询检测到异常后处理
		} else {
			isConnected = false
			currentServer = ""
			currentServerID = ""
		}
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

	clientMutex.Lock()
	defer clientMutex.Unlock()

	if clientCmd != nil && clientCmd.Process != nil {
		addLog("INFO", "Disconnecting client...")
		clientCmd.Process.Kill()
		clientCmd.Wait()
		clientCmd = nil
		isConnected = false
		currentServer = ""
		currentServerID = ""
		addLog("INFO", "Client disconnected successfully")
	} else {
		addLog("INFO", "No active connection to disconnect")
		isConnected = false
		currentServer = ""
		currentServerID = ""
	}

	json.NewEncoder(w).Encode(ConnectResponse{
		Success: true,
		Message: "Disconnected",
	})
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