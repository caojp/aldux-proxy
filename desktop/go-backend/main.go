package main

import (
	"bufio"
	"bytes"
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

type LoginRequest struct {
	Username         string `json:"username"`
	Password         string `json:"password"`
	ManagerApiUrl    string `json:"managerApiUrl"`
	CaptchaID        string `json:"captcha_id"`
	CaptchaSliderX   int    `json:"captcha_slider_x"`
	TOTPCode         string `json:"totp_code"`
}

type LoginResponse struct {
	Success bool        `json:"success"`
	User    *UserInfo   `json:"user"`
	Servers []Server    `json:"servers"`
	Token   string      `json:"token"`
	Message string      `json:"message,omitempty"`
}

type UserInfo struct {
	ID           uint   `json:"id"`
	Username     string `json:"username"`
	Email        string `json:"email"`
	TrafficTotal int64  `json:"trafficTotal"`
	TrafficUsed  int64  `json:"trafficUsed"`
	Enabled      bool   `json:"enabled"`
	ExpiresAt    int64  `json:"expiresAt"`
}

type Server struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Address  string `json:"address"`
	Port     int    `json:"port"`
	WsPath   string `json:"wsPath"`
	Location string `json:"location"`
	Status   string `json:"status"`
}

type ConnectRequest struct {
	ServerId  string `json:"serverId"`
	Username  string `json:"username"`
	Password  string `json:"password"`
	SocksPort int    `json:"socksPort"`
	HttpPort  int    `json:"httpPort"`
	Token     string `json:"token"`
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

type ChangePasswordRequest struct {
	OldPassword string `json:"oldPassword"`
	NewPassword string `json:"newPassword"`
	Token       string `json:"token"`
}

type ChangePasswordResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

type ManagerLoginResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    struct {
		Token     string `json:"token"`
		ExpiresAt int64  `json:"expires_at"`
		UserInfo  struct {
			ID           uint   `json:"id"`
			Username     string `json:"username"`
			Email        string `json:"email"`
			TrafficTotal int64  `json:"traffic_total"`
			TrafficUsed  int64  `json:"traffic_used"`
			Enabled      bool   `json:"enabled"`
			ExpiresAt    int64  `json:"expires_at"`
		} `json:"user_info"`
		Nodes []struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Address  string `json:"address"`
			Port     int    `json:"port"`
			Location string `json:"location"`
			Status   string `json:"status"`
			WsPath   string `json:"ws_path"`
		} `json:"nodes"`
	} `json:"data"`
}

var (
	clientCmd       *exec.Cmd
	clientMutex     sync.Mutex
	logBuffer       []string
	logMutex        sync.Mutex
	isConnected     bool
	currentServer   string
	currentServerID string
	serversMap      map[string]Server
	managerApiUrl   string
	authToken       string
)

const maxLogs = 500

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

func main() {
	serversMap = make(map[string]Server)

	http.HandleFunc("/api/login", handleLogin)
	http.HandleFunc("/api/connect", handleConnect)
	http.HandleFunc("/api/disconnect", handleDisconnect)
	http.HandleFunc("/api/status", handleStatus)
	http.HandleFunc("/api/logs", handleLogs)
	http.HandleFunc("/api/change-password", handleChangePassword)
	http.HandleFunc("/api/refresh-profile", handleRefreshProfile)
	http.HandleFunc("/api/captcha", handleGetCaptcha)

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		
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

func handleLogin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	
	if r.Method != "POST" {
		json.NewEncoder(w).Encode(LoginResponse{
			Success: false,
			Message: "Method not allowed",
		})
		return
	}
	
	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		json.NewEncoder(w).Encode(LoginResponse{
			Success: false,
			Message: "Invalid request",
		})
		return
	}
	
	addLog("INFO", fmt.Sprintf("Login attempt: %s", req.Username))
	
	// 调用Manager Server的登录API
	managerApiUrl = strings.TrimSuffix(req.ManagerApiUrl, "/")
	loginUrl := fmt.Sprintf("%s/api/v1/auth/login", managerApiUrl)
	
	addLog("DEBUG", fmt.Sprintf("Calling Manager API: %s", loginUrl))
	
	reqBody, _ := json.Marshal(map[string]interface{}{
		"username":          req.Username,
		"password":          req.Password,
		"captcha_id":        req.CaptchaID,
		"captcha_slider_x":  req.CaptchaSliderX,
		"totp_code":         req.TOTPCode,
	})
	
	httpClient := &http.Client{Timeout: 10 * time.Second}
	resp, err := httpClient.Post(loginUrl, "application/json", bytes.NewBuffer(reqBody))
	if err != nil {
		addLog("ERROR", fmt.Sprintf("Login request failed: %v", err))
		json.NewEncoder(w).Encode(LoginResponse{
			Success: false,
			Message: fmt.Sprintf("连接管理服务器失败: %v", err),
		})
		return
	}
	defer resp.Body.Close()
	
	var managerResp ManagerLoginResponse
	if err := json.NewDecoder(resp.Body).Decode(&managerResp); err != nil {
		addLog("ERROR", fmt.Sprintf("Failed to decode response: %v", err))
		json.NewEncoder(w).Encode(LoginResponse{
			Success: false,
			Message: "解析响应失败",
		})
		return
	}
	
	if !managerResp.Success {
		addLog("WARN", fmt.Sprintf("Login failed: %s", managerResp.Message))
		json.NewEncoder(w).Encode(LoginResponse{
			Success: false,
			Message: managerResp.Message,
		})
		return
	}
	
	// 保存Token
	authToken = managerResp.Data.Token
	
	// 转换用户信息
	user := &UserInfo{
		ID:           managerResp.Data.UserInfo.ID,
		Username:     managerResp.Data.UserInfo.Username,
		Email:        managerResp.Data.UserInfo.Email,
		TrafficTotal: managerResp.Data.UserInfo.TrafficTotal,
		TrafficUsed:  managerResp.Data.UserInfo.TrafficUsed,
		Enabled:      managerResp.Data.UserInfo.Enabled,
		ExpiresAt:    managerResp.Data.UserInfo.ExpiresAt,
	}
	
	// 转换节点列表
	servers := make([]Server, len(managerResp.Data.Nodes))
	for i, node := range managerResp.Data.Nodes {
		wsPath := node.WsPath
		if wsPath == "" {
			wsPath = "/ws"
		}
		servers[i] = Server{
			ID:       node.ID,
			Name:     node.Name,
			Address:  node.Address,
			Port:     node.Port,
			WsPath:   wsPath,
			Location: node.Location,
			Status:   node.Status,
		}
		serversMap[node.ID] = servers[i]
	}
	
	addLog("INFO", fmt.Sprintf("Login successful: %s, got %d nodes", req.Username, len(servers)))
	
	json.NewEncoder(w).Encode(LoginResponse{
		Success: true,
		User:    user,
		Servers: servers,
		Token:   managerResp.Data.Token,
	})
}

func handleRefreshProfile(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	
	if r.Method != "POST" {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Method not allowed",
		})
		return
	}
	
	if authToken == "" || managerApiUrl == "" {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Not logged in",
		})
		return
	}
	
	// 调用Manager Server获取用户信息
	profileUrl := fmt.Sprintf("%s/api/v1/user/profile", managerApiUrl)
	
	req, _ := http.NewRequest("GET", profileUrl, nil)
	req.Header.Set("Authorization", "Bearer "+authToken)
	
	httpClient := &http.Client{Timeout: 10 * time.Second}
	resp, err := httpClient.Do(req)
	if err != nil {
		addLog("ERROR", fmt.Sprintf("Refresh profile failed: %v", err))
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	defer resp.Body.Close()
	
	var profileResp struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
		Data    struct {
			ID           uint   `json:"id"`
			Username     string `json:"username"`
			Email        string `json:"email"`
			TrafficTotal int64  `json:"traffic_total"`
			TrafficUsed  int64  `json:"traffic_used"`
			Enabled      bool   `json:"enabled"`
			ExpiresAt    int64  `json:"expires_at"`
		} `json:"data"`
	}
	
	if err := json.NewDecoder(resp.Body).Decode(&profileResp); err != nil {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "解析响应失败",
		})
		return
	}
	
	if !profileResp.Success {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": profileResp.Message,
		})
		return
	}
	
	user := &UserInfo{
		ID:           profileResp.Data.ID,
		Username:     profileResp.Data.Username,
		Email:        profileResp.Data.Email,
		TrafficTotal: profileResp.Data.TrafficTotal,
		TrafficUsed:  profileResp.Data.TrafficUsed,
		Enabled:      profileResp.Data.Enabled,
		ExpiresAt:    profileResp.Data.ExpiresAt,
	}
	
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"user":    user,
	})
}

func handleConnect(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	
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
	
	clientMutex.Lock()
	defer clientMutex.Unlock()
	
	if isConnected {
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: false,
			Message: "Already connected",
		})
		return
	}
	
	// 查找服务器信息
	server, ok := serversMap[req.ServerId]
	if !ok {
		json.NewEncoder(w).Encode(ConnectResponse{
			Success: false,
			Message: "Server not found",
		})
		return
	}
	
	addLog("INFO", fmt.Sprintf("Starting connection to server: %s (%s:%d)", server.Name, server.Address, server.Port))
	
	// 构建服务器地址
	serverAddr := fmt.Sprintf("%s:%d", server.Address, server.Port)
	wsPath := server.WsPath
	if wsPath == "" {
		wsPath = "/ws"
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
	
	// 启动代理客户端 - 使用新架构的参数
	cmd := exec.Command(
		clientPath,
		"-manager", managerApiUrl,
		"-node", serverAddr,
		"-ws-path", wsPath,
		"-socks", fmt.Sprintf(":%d", req.SocksPort),
		"-http", fmt.Sprintf(":%d", req.HttpPort),
		"-username", req.Username,
		"-password", req.Password,
		"-token", req.Token,
		"-log-level", "debug",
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
	isConnected = true
	currentServer = server.Name
	currentServerID = req.ServerId
	
	// 按行读取输出
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line != "" {
				addLog("INFO", line)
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
	
	addLog("INFO", "Proxy client started successfully")
	
	json.NewEncoder(w).Encode(ConnectResponse{
		Success: true,
		Message: "Connected successfully",
	})
}

func handleDisconnect(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	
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
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	
	clientMutex.Lock()
	defer clientMutex.Unlock()
	
	json.NewEncoder(w).Encode(StatusResponse{
		Connected:  isConnected,
		ServerName: currentServer,
	})
}

func handleLogs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	
	logMutex.Lock()
	defer logMutex.Unlock()
	
	// 返回日志的副本
	logsCopy := make([]string, len(logBuffer))
	copy(logsCopy, logBuffer)
	
	json.NewEncoder(w).Encode(LogResponse{
		Logs: logsCopy,
	})
}

func handleChangePassword(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	
	if r.Method != "POST" {
		json.NewEncoder(w).Encode(ChangePasswordResponse{
			Success: false,
			Message: "Method not allowed",
		})
		return
	}
	
	var req ChangePasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		json.NewEncoder(w).Encode(ChangePasswordResponse{
			Success: false,
			Message: "Invalid request",
		})
		return
	}
	
	if authToken == "" || managerApiUrl == "" {
		json.NewEncoder(w).Encode(ChangePasswordResponse{
			Success: false,
			Message: "Not logged in",
		})
		return
	}
	
	addLog("INFO", "Password change request")
	
	// 调用Manager Server的修改密码API
	passwordUrl := fmt.Sprintf("%s/api/v1/user/password", managerApiUrl)
	
	reqBody, _ := json.Marshal(map[string]string{
		"old_password": req.OldPassword,
		"new_password": req.NewPassword,
	})
	
	httpReq, _ := http.NewRequest("POST", passwordUrl, bytes.NewBuffer(reqBody))
	httpReq.Header.Set("Authorization", "Bearer "+authToken)
	httpReq.Header.Set("Content-Type", "application/json")
	
	httpClient := &http.Client{Timeout: 10 * time.Second}
	resp, err := httpClient.Do(httpReq)
	if err != nil {
		addLog("ERROR", fmt.Sprintf("Change password request failed: %v", err))
		json.NewEncoder(w).Encode(ChangePasswordResponse{
			Success: false,
			Message: fmt.Sprintf("请求失败: %v", err),
		})
		return
	}
	defer resp.Body.Close()
	
	var changeResp struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
	}
	
	if err := json.NewDecoder(resp.Body).Decode(&changeResp); err != nil {
		addLog("ERROR", fmt.Sprintf("Failed to decode response: %v", err))
		json.NewEncoder(w).Encode(ChangePasswordResponse{
			Success: false,
			Message: "解析响应失败",
		})
		return
	}
	
	if !changeResp.Success {
		addLog("WARN", fmt.Sprintf("Change password failed: %s", changeResp.Message))
		json.NewEncoder(w).Encode(ChangePasswordResponse{
			Success: false,
			Message: changeResp.Message,
		})
		return
	}
	
	addLog("INFO", "Password changed successfully")
	
	json.NewEncoder(w).Encode(ChangePasswordResponse{
		Success: true,
		Message: "密码修改成功",
	})
}

func handleGetCaptcha(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	
	if r.Method != "GET" {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Method not allowed",
		})
		return
	}
	
	managerUrl := r.URL.Query().Get("manager_url")
	if managerUrl == "" {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "manager_url is required",
		})
		return
	}
	
	managerUrl = strings.TrimSuffix(managerUrl, "/")
	captchaUrl := fmt.Sprintf("%s/api/v1/auth/slider-captcha", managerUrl)
	
	addLog("DEBUG", fmt.Sprintf("Getting captcha from: %s", captchaUrl))
	
	httpClient := &http.Client{Timeout: 10 * time.Second}
	resp, err := httpClient.Get(captchaUrl)
	if err != nil {
		addLog("ERROR", fmt.Sprintf("Get captcha failed: %v", err))
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": fmt.Sprintf("获取验证码失败: %v", err),
		})
		return
	}
	defer resp.Body.Close()
	
	var captchaResp map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&captchaResp); err != nil {
		addLog("ERROR", fmt.Sprintf("Failed to decode captcha response: %v", err))
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "解析验证码响应失败",
		})
		return
	}
	
	json.NewEncoder(w).Encode(captchaResp)
}
