package proxy

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
)

// IsBenignCloseError 判断错误是否只是"连接被正常关闭"的连带结果。
//
// Relay 在任一方向结束后会主动关闭两端，另一端的 io.Copy 必然返回
// "use of closed network connection" / "read/write on closed pipe"；
// 对端主动断开时则表现为 "connection reset by peer" / "broken pipe"。
// 这些都是连接生命周期的正常收尾，不代表转发失败，调用方不应按 WARN 记录，
// 否则每个页面关闭都会刷出"错误"日志，把真正的异常淹没。
func IsBenignCloseError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) || errors.Is(err, io.ErrClosedPipe) {
		return true
	}

	msg := err.Error()
	for _, s := range []string{
		"use of closed network connection",
		"read/write on closed pipe",
		"broken pipe",
		"connection reset by peer",
		"An established connection was aborted",
	} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}

// Relay 在 client 与 target 之间做双向数据转发。
//
// clientReader 用于 client → target 方向：当 client 已被 bufio.Reader 包装过时
// 必须传入该 reader，否则 reader 中已缓冲的数据会被丢弃；否则直接传 client。
//
// 任一方向结束后立即关闭两条连接，使另一方向的 io.Copy 随之返回；
// 本函数在 client ← target 方向结束后返回（与各调用点原有语义一致）。
//
// onCopyErr 在任一方向复制失败时回调，direction 为 "upload" / "download"，
// 正常结束（EOF）不触发；可为 nil。
//
// 这段骨架此前在 socks5.go 的 Handle、http.go 的 CONNECT 分支、http.go 的普通
// 请求分支，以及 node 侧的多路复用流处理中各写了一遍。
func Relay(client, target net.Conn, clientReader io.Reader, onCopyErr func(direction string, err error)) {
	report := func(direction string, err error) {
		if err != nil && !IsBenignCloseError(err) && onCopyErr != nil {
			onCopyErr(direction, err)
		}
	}

	go func() {
		_, err := io.Copy(target, clientReader)
		report("upload", err)
		target.Close()
		client.Close()
	}()

	_, err := io.Copy(client, target)
	report("download", err)
}

// Tunnel 在一条已建立的隧道流上完成 SOCKS5 CONNECT 握手。
//
// 节点端（node/internal/proxy.handleStream）把每一条多路复用流都当作一个
// SOCKS5 会话：先读请求、再连目标。因此移动端把 TUN 里的 TCP 连接转发到节点时，
// 必须先写入请求并读回应答，之后这条流才能当普通 net.Conn 使用。
func Tunnel(conn net.Conn, host string, port uint16) (net.Conn, error) {
	if _, err := conn.Write(buildConnectRequest(host, port)); err != nil {
		return nil, err
	}
	resp, err := ReadResponse(conn)
	if err != nil {
		return nil, err
	}
	if resp.Reply != Succeeded {
		return nil, fmt.Errorf("socks5 connect to %s:%d failed: reply=%d", host, port, resp.Reply)
	}
	return conn, nil
}

// buildConnectRequest 构造 SOCKS5 CONNECT 请求报文（版本 + 命令 + 地址 + 端口）。
//
// 地址按 IPv4 / IPv6 / 域名三种 ATYP 编码。socks5.go 与 http.go 此前各写了
// 一份逐字相同的序列化逻辑。
func buildConnectRequest(host string, port uint16) []byte {
	buf := make([]byte, 0, 10+len(host))
	buf = append(buf, Version, Connect, 0x00)

	if ip := net.ParseIP(host); ip != nil {
		if ip4 := ip.To4(); ip4 != nil {
			buf = append(buf, IPv4)
			buf = append(buf, ip4...)
		} else {
			buf = append(buf, IPv6)
			buf = append(buf, ip...)
		}
	} else {
		buf = append(buf, DomainName, byte(len(host)))
		buf = append(buf, host...)
	}

	portBytes := make([]byte, 2)
	binary.BigEndian.PutUint16(portBytes, port)
	return append(buf, portBytes...)
}
