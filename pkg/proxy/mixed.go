package proxy

import (
	"bufio"
	"fmt"
	"net"
)

// bufferedConn wraps a net.Conn with a bufio.Reader，使 Peek 预读的数据
// 不被丢弃，后续 Read 仍能读到完整数据。
type bufferedConn struct {
	net.Conn
	reader *bufio.Reader
}

func (bc *bufferedConn) Read(b []byte) (int, error) {
	return bc.reader.Read(b)
}

// MixedProxy 在同一端口同时支持 SOCKS5 和 HTTP 协议。
// 通过预读首字节检测协议类型：
//   - 0x05 → SOCKS5
//   - ASCII 字母（C/G/P/D/H/O/T...）→ HTTP（CONNECT/GET/POST/DELETE/HEAD/OPTIONS/TRACE/PUT）
type MixedProxy struct {
	socks5 *Socks5Proxy
	http   *HTTPProxy
}

func NewMixedProxy(listenAddr string, forward func(network, addr string) (net.Conn, error)) *MixedProxy {
	return &MixedProxy{
		socks5: NewSocks5Proxy(forward),
		http:   NewHTTPProxy(listenAddr, forward),
	}
}

func (mp *MixedProxy) Handle(conn net.Conn) {
	reader := bufio.NewReaderSize(conn, 8192)
	buf, err := reader.Peek(1)
	if err != nil {
		conn.Close()
		return
	}

	firstByte := buf[0]
	bc := &bufferedConn{
		Conn:   conn,
		reader: reader,
	}

	if firstByte == Version {
		// SOCKS5 协议
		fmt.Printf("[Mixed] SOCKS5 detected (0x%02x)\n", firstByte)
		mp.socks5.Handle(bc)
	} else {
		// HTTP 协议（CONNECT/GET/POST 等首字节均为 ASCII 字母）
		fmt.Printf("[Mixed] HTTP detected (0x%02x '%c')\n", firstByte, firstByte)
		mp.http.Handle(bc)
	}
}
