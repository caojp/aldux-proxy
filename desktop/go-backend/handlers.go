package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const (
	// sseHeartbeatInterval 是 SSE 心跳间隔。
	// 浏览器可能主动关闭 30~60s 空闲的连接，所以需要定期发注释帧保活。
	sseHeartbeatInterval = 15 * time.Second

	// sseClientBuffer 是单个 SSE 订阅者的发送缓冲深度。
	sseClientBuffer = 64

	// disconnectWaitTimeout 是断开时等待子进程退出的上限。
	disconnectWaitTimeout = 3 * time.Second
)

// ============================================================================
// HTTP 数据传输对象
// ============================================================================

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
	Reason     string `json:"reason,omitempty"`
	// Kind 区分断开原因：network=网络问题 / client=客户端或隧道掉线 / 空=未断开或用户主动断开
	Kind string `json:"kind,omitempty"`
	// Reconnecting 表示后端是否正在自动重连
	Reconnecting bool `json:"reconnecting"`
}

type LogResponse struct {
	Logs []string `json:"logs"`
}

// ============================================================================
// 响应与跨域骨架
// ============================================================================

// writeJSON 把 v 编码为 JSON 写回响应体。
// 旧实现在 20 处重复 `json.NewEncoder(w).Encode(...)` 且一律丢弃错误。
func writeJSON(w http.ResponseWriter, v any) {
	if err := json.NewEncoder(w).Encode(v); err != nil {
		addLog("WARN", fmt.Sprintf("Failed to write HTTP response: %v", err))
	}
}

// writeConnectResult 是 connect / disconnect 的统一响应格式。
func writeConnectResult(w http.ResponseWriter, success bool, message string) {
	writeJSON(w, ConnectResponse{Success: success, Message: message})
}

// setCORSHeaders 放行渲染层（file:// 或 dev server）发起的跨域请求。
func setCORSHeaders(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With")
}

// extractBearerToken 取出 Authorization: Bearer <token> 中的 token。
func extractBearerToken(r *http.Request) string {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return ""
	}
	return strings.TrimSpace(token)
}

// ============================================================================
// SSE 订阅管理
// ============================================================================

func subscribeSSE(ch chan string) {
	sseClientsMu.Lock()
	sseClients[ch] = struct{}{}
	sseClientsMu.Unlock()
}

// unsubscribeSSE 注销并关闭订阅通道。
// 关闭动作与 broadcastSSE 的发送动作都在 sseClientsMu 内完成，
// 因此不会出现"向已关闭通道发送"的 panic。
func unsubscribeSSE(ch chan string) {
	sseClientsMu.Lock()
	delete(sseClients, ch)
	close(ch)
	sseClientsMu.Unlock()
}

// ============================================================================
// 处理函数
// ============================================================================

func handleToken(w http.ResponseWriter, r *http.Request) {
	setCORSHeaders(w)

	if r.Method != http.MethodGet {
		writeJSON(w, map[string]any{"success": false, "message": "Method not allowed"})
		return
	}

	clientMutex.Lock()
	token := currentToken
	clientMutex.Unlock()

	writeJSON(w, map[string]any{"success": true, "token": token})
}

func handleStatus(w http.ResponseWriter, r *http.Request) {
	setCORSHeaders(w)

	clientMutex.Lock()
	resp := StatusResponse{Connected: isConnected, ServerName: currentServer, Reconnecting: reconnecting}
	if !isConnected {
		resp.Reason = lastDisconnectReason
		resp.Kind = lastDisconnectKind
	}
	clientMutex.Unlock()

	writeJSON(w, resp)
}

func handleLogs(w http.ResponseWriter, r *http.Request) {
	setCORSHeaders(w)

	logMutex.Lock()
	logs := make([]string, len(logBuffer))
	copy(logs, logBuffer)
	logMutex.Unlock()

	writeJSON(w, LogResponse{Logs: logs})
}

func handleClearLogs(w http.ResponseWriter, r *http.Request) {
	setCORSHeaders(w)

	logMutex.Lock()
	logBuffer = logBuffer[:0]
	logMutex.Unlock()

	w.WriteHeader(http.StatusOK)
	writeJSON(w, map[string]bool{"success": true})
}

// handleDisconnect 终止客户端子进程并清空连接状态。
func handleDisconnect(w http.ResponseWriter, r *http.Request) {
	setCORSHeaders(w)

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	// 只有用户主动断开才停止 TUN；意外断线后的自动重连继续复用已提权 helper。
	if err := defaultTunManager.stop(); err != nil {
		addLog("ERROR", fmt.Sprintf("Failed to stop TUN during disconnect: %v", err))
	}

	// 用户主动断开 → 立即取消可能正在进行的自动重连（即使下面 TryLock 失败也要生效，
	// 否则自动重连协程返回后会把"自动重连失败"误写成断开原因）。
	// 顺带在同一临界区取出进程句柄快照：currentProc/clientCmd 由 prepareAndLaunch 与
	// reapOnExit 持锁改写，锁外读取会构成数据竞争。
	clientMutex.Lock()
	reconnecting = false
	localProc := currentProc
	localCmd := clientCmd
	clientMutex.Unlock()

	// 尝试非阻塞获取锁：如果 handleConnect 正持有它（进程启动阶段），
	// 我们仍然要立刻杀掉进程——用户要的是"现在就断"，不是等连接跑完。
	locked := clientMutex.TryLock()

	// 用上面的快照在不持有锁的情况下 Kill + 等退出，
	// 避免和 handleConnect 的 Wait 协程互相阻塞。
	if !locked && localCmd != nil {
		addLog("WARN", "Disconnect called while connect is in progress, force-killing client process")
	}

	if localCmd != nil && localCmd.Process != nil {
		addLog("INFO", "Disconnecting client...")
		if localProc != nil {
			localProc.terminate("用户主动断开连接", disconnectWaitTimeout)
		} else {
			killProcess(localCmd)
		}
	}

	if locked {
		clientCmd = nil
		currentProc = nil
		isConnected = false
		currentServer = ""
		currentServerID = ""
		lastDisconnectReason = ""
		lastDisconnectKind = ""
		clientMutex.Unlock()
	}
	// 即使没拿到锁也没关系：handleConnect 里的 Wait 协程会在被杀的进程
	// 退出后清理 isConnected / clientCmd。

	broadcastStatus()
	addLog("INFO", "Client disconnected successfully")
	writeConnectResult(w, true, "Disconnected")
}

// handleSSE 以 Server-Sent Events 形式持续推送连接状态与日志。
// 客户端 GET /api/events，实时收到 "event: status" / "event: log" 帧。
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

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	msgCh := make(chan string, sseClientBuffer)
	subscribeSSE(msgCh)
	defer unsubscribeSSE(msgCh)

	// 先推一份状态快照，UI 连上即可立即渲染，不必等下一次状态变化。
	fmt.Fprint(w, statusPayload())
	// 再补一份当前流量快照（若已有缓存值），避免错过连接后的首次变化推送。
	fmt.Fprint(w, trafficPayload())
	// 最后补一份日志快照：SSE 断线重连期间推送的日志不会自动补发，
	// 没有这一步就看不到"掉线那一刻"的断开原因。
	fmt.Fprint(w, logsPayload())
	flusher.Flush()

	heartbeat := time.NewTicker(sseHeartbeatInterval)
	defer heartbeat.Stop()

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
