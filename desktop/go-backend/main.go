// Package main 是桌面端的本地后端 API 服务。
//
// 职责边界：
//   - 本服务只负责「管理代理客户端子进程」和「把状态/日志推给渲染层」，
//     不参与任何代理转发本身（那是 aldux-proxy-client 的事）。
//   - 渲染层通过 HTTP + SSE 与它通信，端口默认 :18080。
//
// 文件划分：
//   - main.go      全局状态、常量、进程入口、日志与 SSE 广播
//   - handlers.go  HTTP 处理函数与响应/守卫骨架
//   - connect.go   连接流程（启动子进程、跟踪 stdout、判定结果）
//   - health.go    健康巡检（发现"隧道已断但进程还在"）
//   - ports.go     本地端口探测原语
package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	// maxLogs 是内存中保留的日志条数上限。
	maxLogs = 500

	// connectTimeout 是「启动客户端到判定连接成功」的总超时。
	connectTimeout = 30 * time.Second

	// connectPollInterval 是等待连接结果时的轮询间隔。
	connectPollInterval = 100 * time.Millisecond

	// portReadyWait 是判定连接成功后，等待本地代理端口就绪的时长。
	portReadyWait = 5 * time.Second

	// healthInterval 是健康巡检周期。
	healthInterval = 5 * time.Second

	// defaultManagerURL 是未显式提供 ManagerApiUrl 时的兜底地址。
	defaultManagerURL = "https://www.aldus.cn:8443"
)

var (
	clientCmd   *exec.Cmd
	clientMutex sync.Mutex

	logBuffer []string
	logMutex  sync.Mutex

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

	registerRoutes()

	addLog("INFO", fmt.Sprintf("Desktop backend API server started on %s", strings.TrimPrefix(addr, ":")))
	fmt.Printf("Desktop backend API server started on %s\n", strings.TrimPrefix(addr, ":"))

	// 启动健康巡检，及时发现"隧道已断但进程还在"的情况
	go startHealthMonitor()
	go handleShutdown()

	if err := http.ListenAndServe(addr, nil); err != nil {
		addLog("ERROR", fmt.Sprintf("Backend listen failed: %v", err))
		fmt.Printf("Backend listen failed: %v\n", err)
		os.Exit(1)
	}
}

// registerRoutes 注册全部 HTTP 路由。
func registerRoutes() {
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
			_, _ = w.Write([]byte("Aldux Proxy Desktop Backend"))
		}
	})
}

// handleShutdown 收到 SIGINT/SIGTERM 时先杀掉客户端子进程再退出。
// 否则桌面端被强杀后会留下一个仍在跑代理的孤儿进程。
func handleShutdown() {
	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, os.Interrupt, syscall.SIGTERM)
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
}

func maskToken(token string) string {
	if len(token) <= 8 {
		return "******"
	}
	return token[:4] + "..." + token[len(token)-4:]
}

// addLog 追加一条日志并推送给所有 SSE 订阅者。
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

// classifyLogLevel 根据日志内容自动判断级别。
func classifyLogLevel(line string) string {
	upper := strings.ToUpper(line)

	// ERROR 级别：包含错误、失败、异常等关键词
	for _, marker := range errorLevelMarkers {
		if strings.Contains(upper, marker) {
			return "ERROR"
		}
	}

	// WARN 级别：包含警告、意外退出等
	for _, marker := range warnLevelMarkers {
		if strings.Contains(upper, marker) {
			return "WARN"
		}
	}

	return "INFO"
}

// 关键词表。旧实现把这两组判断写成了两条超长的 || 链，新增关键词容易漏改。
var (
	errorLevelMarkers = []string{
		"ERROR", "FAILED", "FAIL", "PANIC", "UNSUPPORTED", "REFUSED",
		"TIMEOUT", "CONNECTION LOST", "NOT FOUND", "CANNOT", "UNABLE TO", "EXCEPTION",
	}
	warnLevelMarkers = []string{
		"WARN", "UNEXPECTED", "ALREADY IN USE", "DEPRECATED",
	}
)
