package proxy

import (
	"bufio"
	"bytes"
	"fmt"
	"net"
	"strconv"
	"strings"
)

const (
	// httpProxyBufSize 是包装客户端连接的读缓冲大小。
	httpProxyBufSize = 8192

	// defaultConnectPort 是 CONNECT 请求未显式指定端口时的缺省端口。
	defaultConnectPort = 443

	// defaultHTTPPort 是绝对 URI 请求未显式指定端口时的缺省端口。
	defaultHTTPPort = 80
)

type HTTPProxy struct {
	listenAddr string
	forward    func(network, addr string) (net.Conn, error)
}

func NewHTTPProxy(listenAddr string, forward func(network, addr string) (net.Conn, error)) *HTTPProxy {
	return &HTTPProxy{
		listenAddr: listenAddr,
		forward:    forward,
	}
}

// readHTTPHeader 循环读取直到完整的 HTTP 请求头（以 \r\n\r\n 结尾）
// 返回完整的请求头字符串，reader 中可能还缓冲了请求体数据
func readHTTPHeader(reader *bufio.Reader) (string, error) {
	var buf bytes.Buffer
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return "", err
		}
		buf.WriteString(line)
		// 空行表示请求头结束
		if line == "\r\n" || line == "\n" {
			break
		}
		// 防止过大的请求头导致内存耗尽
		if buf.Len() > 64*1024 {
			return "", fmt.Errorf("request header too large")
		}
	}
	return buf.String(), nil
}

// parseHostPort 解析 host:port，正确处理 IPv6 地址（如 [::1]:443）
func parseHostPort(hostPort string, defaultPort int) (string, int, error) {
	if h, p, err := net.SplitHostPort(hostPort); err == nil {
		port, err := strconv.Atoi(p)
		if err != nil || port <= 0 {
			port = defaultPort
		}
		return h, port, nil
	}
	return hostPort, defaultPort, nil
}

// httpRequestLine 是代理关心的那部分请求信息。
type httpRequestLine struct {
	method     string
	requestURI string
	rawHeader  string // 完整请求头（含结尾空行），非 CONNECT 时原样转发
}

// Handle 处理一个 HTTP 代理连接。
// CONNECT 走隧道；其余按绝对 URI（http://host/path）转发。
func (hp *HTTPProxy) Handle(conn net.Conn) {
	defer conn.Close()

	// 用 bufio.Reader 包装 conn，支持循环读取完整请求头。
	// 后续数据转发必须使用 reader 而非 conn，因为 reader 可能已缓冲部分请求体。
	reader := bufio.NewReaderSize(conn, httpProxyBufSize)

	request, ok := readRequest(reader)
	if !ok {
		return
	}

	if request.method == "CONNECT" {
		hp.handleConnect(conn, reader, request)
		return
	}
	hp.handlePlainHTTP(conn, reader, request)
}

// readRequest 读取并解析请求头。失败时返回 ok=false（原因已打印）。
func readRequest(reader *bufio.Reader) (httpRequestLine, bool) {
	rawHeader, err := readHTTPHeader(reader)
	if err != nil {
		fmt.Printf("[HTTP Proxy] Failed to read request: %v\n", err)
		return httpRequestLine{}, false
	}

	fmt.Printf("[HTTP Proxy] Received request (%d bytes): %s\n",
		len(rawHeader), rawHeader[:min(len(rawHeader), 100)])

	// 只看 request-line（首行）。
	firstLine, _, _ := strings.Cut(rawHeader, "\r\n")
	parts := strings.SplitN(firstLine, " ", 3)
	if len(parts) < 2 {
		fmt.Printf("[HTTP Proxy] Invalid request format: %s\n", firstLine)
		return httpRequestLine{}, false
	}

	fmt.Printf("[HTTP Proxy] Method: %s, URI: %s\n", parts[0], parts[1])
	return httpRequestLine{method: parts[0], requestURI: parts[1], rawHeader: rawHeader}, true
}

// handleConnect 处理 CONNECT：建立隧道后回 200，再双向转发。
func (hp *HTTPProxy) handleConnect(conn net.Conn, reader *bufio.Reader, request httpRequestLine) {
	host, port, _ := parseHostPort(request.requestURI, defaultConnectPort)
	fmt.Printf("[HTTP Proxy] CONNECT to: %s:%d\n", host, port)

	targetConn, ok := hp.dialUpstream(conn, host, port)
	if !ok {
		return
	}
	defer targetConn.Close()

	fmt.Printf("[HTTP Proxy] SOCKS5 response succeeded, sending HTTP 200\n")
	_, _ = fmt.Fprintf(conn, "HTTP/1.1 200 Connection Established\r\n\r\n")

	fmt.Printf("[HTTP Proxy] Starting data relay...\n")
	// 用 reader 而非 conn，确保 reader 中缓冲的数据被正确转发。
	Relay(conn, targetConn, reader, nil)
	fmt.Printf("[HTTP Proxy] Data relay completed\n")
}

// handlePlainHTTP 处理非 CONNECT 的绝对 URI 请求。
func (hp *HTTPProxy) handlePlainHTTP(conn net.Conn, reader *bufio.Reader, request httpRequestLine) {
	host, port, ok := parseAbsoluteURI(request.requestURI)
	if !ok {
		return
	}

	targetConn, ok := hp.dialUpstream(conn, host, port)
	if !ok {
		return
	}
	defer targetConn.Close()

	// 原样转发完整请求头（不改写）。
	_, _ = targetConn.Write([]byte(request.rawHeader))

	// 用 reader 而非 conn，确保 reader 中缓冲的请求体数据被正确转发。
	Relay(conn, targetConn, reader, nil)
}

// dialUpstream 通过 forward 建立到 host:port 的上游连接并完成 SOCKS5 握手。
// 任一步失败都会向客户端回 502 并返回 ok=false；失败时不会泄漏 targetConn。
//
// 两条路径（CONNECT / 普通 HTTP）的握手过程完全一致，旧实现把它写了两遍。
func (hp *HTTPProxy) dialUpstream(conn net.Conn, host string, port int) (net.Conn, bool) {
	// net.JoinHostPort 会为 IPv6 补上方括号。旧实现用 fmt.Sprintf("%s:%d")
	// 拼地址，拿到的是 ::1:443 这种非法形式，IPv6 目标必然拨号失败。
	addr := net.JoinHostPort(host, strconv.Itoa(port))

	targetConn, err := hp.forward("tcp", addr)
	if err != nil {
		fmt.Printf("[HTTP Proxy] Failed to forward: %v\n", err)
		writeBadGateway(conn)
		return nil, false
	}

	fmt.Printf("[HTTP Proxy] Sending SOCKS5 request to node...\n")
	hp.sendSOCKS5Request(targetConn, host, port)

	resp, err := ReadResponse(targetConn)
	if err != nil {
		fmt.Printf("[HTTP Proxy] SOCKS5 response error: %v\n", err)
		_ = targetConn.Close()
		writeBadGateway(conn)
		return nil, false
	}
	if resp.Reply != Succeeded {
		fmt.Printf("[HTTP Proxy] SOCKS5 response failed: reply: %d\n", resp.Reply)
		_ = targetConn.Close()
		writeBadGateway(conn)
		return nil, false
	}

	return targetConn, true
}

// writeBadGateway 向客户端回 502。
func writeBadGateway(conn net.Conn) {
	_, _ = fmt.Fprintf(conn, "HTTP/1.1 502 Bad Gateway\r\n\r\n")
}

// parseAbsoluteURI 从 "http://host[:port]/path" 中取出 host 与端口。
func parseAbsoluteURI(requestURI string) (string, int, bool) {
	hostStart := strings.Index(requestURI, "//")
	if hostStart == -1 {
		return "", 0, false
	}

	// "//" 之后到第一个 "/" 之前就是 authority 段；没有 "/" 时取到结尾。
	hostPort, _, _ := strings.Cut(requestURI[hostStart+2:], "/")

	host, port, _ := parseHostPort(hostPort, defaultHTTPPort)
	return host, port, true
}

// sendSOCKS5Request 把 host:port 以 SOCKS5 CONNECT 报文形式写入上游节点连接。
func (hp *HTTPProxy) sendSOCKS5Request(conn net.Conn, host string, port int) {
	requestBytes := buildConnectRequest(host, uint16(port))

	fmt.Printf("[HTTP Proxy] SOCKS5 request bytes: %v (length: %d)\n", requestBytes, len(requestBytes))

	n, err := conn.Write(requestBytes)
	if err != nil {
		fmt.Printf("[HTTP Proxy] Failed to write SOCKS5 request: %v\n", err)
	} else {
		fmt.Printf("[HTTP Proxy] SOCKS5 request written: %d bytes\n", n)
	}
}

func (hp *HTTPProxy) Listen() (net.Listener, error) {
	return net.Listen("tcp", hp.listenAddr)
}

func (hp *HTTPProxy) Close() error {
	return nil
}

type UDPRelay struct {
	listenAddr string
	relay      func(network, addr string) (net.Conn, error)
}

func NewUDPRelay(listenAddr string, relay func(network, addr string) (net.Conn, error)) *UDPRelay {
	return &UDPRelay{
		listenAddr: listenAddr,
		relay:      relay,
	}
}

// Handle 是 UDP 中继的占位实现——尚未接入转发逻辑。
// 注意：它会一直阻塞直到连接被外部关闭，调用方不要同步等待它返回。
func (ua *UDPRelay) Handle(conn net.Conn) {
	defer conn.Close()

	buf := make([]byte, 1024)
	n, err := conn.Read(buf)
	if err != nil {
		return
	}

	_ = n

	host := "127.0.0.1:0"

	_, _ = conn.Write([]byte(fmt.Sprintf("%s:%d", host, 0)))

	<-make(chan struct{})
}
