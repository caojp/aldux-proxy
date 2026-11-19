package main

// 自动重连
//
// 健康巡检判定"客户端/隧道掉线"（本地网络正常但与服务器的连接中断）后，
// 由本模块复用连接流程自动重建隧道，无需用户手动操作。
// 本地网络不可达时不放弃：等待网络恢复（换 Wi-Fi / 关开 VPN / 休眠唤醒）后自动重连。

import (
	"fmt"
	"time"
)

// 网络中断后的等待参数：网络问题不再直接放弃自动重连，
// 而是等网络恢复后自动接上（用户只会在真正断网时看到"重连中"，恢复后无需手动操作）。
const (
	networkRecoveryPollInterval = 10 * time.Second
	networkRecoveryMaxWait      = 10 * time.Minute
)

// startAutoReconnectAfterNetworkRecovery 在判定为"本地网络不可达"时等待网络恢复。
//
// 旧行为是只记一条日志后彻底停止重连，用户换 Wi-Fi / 关开 VPN / 休眠唤醒后
// 都必须手动点一次连接，体验上等同于"自动重连没生效"。
// 现在改为：每 10s 直连探测一次服务器，恢复后立即转入标准自动重连；
// 期间用户手动连接/断开（cancelAutoReconnect）会立刻中止等待。
func startAutoReconnectAfterNetworkRecovery() {
	clientMutex.Lock()
	if reconnecting || isConnected || lastConnParams == nil {
		clientMutex.Unlock()
		return
	}
	reconnecting = true
	target := healthProbeTarget(currentManagerURL)
	serverName := lastConnParams.req.ServerName
	clientMutex.Unlock()

	broadcastStatus()
	addLog("WARN", fmt.Sprintf(
		"本地网络暂不可达，进入等待网络恢复状态（每 %s 检测一次，最长 %s）；网络恢复后将自动重连到 %s",
		networkRecoveryPollInterval, networkRecoveryMaxWait, serverName))

	deadline := time.Now().Add(networkRecoveryMaxWait)
	for {
		time.Sleep(networkRecoveryPollInterval)

		clientMutex.Lock()
		stillOurs := reconnecting && !isConnected
		clientMutex.Unlock()
		if !stillOurs {
			addLog("INFO", "已停止等待网络恢复：用户已手动接管连接")
			broadcastStatus()
			return
		}

		if time.Now().After(deadline) {
			clientMutex.Lock()
			reconnecting = false
			lastDisconnectReason = "网络恢复等待超时，请检查本地网络后手动重试"
			lastDisconnectKind = "network"
			clientMutex.Unlock()
			addLog("ERROR", fmt.Sprintf("网络恢复等待超时（%s），已停止自动重连", networkRecoveryMaxWait))
			broadcastStatus()
			return
		}

		if !diagnoseNetwork(target) {
			continue
		}

		// 网络已恢复：交回标准自动重连流程（由它自己重新置位 reconnecting）。
		clientMutex.Lock()
		reconnecting = false
		clientMutex.Unlock()
		addLog("INFO", "检测到本地网络已恢复，开始自动重连...")
		startAutoReconnect()
		return
	}
}

// startAutoReconnect 自动重连到上次成功连接的节点。
// 由 markDisconnected 在独立 goroutine 中调用，不阻塞健康巡检。
//
// 流程：防重入 → 等残留进程退出 → 复用 launchAndWait（等待成功，超时 connectTimeout=30s）
// → 成功恢复连接；失败/超时记日志并广播，前端据此弹窗，之后停止自动重连等用户手动。
func startAutoReconnect() {
	clientMutex.Lock()
	if reconnecting || isConnected {
		skip := "已连接"
		if reconnecting {
			skip = "已存在进行中的重连"
		}
		clientMutex.Unlock()
		addLog("INFO", "自动重连跳过："+skip)
		return
	}
	p := lastConnParams
	proc := currentProc
	clientMutex.Unlock()

	if p == nil {
		addLog("WARN", "自动重连已触发，但没有上次连接参数，跳过（可能是后端重启过，需要重新登录/连接）")
		return
	}

	// 等被巡检 kill 的残留进程真正退出，释放本地端口，避免重连启动失败。
	// proc.terminate 只等退出信号，不会重复调用 cmd.Wait()。
	if proc != nil {
		proc.terminate("自动重连前回收残留进程", disconnectWaitTimeout)
	}

	clientMutex.Lock()
	if reconnecting || isConnected {
		skip := "已连接"
		if reconnecting {
			skip = "已存在进行中的重连"
		}
		clientMutex.Unlock()
		addLog("INFO", "自动重连跳过："+skip)
		return
	}
	reconnecting = true
	clientMutex.Unlock()
	broadcastStatus()
	addLog("INFO", fmt.Sprintf("正在自动重连到服务器: %s ...", p.req.ServerName))

	// auto=true：本次调用"拥有" reconnecting 标志，launchAndWait 不得把它清掉，
	// 否则下面的 stillOurs 会误判成"用户已接管"而静默退出（历史上自动重连无声失败的原因）。
	errMsg, timedOut := launchAndWait(p.req, p.token, true)

	// 用户已手动接管（手动连接/断开）→ 放弃，不覆盖用户操作的结果。
	clientMutex.Lock()
	stillOurs := reconnecting
	reconnecting = false
	clientMutex.Unlock()
	if !stillOurs {
		addLog("INFO", "自动重连已取消：用户已手动接管连接")
		broadcastStatus()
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
