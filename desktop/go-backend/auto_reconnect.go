package main

// 自动重连
//
// 健康巡检判定"客户端/隧道掉线"（本地网络正常但与服务器的连接中断）后，
// 由本模块复用连接流程自动重建隧道，无需用户手动操作。
// 网络问题（直连服务器失败）不触发自动重连，只提示用户检查网络。

import (
	"fmt"
)

// startAutoReconnect 自动重连到上次成功连接的节点。
// 由 markDisconnected 在独立 goroutine 中调用，不阻塞健康巡检。
//
// 流程：防重入 → 等残留进程退出 → 复用 launchAndWait（等待成功，超时 connectTimeout=30s）
// → 成功恢复连接；失败/超时记日志并广播，前端据此弹窗，之后停止自动重连等用户手动。
func startAutoReconnect() {
	clientMutex.Lock()
	if reconnecting || isConnected {
		clientMutex.Unlock()
		return
	}
	p := lastConnParams
	cmd := clientCmd
	clientMutex.Unlock()

	if p == nil {
		addLog("WARN", "自动重连已触发，但没有上次连接参数，跳过")
		return
	}

	// 等被巡检 kill 的残留进程真正退出，释放本地端口，避免重连启动失败。
	if cmd != nil && cmd.Process != nil {
		terminateProcess(cmd, disconnectWaitTimeout)
	}

	clientMutex.Lock()
	if reconnecting || isConnected {
		clientMutex.Unlock()
		return
	}
	reconnecting = true
	clientMutex.Unlock()
	broadcastStatus()
	addLog("INFO", fmt.Sprintf("正在自动重连到服务器: %s ...", p.req.ServerName))

	errMsg, timedOut := launchAndWait(p.req, p.token)

	// 用户已手动接管（手动连接/断开）→ 静默放弃，不覆盖用户操作的结果。
	clientMutex.Lock()
	stillOurs := reconnecting
	reconnecting = false
	clientMutex.Unlock()
	if !stillOurs {
		return
	}

	switch {
	case timedOut:
		clientMutex.Lock()
		lastDisconnectReason = "自动重连失败：30 秒内未能重新连接"
		lastDisconnectKind = "client"
		clientMutex.Unlock()
		addLog("ERROR", "自动重连失败：30 秒内未能重新连接")
		broadcastStatus()
	case errMsg != "":
		clientMutex.Lock()
		lastDisconnectReason = "自动重连失败：" + errMsg
		lastDisconnectKind = "client"
		clientMutex.Unlock()
		addLog("ERROR", fmt.Sprintf("自动重连失败：%s", errMsg))
		broadcastStatus()
	default:
		// 成功路径：confirmPortsReady 已广播"已连接"并保存 lastConnParams；
		// 这里再广播一次以刷新 reconnecting=false，避免前端残留"自动重连中"。
		addLog("INFO", fmt.Sprintf("自动重连成功，已连接到: %s", p.req.ServerName))
		broadcastStatus()
	}
}

// cancelAutoReconnect 取消正在进行的自动重连（用户手动连接/断开时调用）。
// 只清除标志：正在等待结果的自动重连协程会在返回后检查该标志并静默放弃。
func cancelAutoReconnect() {
	clientMutex.Lock()
	changed := reconnecting
	reconnecting = false
	clientMutex.Unlock()
	if changed {
		broadcastStatus()
	}
}
