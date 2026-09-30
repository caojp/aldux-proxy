package main

import (
	"net"
	"strconv"
	"time"
)

const (
	// portDialTimeout 是端口就绪轮询时的单次连接超时。
	portDialTimeout = 100 * time.Millisecond

	// portListenProbeTimeout 是健康巡检探测"端口是否仍在监听"时的连接超时。
	portListenProbeTimeout = 800 * time.Millisecond
)

// localAddr 拼出本地回环地址。
// 旧实现把 "127.0.0.1:%d" 这个格式串重复写了 4 遍，散落在端口工具和健康巡检里。
func localAddr(port int) string {
	return net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
}

// isPortAvailable 判断本地端口当前是否空闲（能被绑定即视为空闲）。
func isPortAvailable(port int) bool {
	l, err := net.Listen("tcp", localAddr(port))
	if err != nil {
		return false
	}
	_ = l.Close()
	return true
}

// waitForPort 轮询等待端口变为可连接，直到超时。
func waitForPort(port int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if dialSucceeds(port, portDialTimeout) {
			return true
		}
		time.Sleep(connectPollInterval)
	}
	return false
}

// portListening 探测端口是否处于监听状态。
// port <= 0 表示"该端口不适用"（例如只开了 SOCKS5），返回 true 以免误报。
func portListening(port int) bool {
	if port <= 0 {
		return true
	}
	return dialSucceeds(port, portListenProbeTimeout)
}

// dialSucceeds 尝试建立一次 TCP 连接，成功即关闭并返回 true。
func dialSucceeds(port int, timeout time.Duration) bool {
	conn, err := net.DialTimeout("tcp", localAddr(port), timeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}
