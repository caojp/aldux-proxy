package proxy

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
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

func (hp *HTTPProxy) Handle(conn net.Conn) {
	defer conn.Close()

	reader := bufio.NewReader(conn)
	req, err := http.ReadRequest(reader)
	if err != nil {
		return
	}

	fmt.Printf("[HTTP Proxy] Received request: %s %s Host: %s\n", req.Method, req.URL.String(), req.URL.Host)

	host := req.URL.Host
	if !strings.Contains(host, ":") {
		if req.URL.Scheme == "https" {
			host += ":443"
		} else {
			host += ":80"
		}
	}

	fmt.Printf("[HTTP Proxy] Forwarding to: %s\n", host)

	targetConn, err := hp.forward("tcp", host)
	if err != nil {
		fmt.Printf("[HTTP Proxy] Failed to forward: %v\n", err)
		resp := &http.Response{
			StatusCode: http.StatusBadGateway,
			Body:       io.NopCloser(strings.NewReader("Bad Gateway")),
		}
		resp.Write(conn)
		return
	}
	defer targetConn.Close()

	hostParts := strings.Split(host, ":")
	dstAddr := hostParts[0]
	dstPort, _ := strconv.Atoi(hostParts[1])

	requestBytes := make([]byte, 0, 10+len(dstAddr))
	requestBytes = append(requestBytes, Version)
	requestBytes = append(requestBytes, Connect)
	requestBytes = append(requestBytes, 0x00)

	if ip := net.ParseIP(dstAddr); ip != nil {
		if ip4 := ip.To4(); ip4 != nil {
			requestBytes = append(requestBytes, IPv4)
			requestBytes = append(requestBytes, ip4...)
		} else {
			requestBytes = append(requestBytes, IPv6)
			requestBytes = append(requestBytes, ip...)
		}
	} else {
		requestBytes = append(requestBytes, DomainName)
		requestBytes = append(requestBytes, byte(len(dstAddr)))
		requestBytes = append(requestBytes, []byte(dstAddr)...)
	}

	port := make([]byte, 2)
	binary.BigEndian.PutUint16(port, uint16(dstPort))
	requestBytes = append(requestBytes, port...)

	if _, err := targetConn.Write(requestBytes); err != nil {
		fmt.Printf("[HTTP Proxy] Failed to write SOCKS5 request: %v\n", err)
		resp := &http.Response{
			StatusCode: http.StatusBadGateway,
			Body:       io.NopCloser(strings.NewReader("Bad Gateway")),
		}
		resp.Write(conn)
		return
	}

	socksResp, err := ReadResponse(targetConn)
	if err != nil {
		fmt.Printf("[HTTP Proxy] Failed to read SOCKS5 response: %v\n", err)
		resp := &http.Response{
			StatusCode: http.StatusBadGateway,
			Body:       io.NopCloser(strings.NewReader("Bad Gateway")),
		}
		resp.Write(conn)
		return
	}

	if socksResp.Reply != Succeeded {
		fmt.Printf("[HTTP Proxy] SOCKS5 response failed: %d\n", socksResp.Reply)
		resp := &http.Response{
			StatusCode: http.StatusBadGateway,
			Body:       io.NopCloser(strings.NewReader("Bad Gateway")),
		}
		resp.Write(conn)
		return
	}

	if req.Method == http.MethodConnect {
		resp := &http.Response{
			StatusCode: http.StatusOK,
			ProtoMajor: 1,
			ProtoMinor: 1,
		}
		resp.Write(conn)

		go func() {
			io.Copy(targetConn, conn)
			targetConn.Close()
			conn.Close()
		}()

		io.Copy(conn, targetConn)
	} else {
		if req.ContentLength > 0 {
			req.Body = io.NopCloser(reader)
		}

		if err := req.Write(targetConn); err != nil {
			fmt.Printf("[HTTP Proxy] Failed to write HTTP request: %v\n", err)
			return
		}

		resp, err := http.ReadResponse(bufio.NewReader(targetConn), req)
		if err != nil {
			fmt.Printf("[HTTP Proxy] Failed to read HTTP response: %v\n", err)
			return
		}

		if err := resp.Write(conn); err != nil {
			fmt.Printf("[HTTP Proxy] Failed to write HTTP response: %v\n", err)
		}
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

func (ua *UDPRelay) Handle(conn net.Conn) {
	defer conn.Close()

	buf := make([]byte, 1024)
	n, err := conn.Read(buf)
	if err != nil {
		return
	}

	_ = n

	host := "127.0.0.1:0"

	conn.Write([]byte(fmt.Sprintf("%s:%d", host, 0)))

	<-make(chan struct{})
}
