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
	"sync"
	"time"
)

const (
	// healthProbeEveryNTicks 是与服务器通信探测的执行间隔（单位：巡检周期）。
	// 2 × 5s = 10s。原先每个周期（5s）都探测一次，且每次都新建 TLS 连接，
	// 跨境/弱网链路上只要连续两次握手或响应慢于超时，就会被误判成"隧道已死"，
	// 表现为随机掉线（用户侧就是"时不时断一下"）。
	healthProbeEveryNTicks = 2

	// healthPortFailureThreshold 是"端口/进程异常"判定断开所需的连续失败次数。
	// 只有进程真的退出/端口真的没人监听才会计数，不需要过度容忍。
	healthPortFailureThreshold = 2

	// healthProbeFailureThreshold 是"服务器通信探测失败"判定断开所需的连续失败次数。
	// 4 次 × 10s ≈ 40s 的连续失败才判定断开：
	// 单次抖动、节点瞬时拥塞、管理端短暂不可用，都不应该掐断一条实际可用的隧道。
	healthProbeFailureThreshold = 4

	probeDialTimeout   = 5 * time.Second
	probeHeaderTimeout = 10 * time.Second
	probeTotalTimeout  = 15 * time.Second
)

// 探测连接复用：每次探测都新建 Transport 会导致每 10s 重新做一次 TCP+TLS 握手，
// 既增加节点负载，也把链路抖动放大成探测失败。这里按端口缓存 Transport，
// 复用同一条已建立的隧道流；隧道真的断了时，复用的连接会立刻报错，同样能发现问题。
var (
	probeTransportMu    sync.Mutex
	probeProxyPort      int
	probeProxyTransport *http.Transport
	probeDirectTrans    *http.Transport
)

// proxyProbeTransport 返回指定本地代理端口对应的探测 Transport（带缓存）。
func proxyProbeTransport(port int) *http.Transport {
	probeTransportMu.Lock()
	defer probeTransportMu.Unlock()

	if probeProxyTransport != nil && probeProxyPort == port {
		return probeProxyTransport
	}
	if probeProxyTransport != nil {
		probeProxyTransport.CloseIdleConnections()
	}
	proxyURL, err := url.Parse(fmt.Sprintf("http://%s", localAddr(port)))
	if err != nil {
		return nil
	}
	probeProxyPort = port
	probeProxyTransport = &http.Transport{
		Proxy:                 http.ProxyURL(proxyURL),
		TLSClientConfig:       &tls.Config{InsecureSkipVerify: true}, // 本地代理链路上的自签证书
		DialContext:           (&net.Dialer{Timeout: probeDialTimeout}).DialContext,
		ResponseHeaderTimeout: probeHeaderTimeout,
		MaxIdleConns:          1,
		MaxIdleConnsPerHost:   1,
		IdleConnTimeout:       90 * time.Second,
	}
	return probeProxyTransport
}

// directProbeTransport 返回直连探测 Transport（带缓存）。
func directProbeTransport() *http.Transport {
	probeTransportMu.Lock()
	defer probeTransportMu.Unlock()

	if probeDirectTrans == nil {
		probeDirectTrans = &http.Transport{
			TLSClientConfig:       &tls.Config{InsecureSkipVerify: true}, // 服务端自签证书
			DialContext:           (&net.Dialer{Timeout: probeDialTimeout}).DialContext,
			ResponseHeaderTimeout: probeHeaderTimeout,
			MaxIdleConns:          1,
			MaxIdleConnsPerHost:   1,
			IdleConnTimeout:       90 * time.Second,
		}
	}
	return probeDirectTrans
}

// connSnapshot 是一次巡检所需的连接状态快照。
// 集中在一处加锁读取，避免巡检过程中反复进出临界区拿到互相矛盾的状态。
type connSnapshot struct {
	connected  bool
	cmd        *exec.Cmd
	proc       *clientProcess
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
		proc:       currentProc,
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
// 每个周期（5s）都做：进程/端口检查（自己的客户端在不在）+ 与服务器通信探测，
// 任一连续失败达到阈值即判定断开，再按网络判断分类处置。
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

	// 与服务器通信探测：按 healthProbeEveryNTicks 间隔执行（默认 10s 一次）。
	// HTTP 模式走本地代理验证"本地 → 节点 → 服务端"整条链路；
	// SOCKS5 无法作为 http.Client 的 Proxy，改用直连服务器健康接口验证可达性。
	if reason == "" && s.ticks%healthProbeEveryNTicks == 0 {
		target := healthProbeTarget(snap.managerURL)
		started := time.Now()
		var reachable bool
		var probeErr error
		if isSOCKS5(snap.proxyType) {
			reachable, probeErr = probeDirect(target)
		} else {
			reachable, probeErr = probeThroughProxy(snap.httpPort, target)
		}
		elapsed := time.Since(started)

		if target != "" && !reachable {
			s.probeFailures++
			// 未达阈值也记一条：这是判断"频繁掉线是不是误判"的关键证据。
			// 带上耗时和具体错误，才能区分"链路真断了"与"只是这次慢"。
			addLog("WARN", fmt.Sprintf(
				"健康探测失败（%d/%d）: target=%s 节点=%s 代理类型=%s 耗时=%dms 错误=%v",
				s.probeFailures, healthProbeFailureThreshold, target, snap.server, snap.proxyType,
				elapsed.Milliseconds(), probeErr))
			if s.probeFailures >= healthProbeFailureThreshold {
				reason = "与节点/服务端的连接已中断（连续探测失败）"
			}
		} else {
			if s.probeFailures > 0 {
				addLog("INFO", fmt.Sprintf("健康探测已恢复（此前连续失败 %d 次，本次耗时 %dms）",
					s.probeFailures, elapsed.Milliseconds()))
			}
			s.probeFailures = 0
		}
	}

	// 端口/进程异常或服务器探测失败均需连续 healthXxxThreshold 次，才判定为断开。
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
//
// 断开后先直连服务器判断网络：
//   - 网络问题（直连失败）→ 记日志并进入"等待网络恢复"状态，恢复后自动重连；
//   - 网络正常（直连成功）→ 判定为客户端/隧道掉线，立即触发自动重连。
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
	lastDisconnectKind = ""
	cmd := clientCmd
	clientMutex.Unlock()

	addLog("ERROR", fmt.Sprintf("代理连接已中断: %s（节点: %s）", reason, snap.server))

	// 区分网络问题 vs 客户端/隧道掉线：直连服务器（DNS+TCP，不走本地代理）。
	kind := "client"
	if !diagnoseNetwork(healthProbeTarget(snap.managerURL)) {
		kind = "network"
	}
	clientMutex.Lock()
	lastDisconnectKind = kind
	clientMutex.Unlock()

	// 仅标记状态会让失效客户端继续占用本地代理端口，导致后续重连失败。
	// reapOnExit 持有 Wait()，这里仅记录本地终止原因并发送 Kill 信号。
	if snap.proc != nil {
		snap.proc.kill("健康巡检判定断开: " + reason)
	} else {
		killProcess(cmd)
	}

	s.portFailures = 0
	s.probeFailures = 0

	broadcastStatus()

	if kind == "network" {
		addLog("ERROR", "网络连接异常：暂时无法访问服务器，请检查本地网络（网络恢复后会自动重连）")
		addLog("INFO", fmt.Sprintf("自动重连判定: 断开分类=%s 断开原因=%s，进入等待网络恢复", kind, reason))
		go startAutoReconnectAfterNetworkRecovery()
		return
	}

	addLog("WARN", "本地代理与节点之间的连接已中断，正在自动重连...")
	addLog("INFO", fmt.Sprintf("自动重连判定: 断开分类=%s 断开原因=%s，将使用上次连接参数重试", kind, reason))
	go startAutoReconnect()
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
// 返回 (是否可用, 失败原因)。无法探测时返回 (true, nil)，不作为失败依据，避免误报。
func probeThroughProxy(httpPort int, target string) (bool, error) {
	if httpPort <= 0 || target == "" {
		return true, nil
	}
	transport := proxyProbeTransport(httpPort)
	if transport == nil {
		return true, nil
	}

	client := &http.Client{Transport: transport, Timeout: probeTotalTimeout}
	resp, err := client.Get(target)
	if err != nil {
		// 复用的空闲连接可能已被对端关闭（隧道正常重建等），Go 对幂等 GET 会自动重试；
		// 这里再兜底清理一次，避免坏连接一直留在池里。
		transport.CloseIdleConnections()
		return false, err
	}
	defer resp.Body.Close()

	_, _ = io.Copy(io.Discard, resp.Body)
	return true, nil
}

// probeDirect 直连服务器健康接口（不走本地代理），用于 SOCKS5 模式下的服务器通信探测。
// SOCKS5 无法作为 http.Client 的 Proxy，只能验证"服务器/网络可达"这一层。
// 返回 (是否可用, 失败原因)。无法探测时返回 (true, nil)，不作为失败依据，避免误报。
func probeDirect(target string) (bool, error) {
	if target == "" {
		return true, nil
	}
	transport := directProbeTransport()

	client := &http.Client{Transport: transport, Timeout: probeTotalTimeout}
	resp, err := client.Get(target)
	if err != nil {
		transport.CloseIdleConnections()
		return false, err
	}
	defer resp.Body.Close()

	_, _ = io.Copy(io.Discard, resp.Body)
	return true, nil
}

// diagnoseNetwork 直连服务器（DNS 解析 + TCP 握手，不走本地代理），
// 用于断开后区分"网络问题"与"客户端/隧道掉线"。
// 返回 true 表示本地网络到服务器可达；target 为空（无服务器可探）时返回 true，避免误报网络问题。
func diagnoseNetwork(target string) bool {
	if target == "" {
		return true
	}

	u, err := url.Parse(target)
	if err != nil {
		return true
	}
	host := u.Hostname()
	port := u.Port()
	if port == "" {
		if u.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	if host == "" {
		return true
	}

	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), probeDialTimeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}
