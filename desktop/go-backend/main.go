package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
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

func getClientPath() string {
	searchPaths := []string{}

	if exePath, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exePath)
		searchPaths = append(searchPaths,
			filepath.Join(exeDir, "aldux-proxy-client.exe"),
			filepath.Join(filepath.Dir(exeDir), "aldux-proxy-client.exe"),
		)
	}

	if cwd, err := os.Getwd(); err == nil {
		searchPaths = append(searchPaths,
			filepath.Join(cwd, "aldux-proxy-client.exe"),
			filepath.Join(cwd, "..", "aldux-proxy-client.exe"),
		)
	}

	searchPaths = append(searchPaths, "aldux-proxy-client.exe")

	for _, p := range searchPaths {
		absPath, _ := filepath.Abs(p)
		if _, err := os.Stat(absPath); err == nil {
			return absPath
		}
	}

	return "aldux-proxy-client.exe"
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
	http.HandleFunc("/api/token", handleToken)

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		setCORSHeaders(w)
		
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}
		
		http.DefaultServeMux.ServeHTTP(w, r)
	})

	addLog("INFO", "Desktop backend API server started on :18080")
	fmt.Println("Server listening on :18080")
	if err := http.ListenAndServe("127.0.0.1:18080", nil); err != nil {
		fmt.Printf("Server error: %v\n", err)
		os.Exit(1)
	}
}

func extractBearerToken(r *http.Request) string {
	auth := r.Header.Get("Authorization")
	if strings.HasPrefix(auth, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
	}
	return ""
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
	
	w.Header().Set("Content-Type", "application/json")
	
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
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: false,
			Message: "Missing authorization token",
		})
		return
	}
	
	clientMutex.Lock()
	defer clientMutex.Unlock()
	
	if isConnected {
		if clientCmd != nil && clientCmd.Process != nil {
			if err := clientCmd.Process.Signal(syscall.Signal(0)); err == nil {
				addLog("INFO", fmt.Sprintf("Already connected to %s, skipping connection", currentServer))
				json.NewEncoder(w).Encode(ConnectResponse{
					Success: true,
					Message: "Already connected",
				})
				return
			}
		}
		addLog("WARN", "Client process not running, resetting connection state")
		isConnected = false
		clientCmd = nil
		currentServer = ""
		currentServerID = ""
	}
	
	serverName := req.ServerName
	if serverName == "" {
		serverName = req.ServerId
	}

	managerUrl := req.ManagerApiUrl
	if managerUrl == "" {
		managerUrl = req.NodeApiUrl
	}

	addLog("INFO", fmt.Sprintf("Starting connection to server: %s (%s:%d)", serverName, req.ServerAddress, req.ServerPort))
	addLog("INFO", fmt.Sprintf("Request parameters: ServerId=%s, ServerName=%s, ServerAddress=%s, ServerPort=%d",
		req.ServerId, req.ServerName, req.ServerAddress, req.ServerPort))
	addLog("INFO", fmt.Sprintf("Request parameters: ServerWsPath=%s, NodeApiUrl=%s, ManagerApiUrl=%s",
		req.ServerWsPath, req.NodeApiUrl, req.ManagerApiUrl))
	addLog("INFO", fmt.Sprintf("Request parameters: SocksPort=%d, HttpPort=%d", req.SocksPort, req.HttpPort))
	addLog("INFO", fmt.Sprintf("Token provided: %s", maskToken(token)))

	// 获取客户端路径
	clientPath := getClientPath()
	addLog("INFO", fmt.Sprintf("Using client executable: %s", clientPath))
	
	// 检查客户端是否存在
	if _, err := os.Stat(clientPath); os.IsNotExist(err) {
		addLog("ERROR", fmt.Sprintf("Client executable not found: %s", clientPath))
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: false,
			Message: fmt.Sprintf("Client executable not found: %s", clientPath),
		})
		return
	}
	
	// 启动代理客户端，token 通过环境变量传递，避免出现在进程命令行中
	addLog("INFO", fmt.Sprintf("Building client command: %s -manager %s -node %s -socks :%d -http :%d -tls-skip-verify",
		filepath.Base(clientPath), managerUrl, req.ServerId, req.SocksPort, req.HttpPort))
	
	cmd := exec.Command(
		clientPath,
		"-manager", managerUrl,
		"-node", req.ServerId,
		"-socks", fmt.Sprintf(":%d", req.SocksPort),
		"-http", fmt.Sprintf(":%d", req.HttpPort),
		"-tls-skip-verify",
	)
	cmd.Env = append(os.Environ(), "ALDUX_PROXY_TOKEN="+token)
	
	// 捕获输出
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		addLog("ERROR", fmt.Sprintf("Failed to create stdout pipe: %v", err))
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: false,
			Message: fmt.Sprintf("Failed to start client: %v", err),
		})
		return
	}
	
	stderr, err := cmd.StderrPipe()
	if err != nil {
		addLog("ERROR", fmt.Sprintf("Failed to create stderr pipe: %v", err))
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: false,
			Message: fmt.Sprintf("Failed to start client: %v", err),
		})
		return
	}
	
	if err := cmd.Start(); err != nil {
		addLog("ERROR", fmt.Sprintf("Failed to start client: %v", err))
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: false,
			Message: fmt.Sprintf("Failed to start client: %v", err),
		})
		return
	}
	
	addLog("INFO", fmt.Sprintf("Client process started successfully, PID: %d", cmd.Process.Pid))
	
	clientCmd = cmd
	
	// 创建通道来等待客户端成功连接
	connectedChan := make(chan bool, 100)
	errorChan := make(chan string, 100)
	
	// 按行读取输出
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line != "" {
				addLog("INFO", line)
				// 检测客户端是否成功连接
				if strings.Contains(line, "Connected") && (strings.Contains(line, "successfully") || strings.Contains(line, "to node")) {
					addLog("INFO", fmt.Sprintf("Connection success detected, signaling... (line: %s)", line))
					connectedChan <- true
				}
				// 检测 token 刷新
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
				// 检测登录或连接错误
				if strings.Contains(line, "Login failed") ||
				   strings.Contains(line, "Token authentication failed") ||
				   strings.Contains(line, "Failed to connect") ||
				   strings.Contains(line, "Please provide -token") {
					select {
					case errorChan <- line:
					default:
					}
				}
			}
		}
		if err := scanner.Err(); err != nil {
			addLog("ERROR", fmt.Sprintf("Error reading stdout: %v", err))
		}
	}()
	
	go func() {
		scanner := bufio.NewScanner(stderr)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line != "" {
				if strings.Contains(line, "ERROR") || strings.Contains(line, "error") {
					addLog("ERROR", line)
					select {
					case errorChan <- line:
					default:
					}
				} else if strings.Contains(line, "WARN") || strings.Contains(line, "warn") {
					addLog("WARN", line)
				} else if strings.Contains(line, "DEBUG") || strings.Contains(line, "debug") {
					addLog("DEBUG", line)
				} else {
					addLog("INFO", line)
				}
			}
		}
		if err := scanner.Err(); err != nil {
			addLog("ERROR", fmt.Sprintf("Error reading stderr: %v", err))
		}
	}()
	
	// 等待进程退出
	go func() {
		err := cmd.Wait()
		clientMutex.Lock()
		isConnected = false
		currentServer = ""
		currentServerID = ""
		clientCmd = nil
		clientMutex.Unlock()
		
		if err != nil {
			addLog("ERROR", fmt.Sprintf("Client exited with error: %v", err))
		} else {
			addLog("INFO", "Client exited")
		}
	}()
	
	// 等待最多 30 秒看是否能成功连接（国际连接可能需要更长时间）
	addLog("INFO", "Waiting for client to connect (timeout: 30 seconds)...")
	
	select {
	case <-connectedChan:
		clientMutex.Lock()
		isConnected = true
		currentServer = serverName
		currentServerID = req.ServerId
		clientMutex.Unlock()
		addLog("INFO", "Proxy client connected successfully")
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: true,
			Message: "Connected successfully",
		})
	case errMsg := <-errorChan:
		// 如果有错误，立即返回失败
		clientMutex.Lock()
		clientCmd = nil
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
		clientMutex.Unlock()
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: false,
			Message: errMsg,
		})
	case <-time.After(30 * time.Second):
		// 超时也返回失败
		addLog("ERROR", fmt.Sprintf("Connection timeout after 30 seconds! Server: %s (%s:%d)",
			serverName, req.ServerAddress, req.ServerPort))
		addLog("ERROR", "Possible causes: 1) Client process crashed, 2) Network issue, 3) Server unreachable, 4) Token expired")
		clientMutex.Lock()
		clientCmd = nil
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
		clientMutex.Unlock()
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: false,
			Message: "Connection timeout",
		})
	}
}

func handleDisconnect(w http.ResponseWriter, r *http.Request) {
	setCORSHeaders(w)
	
	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}
	
	w.Header().Set("Content-Type", "application/json")
	
	if r.Method != "POST" {
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: false,
			Message: "Method not allowed",
		})
		return
	}
	
	clientMutex.Lock()
	defer clientMutex.Unlock()

	if !isConnected || clientCmd == nil {
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: false,
			Message: "Not connected",
		})
		return
	}
	
	addLog("INFO", "Stopping proxy client...")
	
	if err := clientCmd.Process.Kill(); err != nil {
		addLog("ERROR", fmt.Sprintf("Failed to kill client: %v", err))
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: false,
			Message: fmt.Sprintf("Failed to disconnect: %v", err),
		})
		return
	}
	
	isConnected = false
	currentServer = ""
	clientCmd = nil
	
	addLog("INFO", "Proxy client stopped")
	
	json.NewEncoder(w).Encode(ConnectResponse{
		Success: true,
		Message: "Disconnected successfully",
	})
}

func handleStatus(w http.ResponseWriter, r *http.Request) {
	setCORSHeaders(w)
	
	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}
	
	w.Header().Set("Content-Type", "application/json")
	
	clientMutex.Lock()
	defer clientMutex.Unlock()
	
	json.NewEncoder(w).Encode(StatusResponse{
		Connected:  isConnected,
		ServerName: currentServer,
	})
}

func handleLogs(w http.ResponseWriter, r *http.Request) {
	setCORSHeaders(w)
	
	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}
	
	w.Header().Set("Content-Type", "application/json")
	
	logMutex.Lock()
	defer logMutex.Unlock()
	
	// 返回日志的副本
	logsCopy := make([]string, len(logBuffer))
	copy(logsCopy, logBuffer)
	
	json.NewEncoder(w).Encode(LogResponse{
		Logs: logsCopy,
	})
}
