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
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime/debug"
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

	// trafficPollInterval 是连接状态下拉取用户流量快照并推送 SSE 的周期。
	trafficPollInterval = 10 * time.Second

	// trafficFetchTimeout 是拉取 manager profile 的超时。
	trafficFetchTimeout = 5 * time.Second
)

var (
	// defaultManagerURL 是未显式提供 ManagerApiUrl 时的兜底地址。
	// 运行时从环境变量 ALDUX_MANAGER_URL 读取，生产部署通过它覆盖，
	// 避免把个人服务器地址硬编码进仓库。
	defaultManagerURL = os.Getenv("ALDUX_MANAGER_URL")

	clientCmd *exec.Cmd
	// currentProc 与 clientCmd 同步维护，额外持有退出诊断信息
	// （退出码、最后一行输出、是否被本地主动终止），供掉线原因排查。
	currentProc *clientProcess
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
	// 最近一次断开的分类：network=网络问题 / client=客户端或隧道掉线 / ""=未断开或用户主动断开
	lastDisconnectKind string

	// 是否正在自动重连（由健康巡检触发，供前端渲染"自动重连中"状态）
	reconnecting bool

	// 上次成功连接的完整参数，供健康巡检触发自动重连时复用
	lastConnParams *connParams

	// 上次推送过的用户流量快照，用于判断流量是否变化（避免重复刷屏推送）
	lastTrafficTotal int64
	lastTrafficUsed  int64

	// SSE subscribers
	sseClients   map[chan string]struct{}
	sseClientsMu sync.Mutex
)

func main() {
	// Allow customizable listen port via -port flag. Default ":18080".
	// Examples: -port :18081  /  -port 18081
	portFlag := flag.String("port", ":18080", "Listen address for the backend API server (e.g. :18080 or 18081)")
	tunHelper := flag.Bool("tun-helper", false, "Run the elevated TUN helper")
	tunControl := flag.String("tun-control", "", "TUN helper control address")
	tunControlToken := flag.String("tun-control-token", "", "TUN helper control token")
	tunSocks := flag.String("tun-socks", "", "Local SOCKS5 address for TUN")
	tunServerHost := flag.String("tun-server-host", "", "Proxy server address for TUN")
	tunServerPort := flag.Int("tun-server-port", 0, "Proxy server port for TUN")
	tunServerIPs := flag.String("tun-server-ips", "", "Resolved proxy server IPv4 addresses")
	flag.Parse()

	if *tunHelper {
		// helper 运行在隐藏的控制台里，任何 panic 都必须落盘，否则只能看到“未连接就退出”。
		defer func() {
			if recovered := recover(); recovered != nil {
				writeTunHelperLog("TUN helper panic: %v\n%s", recovered, debug.Stack())
				os.Exit(1)
			}
		}()
		// 提权后系统会为 helper 新建一个控制台窗口，这里第一时间隐藏它。
		hideConsoleWindow()
		var serverIPs []string
		for _, ip := range strings.Split(*tunServerIPs, ",") {
			if ip = strings.TrimSpace(ip); ip != "" {
				serverIPs = append(serverIPs, ip)
			}
		}
		err := runTunHelper(tunConfig{
			ControlAddress: *tunControl,
			ControlToken:   *tunControlToken,
			SocksAddress:   *tunSocks,
			ServerHost:     *tunServerHost,
			ServerPort:     *tunServerPort,
			ServerIPs:      serverIPs,
		})
		if err != nil {
			writeTunHelperLog("TUN helper failed: %v", err)
			fmt.Fprintf(os.Stderr, "TUN helper failed: %v\n", err)
			os.Exit(1)
		}
		return
	}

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
	// 启动用户流量轮询：连接期间拉取 profile，变化时通过 SSE 推送 event: traffic
	go startTrafficMonitor()
	go handleShutdown()

	if err := http.ListenAndServe(addr, nil); err != nil {
		_ = defaultTunManager.stop()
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
	http.HandleFunc("/api/tun", handleTun)
	http.HandleFunc("/api/tun/traffic", handleTunTraffic)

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

	if err := defaultTunManager.stop(); err != nil {
		addLog("ERROR", fmt.Sprintf("Failed to stop TUN during backend shutdown: %v", err))
	}

	clientMutex.Lock()
	cmd := clientCmd
	clientCmd = nil
	currentProc = nil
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
// 断开时会带上 reason 与 kind（network=网络问题 / client=客户端或隧道掉线），
// 让前端能告诉用户"为什么断了"，并按分类分流弹窗文案；
// reconnecting 标记后端是否正在自动重连。
func statusPayload() string {
	clientMutex.Lock()
	connected := isConnected
	server := currentServer
	reason := ""
	kind := ""
	reconnectingNow := reconnecting
	if !connected {
		reason = lastDisconnectReason
		kind = lastDisconnectKind
	}
	clientMutex.Unlock()

	return fmt.Sprintf(`event: status\ndata: {"connected":%v,"serverName":"%s","reason":"%s","kind":"%s","reconnecting":%v}\n\n`,
		connected, escapeJSONString(server), escapeJSONString(reason), escapeJSONString(kind), reconnectingNow)
}

// broadcastStatus pushes the current connection status to all SSE subscribers.
func broadcastStatus() {
	broadcastSSE(statusPayload())
}

// trafficPayload 生成当前流量快照（SSE 订阅时的初始帧，供前端立即渲染）。
func trafficPayload() string {
	clientMutex.Lock()
	total := lastTrafficTotal
	used := lastTrafficUsed
	clientMutex.Unlock()

	return fmt.Sprintf(`event: traffic\ndata: {"trafficTotal":%d,"trafficUsed":%d}\n\n`, total, used)
}

// logsPayload 生成一份完整日志快照（SSE 订阅时的初始帧）。
//
// SSE 连接断开期间（例如掉线/切换网络时）addLog 推送的日志不会补发，
// 只靠一次性的 /api/logs 拉取会让"掉线那一刻的原因"永久丢失。
// 因此每次（重）连上都先发一份快照，前端整体替换本地日志即可补齐。
func logsPayload() string {
	logMutex.Lock()
	snapshot := make([]string, len(logBuffer))
	copy(snapshot, logBuffer)
	logMutex.Unlock()

	data, err := json.Marshal(snapshot)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("event: logs\ndata: %s\n\n", data)
}

// startTrafficMonitor 在连接期间周期拉取用户流量快照，变化时通过 SSE 推送。
// 让前端「已用流量 / 剩余流量 / 流量百分比」实时更新，无需等下一次手动刷新。
func startTrafficMonitor() {
	ticker := time.NewTicker(trafficPollInterval)
	defer ticker.Stop()

	for range ticker.C {
		clientMutex.Lock()
		if !isConnected {
			clientMutex.Unlock()
			continue
		}
		token := currentToken
		clientMutex.Unlock()

		if token == "" {
			continue
		}

		total, used, ok := fetchTrafficFromManager(token)
		if !ok {
			continue
		}

		clientMutex.Lock()
		changed := total != lastTrafficTotal || used != lastTrafficUsed
		if changed {
			lastTrafficTotal = total
			lastTrafficUsed = used
		}
		clientMutex.Unlock()

		if changed {
			broadcastSSE(fmt.Sprintf(`event: traffic\ndata: {"trafficTotal":%d,"trafficUsed":%d}\n\n`, total, used))
		}
	}
}

// fetchTrafficFromManager 调用 manager 用户信息接口，返回用户流量快照。
// 使用与健康巡检一致的「跳过证书校验」策略（本地代理链路为自签证书）。
// 目标地址优先使用当前连接的 Manager 地址（currentManagerURL），
// 未连接或从未配置时回退 defaultManagerURL —— 避免换服务器/证书后仍打旧地址。
func fetchTrafficFromManager(token string) (total, used int64, ok bool) {
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	client := &http.Client{Transport: transport, Timeout: trafficFetchTimeout}

	clientMutex.Lock()
	managerURL := currentManagerURL
	clientMutex.Unlock()
	if managerURL == "" {
		managerURL = defaultManagerURL
	}

	req, err := http.NewRequest(http.MethodGet, managerURL+"/api/v1/user/profile", nil)
	if err != nil {
		return 0, 0, false
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := client.Do(req)
	if err != nil {
		addLog("WARN", fmt.Sprintf("流量刷新失败：无法访问用户信息接口（%v）", err))
		return 0, 0, false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		addLog("WARN", fmt.Sprintf("流量刷新失败：用户信息接口返回 %d", resp.StatusCode))
		return 0, 0, false
	}

	var payload struct {
		Success bool `json:"success"`
		Data    struct {
			TrafficTotal int64 `json:"traffic_total"`
			TrafficUsed  int64 `json:"traffic_used"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return 0, 0, false
	}
	if !payload.Success {
		return 0, 0, false
	}
	return payload.Data.TrafficTotal, payload.Data.TrafficUsed, true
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
