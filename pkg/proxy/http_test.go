package proxy

import (
	"bufio"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// ============================================================================
// parseHostPort
// ============================================================================

func TestParseHostPort(t *testing.T) {
	cases := []struct {
		in       string
		def      int
		wantHost string
		wantPort int
	}{
		{"example.com:8080", 80, "example.com", 8080},
		{"example.com", 80, "example.com", 80},
		{"127.0.0.1:443", 80, "127.0.0.1", 443},
		{"[::1]:443", 80, "::1", 443}, // IPv6 需要去方括号
		{"[2001:db8::1]:8443", 80, "2001:db8::1", 8443},
		{"::1", 80, "::1", 80},                   // 裸 IPv6（无端口）→ 回落默认端口
		{"example.com:0", 80, "example.com", 80}, // 端口 0 视为非法
		{"example.com:-1", 80, "example.com", 80},
		{"example.com:abc", 80, "example.com", 80},
	}

	for _, tc := range cases {
		host, port, err := parseHostPort(tc.in, tc.def)
		if err != nil {
			t.Errorf("parseHostPort(%q, %d) returned error: %v", tc.in, tc.def, err)
			continue
		}
		if host != tc.wantHost || port != tc.wantPort {
			t.Errorf("parseHostPort(%q, %d) = (%q, %d), want (%q, %d)",
				tc.in, tc.def, host, port, tc.wantHost, tc.wantPort)
		}
	}
}

// ============================================================================
// parseAbsoluteURI
// ============================================================================

func TestParseAbsoluteURI(t *testing.T) {
	cases := []struct {
		in       string
		wantHost string
		wantPort int
		wantOK   bool
	}{
		{"http://example.com/", "example.com", 80, true},
		{"http://example.com", "example.com", 80, true},
		{"http://example.com:8080/path?q=1", "example.com", 8080, true},
		{"http://[::1]:8080/x", "::1", 8080, true},
		// 端口缺省值恒为 80，不区分 scheme——这是既有行为，此处只做锁定。
		{"https://example.com/x", "example.com", 80, true},
		{"/relative/path", "", 0, false},
		{"example.com/x", "", 0, false},
		{"", "", 0, false},
	}

	for _, tc := range cases {
		host, port, ok := parseAbsoluteURI(tc.in)
		if ok != tc.wantOK {
			t.Errorf("parseAbsoluteURI(%q) ok = %v, want %v", tc.in, ok, tc.wantOK)
			continue
		}
		if !ok {
			continue
		}
		if host != tc.wantHost || port != tc.wantPort {
			t.Errorf("parseAbsoluteURI(%q) = (%q, %d), want (%q, %d)",
				tc.in, host, port, tc.wantHost, tc.wantPort)
		}
	}
}

// ============================================================================
// readHTTPHeader / readRequest
// ============================================================================

func TestReadHTTPHeaderStopsAtBlankLine(t *testing.T) {
	raw := "GET http://example.com/ HTTP/1.1\r\nHost: example.com\r\n\r\nBODY"
	r := bufio.NewReader(strings.NewReader(raw))

	got, err := readHTTPHeader(r)
	if err != nil {
		t.Fatalf("readHTTPHeader: %v", err)
	}

	want := "GET http://example.com/ HTTP/1.1\r\nHost: example.com\r\n\r\n"
	if got != want {
		t.Fatalf("header = %q, want %q", got, want)
	}

	// 请求体必须留在 reader 里，供后续 Relay 转发。
	rest, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("read remaining body: %v", err)
	}
	if string(rest) != "BODY" {
		t.Fatalf("remaining = %q, want %q", rest, "BODY")
	}
}

func TestReadHTTPHeaderRejectsOversizedHeader(t *testing.T) {
	// 构造一个永远不出现空行、且超过 64KB 的请求头。
	var sb strings.Builder
	for sb.Len() <= 64*1024 {
		sb.WriteString("X-Pad: 0123456789012345678901234567890123456789\r\n")
	}
	r := bufio.NewReader(strings.NewReader(sb.String()))

	if _, err := readHTTPHeader(r); err == nil {
		t.Fatal("expected an error for a request header larger than 64KB")
	}
}

func TestReadRequestParsesConnect(t *testing.T) {
	raw := "CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\n"
	r := bufio.NewReader(strings.NewReader(raw))

	req, ok := readRequest(r)
	if !ok {
		t.Fatal("readRequest returned ok=false for a valid CONNECT")
	}
	if req.method != "CONNECT" {
		t.Errorf("method = %q, want %q", req.method, "CONNECT")
	}
	if req.requestURI != "example.com:443" {
		t.Errorf("requestURI = %q, want %q", req.requestURI, "example.com:443")
	}
	if req.rawHeader != raw {
		t.Errorf("rawHeader = %q, want the full header %q", req.rawHeader, raw)
	}
}

func TestReadRequestRejectsRequestLineWithoutURI(t *testing.T) {
	r := bufio.NewReader(strings.NewReader("GARBAGE\r\n\r\n"))

	if _, ok := readRequest(r); ok {
		t.Fatal("expected ok=false for a request line that has no URI")
	}
}

func TestReadRequestRejectsUnterminatedHeader(t *testing.T) {
	// 请求头没有以空行结尾就 EOF。
	r := bufio.NewReader(strings.NewReader("GET http://example.com/ HTTP/1.1\r\nHost: example.com\r\n"))

	if _, ok := readRequest(r); ok {
		t.Fatal("expected ok=false when the header never terminates")
	}
}

// ============================================================================
// 端到端：Handle
// ============================================================================

// startFakeUpstream 启动一个最小 SOCKS5 上游：接受一个连接、读完 CONNECT 请求、
// 回成功，然后精确读满 expectBytes 字节并原样回显。
func startFakeUpstream(t *testing.T, expectBytes int) (addr string, requests <-chan *Request, echoed <-chan string) {
	t.Helper()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = l.Close() })

	reqCh := make(chan *Request, 1)
	echoCh := make(chan string, 1)

	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		req, err := ReadRequest(conn)
		if err != nil {
			return
		}
		reqCh <- req

		if err := Reply(conn, Succeeded, UnspecifiedHost, 0); err != nil {
			return
		}

		buf := make([]byte, expectBytes)
		if _, err := io.ReadFull(conn, buf); err != nil {
			return
		}
		echoCh <- string(buf)
		_, _ = conn.Write(buf)

		// 保持连接，直到 Relay 因客户端关闭而拆掉整条链路。
		_, _ = io.Copy(io.Discard, conn)
	}()

	return l.Addr().String(), reqCh, echoCh
}

// dialFakeUpstream 返回一个忽略目标地址、一律打到假上游的 forward 函数。
func dialFakeUpstream(upstreamAddr string) func(string, string) (net.Conn, error) {
	return func(network, _ string) (net.Conn, error) {
		return net.Dial(network, upstreamAddr)
	}
}

func TestHTTPProxyHandleConnectTunnelsData(t *testing.T) {
	upstreamAddr, requests, echoed := startFakeUpstream(t, len("ping"))
	proxy := NewHTTPProxy("127.0.0.1:0", dialFakeUpstream(upstreamAddr))

	client, server := net.Pipe()
	defer client.Close()

	go proxy.Handle(server)

	if _, err := client.Write([]byte("CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\n")); err != nil {
		t.Fatalf("write request: %v", err)
	}

	// 1) 上游应收到解析后的目标地址
	select {
	case req := <-requests:
		if req.Command != Connect {
			t.Errorf("upstream command = %d, want CONNECT (%d)", req.Command, Connect)
		}
		if req.DstAddr != "example.com" || req.DstPort != 443 {
			t.Errorf("upstream got %s:%d, want example.com:443", req.DstAddr, req.DstPort)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("upstream never received a CONNECT request")
	}

	// 2) 客户端应收到 200 + 空行
	br := bufio.NewReader(client)
	_ = client.SetReadDeadline(time.Now().Add(2 * time.Second))

	statusLine, err := br.ReadString('\n')
	if err != nil {
		t.Fatalf("read status line: %v", err)
	}
	if !strings.Contains(statusLine, "200") {
		t.Fatalf("status line = %q, want a 200", statusLine)
	}
	if blank, err := br.ReadString('\n'); err != nil || blank != "\r\n" {
		t.Fatalf("expected an empty line after the status line, got %q (err=%v)", blank, err)
	}

	// 3) 隧道内的数据应原样往返
	if _, err := client.Write([]byte("ping")); err != nil {
		t.Fatalf("write body: %v", err)
	}

	select {
	case got := <-echoed:
		if got != "ping" {
			t.Fatalf("upstream received %q, want %q", got, "ping")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("upstream never received the tunnelled payload")
	}

	buf := make([]byte, len("ping"))
	if _, err := io.ReadFull(br, buf); err != nil {
		t.Fatalf("read echo: %v", err)
	}
	if string(buf) != "ping" {
		t.Fatalf("echo = %q, want %q", buf, "ping")
	}
}

func TestHTTPProxyHandlePlainHTTPForwardsRawHeader(t *testing.T) {
	header := "GET http://example.com/index.html HTTP/1.1\r\nHost: example.com\r\n\r\n"
	upstreamAddr, requests, echoed := startFakeUpstream(t, len(header))
	proxy := NewHTTPProxy("127.0.0.1:0", dialFakeUpstream(upstreamAddr))

	client, server := net.Pipe()
	defer client.Close()

	go proxy.Handle(server)

	if _, err := client.Write([]byte(header)); err != nil {
		t.Fatalf("write request: %v", err)
	}

	select {
	case req := <-requests:
		if req.DstAddr != "example.com" || req.DstPort != 80 {
			t.Errorf("upstream got %s:%d, want example.com:80", req.DstAddr, req.DstPort)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("upstream never received a CONNECT request")
	}

	// 非 CONNECT 请求的完整请求头必须原样转发（不做重写）。
	select {
	case got := <-echoed:
		if got != header {
			t.Errorf("forwarded header = %q, want %q", got, header)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the request header was never forwarded upstream")
	}
}

// 回归：上游地址必须用 net.JoinHostPort 拼装。
// 旧实现用 fmt.Sprintf("%s:%d", host, port)，IPv6 会拼出 ::1:443 这种非法
// 形式，net.Dial 必然失败——即 IPv6 目标的 CONNECT 一直是坏的。
func TestHTTPProxyConnectBuildsValidIPv6UpstreamAddress(t *testing.T) {
	var mu sync.Mutex
	var dialedAddr string

	proxy := NewHTTPProxy("127.0.0.1:0", func(network, addr string) (net.Conn, error) {
		mu.Lock()
		dialedAddr = addr
		mu.Unlock()
		return nil, errors.New("deliberately failing dial")
	})

	client, server := net.Pipe()
	defer client.Close()

	go proxy.Handle(server)

	if _, err := client.Write([]byte("CONNECT [::1]:443 HTTP/1.1\r\n\r\n")); err != nil {
		t.Fatalf("write request: %v", err)
	}

	_ = client.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 64)
	n, _ := client.Read(buf)
	if !strings.Contains(string(buf[:n]), "502") {
		t.Errorf("response = %q, want a 502 after the dial failure", buf[:n])
	}

	mu.Lock()
	got := dialedAddr
	mu.Unlock()

	if got != "[::1]:443" {
		t.Fatalf("forward() received %q, want %q (IPv6 literals need brackets)", got, "[::1]:443")
	}
}

// 上游握手失败时必须回 502，而不是挂住或泄漏连接。
func TestHTTPProxyHandleConnectReturns502WhenUpstreamRefuses(t *testing.T) {
	proxy := NewHTTPProxy("127.0.0.1:0", func(string, string) (net.Conn, error) {
		return nil, errors.New("upstream unreachable")
	})

	client, server := net.Pipe()
	defer client.Close()

	go proxy.Handle(server)

	if _, err := client.Write([]byte("CONNECT example.com:443 HTTP/1.1\r\n\r\n")); err != nil {
		t.Fatalf("write request: %v", err)
	}

	_ = client.SetReadDeadline(time.Now().Add(2 * time.Second))
	body, err := io.ReadAll(client)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	if !strings.Contains(string(body), "502") {
		t.Fatalf("response = %q, want a 502 Bad Gateway", body)
	}
}
