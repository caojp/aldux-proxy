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
	"time"
)

type ConnectRequest struct {
	ServerId     string `json:"serverId"`
	ServerName   string `json:"serverName"`
	ServerAddress string `json:"serverAddress"`
	ServerPort   int    `json:"serverPort"`
	ServerWsPath string `json:"serverWsPath"`
	NodeApiUrl   string `json:"nodeApiUrl"`
	ManagerApiUrl string `json:"managerApiUrl"`
	Username     string `json:"username"`
	Password     string `json:"password"`
	SocksPort    int    `json:"socksPort"`
	HttpPort     int    `json:"httpPort"`
	Token        string `json:"token"`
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
	mockMode        bool
)

const maxLogs = 500

// 初始化 mock 模式
func init() {
	// 可以通过环境变量或命令行参数设置
	mockMode = os.Getenv("ALDUX_MOCK_MODE") == "true"
}

// parseMockMode 从 URL 参数解析 mock 模式
func parseMockMode(r *http.Request) bool {
	// 先检查 URL 查询参数
	if r.URL.Query().Get("mock") == "true" {
		return true
	}
	// 再检查全局环境变量
	return mockMode
}

func getClientPath() string {
	exePath, err := os.Executable()
	if err == nil {
		exeDir := filepath.Dir(exePath)
		clientPath := filepath.Join(exeDir, "aldux-proxy-client.exe")
		if _, err := os.Stat(clientPath); err == nil {
			return clientPath
		}
		clientPath = filepath.Join(filepath.Dir(exeDir), "aldux-proxy-client.exe")
		if _, err := os.Stat(clientPath); err == nil {
			return clientPath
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
	
	addLog("DEBUG", fmt.Sprintf("handleConnect called with URL: %s", r.URL.String()))
	addLog("DEBUG", fmt.Sprintf("handleConnect mock param: %s", r.URL.Query().Get("mock")))
	
	clientMutex.Lock()
	defer clientMutex.Unlock()
	
	if isConnected {
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: false,
			Message: "Already connected",
		})
		return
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

	if parseMockMode(r) {
		addLog("DEBUG", "Mock mode detected, returning success")
		isConnected = true
		currentServer = serverName
		currentServerID = req.ServerId
		addLog("INFO", "Mock mode: Simulated connection successful")
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: true,
			Message: "Connected successfully (mock mode)",
		})
		return
	}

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
	
	// 启动代理客户端 - 使用客户端支持的参数
	cmd := exec.Command(
		clientPath,
		"-manager", managerUrl,
		"-node", req.ServerId,
		"-socks", fmt.Sprintf(":%d", req.SocksPort),
		"-http", fmt.Sprintf(":%d", req.HttpPort),
		"-username", req.Username,
		"-password", req.Password,
		"-tls-skip-verify", // 布尔类型 flag 不需要值
	)
	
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
	
	clientCmd = cmd
	
	// 创建通道来等待客户端成功连接
	connectedChan := make(chan bool, 1)
	errorChan := make(chan string, 1)
	
	// 按行读取输出
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line != "" {
				addLog("INFO", line)
				// 检测客户端是否成功连接
				if strings.Contains(line, "Connected") && (strings.Contains(line, "successfully") || strings.Contains(line, "to node")) {
					select {
					case connectedChan <- true:
					default:
					}
				}
				// 检测登录或连接错误
				if strings.Contains(line, "Login failed") || 
				   strings.Contains(line, "Failed to connect") ||
				   strings.Contains(line, "Please provide username and password") {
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

	// Mock 模式下的断开连接
	if parseMockMode(r) {
		isConnected = false
		currentServer = ""
		currentServerID = ""
		addLog("INFO", "Mock mode: Simulated disconnection")
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: true,
			Message: "Disconnected successfully (mock mode)",
		})
		return
	}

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
