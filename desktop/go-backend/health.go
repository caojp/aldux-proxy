package main

// 健康巡检
//
// 只靠"子进程退出"判断断开是不够的：系统休眠、切换网络、节点重启都可能让隧道
// 失效，但客户端进程仍在运行，UI 会一直显示"已连接"。这里定期做三层检查：
//
//	进程存活 → 本地端口监听 → 穿透探测
//
// 任一失败并连续出现，就置为断开并通过 SSE 上报 reason。

import (
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"time"
)

const (
	// healthProbeEveryNTicks 是穿透探测的执行间隔（单位：巡检周期）。
	// 6 × 5s ≈ 30s 一次——穿透探测要真正走一遍链路，不能太频繁。
	healthProbeEveryNTicks = 6

	// healthPortFailureThreshold 是"端口/进程异常"判定断开所需的连续失败次数。
	healthPortFailureThreshold = 2

	// healthProbeFailureThreshold 是"穿透探测失败"判定断开所需的连续失败次数。
	healthProbeFailureThreshold = 3

	probeDialTimeout   = 4 * time.Second
	probeHeaderTimeout = 8 * time.Second
	probeTotalTimeout  = 12 * time.Second
)

// connSnapshot 是一次巡检所需的连接状态快照。
// 集中在一处加锁读取，避免巡检过程中反复进出临界区拿到互相矛盾的状态。
type connSnapshot struct {
	connected  bool
	cmd        *exec.Cmd
	server     string
	socksPort  int
	httpPort   int
	proxyType  string
	managerURL string
}

// readConnSnapshot 在锁内一次性读出巡检需要的全部字段。
func readConnSnapshot() connSnapshot {
	clientMutex.Lock()
	defer clientMutex.Unlock()

	return connSnapshot{
		connected:  isConnected,
		cmd:        clientCmd,
		server:     currentServer,
		socksPort:  currentSocksPort,
		httpPort:   currentHttpPort,
		proxyType:  currentProxyType,
		managerURL: currentManagerURL,
	}
}

// healthState 保存巡检的连续失败计数。
// 旧实现用三个裸局部变量维护，逻辑与循环体纠缠在一起，难以单独验证阈值行为。
type healthState struct {
	portFailures  int
	probeFailures int
	ticks         int
}

// startHealthMonitor 以固定周期运行巡检，直到进程退出。
func startHealthMonitor() {
	ticker := time.NewTicker(healthInterval)
	defer ticker.Stop()

	state := &healthState{}
	for range ticker.C {
		state.tick()
	}
}

// tick 执行一次巡检。
func (s *healthState) tick() {
	s.ticks++

	snap := readConnSnapshot()
	if !snap.connected {
		// 本来就断着，清空计数避免把上一轮的失败累积到下一次连接上。
		s.portFailures = 0
		s.probeFailures = 0
		return
	}

	reason := processOrPortFailure(snap)
	if reason == "" {
		s.portFailures = 0
	} else {
		s.portFailures++
	}

	// 穿透探测：只在 HTTP 代理模式下可用（SOCKS5 无法直接作为 http.Client 的 Proxy）。
	if reason == "" && s.ticks%healthProbeEveryNTicks == 0 && !isSOCKS5(snap.proxyType) {
		target := healthProbeTarget(snap.managerURL)
		if target != "" && !probeThroughProxy(snap.httpPort, target) {
			s.probeFailures++
			if s.probeFailures >= healthProbeFailureThreshold {
				reason = "与节点/服务端的连接已中断（连续探测失败）"
			}
		} else {
			s.probeFailures = 0
		}
	}

	// 端口/进程异常需连续 2 次、探测失败需连续 3 次，才判定为断开。
	if reason == "" ||
		(s.portFailures < healthPortFailureThreshold && s.probeFailures < healthProbeFailureThreshold) {
		return
	}

	s.markDisconnected(snap, reason)
}

// processOrPortFailure 检查子进程存活与本地代理端口监听状态，返回失败原因。
// 只看当前代理类型对应的那个端口——另一个端口本来就不该在监听。
func processOrPortFailure(snap connSnapshot) string {
	if snap.cmd == nil || snap.cmd.Process == nil {
		return "本地代理进程已退出"
	}
	if snap.cmd.ProcessState != nil && snap.cmd.ProcessState.Exited() {
		return "本地代理进程已退出"
	}

	if isSOCKS5(snap.proxyType) {
		if !portListening(snap.socksPort) {
			return fmt.Sprintf("本地 SOCKS5 端口 %d 已停止监听", snap.socksPort)
		}
		return ""
	}

	if !portListening(snap.httpPort) {
		return fmt.Sprintf("本地 HTTP 端口 %d 已停止监听", snap.httpPort)
	}
	return ""
}

// markDisconnected 置为断开、停止失效客户端并广播给前端。
func (s *healthState) markDisconnected(snap connSnapshot, reason string) {
	clientMutex.Lock()
	// 巡检使用的是快照；如果连接已被用户主动断开或已切换到新进程，
	// 不得把较早巡检的结果应用到新连接上。
	if !isConnected || clientCmd != snap.cmd {
		clientMutex.Unlock()
		s.portFailures = 0
		s.probeFailures = 0
		return
	}
	isConnected = false
	lastDisconnectReason = reason
	cmd := clientCmd
	clientMutex.Unlock()

	addLog("ERROR", fmt.Sprintf("代理连接已中断: %s（节点: %s）", reason, snap.server))
	broadcastStatus()
	// 仅标记状态会让失效客户端继续占用本地代理端口，导致后续重连失败。
	// reapOnExit 持有 Wait()，这里仅发送 Kill 信号。
	killProcess(cmd)

	s.portFailures = 0
	s.probeFailures = 0
}

func isSOCKS5(proxyType string) bool {
	return strings.EqualFold(proxyType, "socks5")
}

// healthProbeTarget 由 Manager 地址推出健康检查接口地址。
func healthProbeTarget(managerURL string) string {
	if managerURL == "" {
		return ""
	}
	return strings.TrimRight(managerURL, "/") + "/api/health"
}

// probeThroughProxy 通过本地 HTTP 代理访问远端健康检查接口。
// 能成功说明"本地 → 节点 → 服务端"整条链路可用。
// 无法探测时返回 true（不作为失败依据，避免误报）。
func probeThroughProxy(httpPort int, target string) bool {
	if httpPort <= 0 || target == "" {
		return true
	}

	proxyURL, err := url.Parse(fmt.Sprintf("http://%s", localAddr(httpPort)))
	if err != nil {
		return true
	}

	transport := &http.Transport{
		Proxy:                 http.ProxyURL(proxyURL),
		TLSClientConfig:       &tls.Config{InsecureSkipVerify: true}, // 本地代理链路上的自签证书
		DialContext:           (&net.Dialer{Timeout: probeDialTimeout}).DialContext,
		ResponseHeaderTimeout: probeHeaderTimeout,
	}
	client := &http.Client{Transport: transport, Timeout: probeTotalTimeout}

	resp, err := client.Get(target)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	_, _ = io.Copy(io.Discard, resp.Body)
	return true
}
