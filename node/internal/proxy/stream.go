package proxy

import (
	"net"
	"sync/atomic"

	"aldux-proxy/node/internal/session"
)

// TrafficStatStream 在 net.Conn 之上统计双向流量，并同步到会话管理器。
//
// 包装在 SOCKS5 流的外层，使 ReadRequest 与 Relay 的每次读写都经过计数。
type TrafficStatStream struct {
	net.Conn
	connectionID string
	upload       *int64
	download     *int64
	sessionMgr   *session.SessionManager
}

// Read 从对端读取数据，计入下行流量。
func (t *TrafficStatStream) Read(p []byte) (int, error) {
	n, err := t.Conn.Read(p)
	if n > 0 {
		atomic.AddInt64(t.download, int64(n))
		t.sessionMgr.UpdateTraffic(t.connectionID, 0, int64(n))
	}
	return n, err
}

// Write 向对端写入数据，计入上行流量。
func (t *TrafficStatStream) Write(p []byte) (int, error) {
	n, err := t.Conn.Write(p)
	if n > 0 {
		atomic.AddInt64(t.upload, int64(n))
		t.sessionMgr.UpdateTraffic(t.connectionID, int64(n), 0)
	}
	return n, err
}
