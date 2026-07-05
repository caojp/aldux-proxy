package proxy

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
)

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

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

	buf := make([]byte, 4096)
	n, err := conn.Read(buf)
	if err != nil || n == 0 {
		fmt.Printf("[HTTP Proxy] Failed to read request: %v\n", err)
		return
	}

	data := buf[:n]
	requestStr := string(data)

	fmt.Printf("[HTTP Proxy] Received request (%d bytes): %s\n", n, requestStr[:min(n, 100)])

	lines := strings.SplitN(requestStr, "\r\n", 2)
	if len(lines) == 0 {
		fmt.Printf("[HTTP Proxy] No lines found in request\n")
		return
	}

	firstLine := lines[0]
	parts := strings.SplitN(firstLine, " ", 3)
	if len(parts) < 2 {
		fmt.Printf("[HTTP Proxy] Invalid request format: %s\n", firstLine)
		return
	}

	method := parts[0]
	requestURI := parts[1]

	fmt.Printf("[HTTP Proxy] Method: %s, URI: %s\n", method, requestURI)

	var host string
	var port int

	if method == "CONNECT" {
		host = requestURI
		if strings.Contains(host, ":") {
			hp := strings.Split(host, ":")
			host = hp[0]
			port, _ = strconv.Atoi(hp[1])
		} else {
			port = 443
		}

		fmt.Printf("[HTTP Proxy] CONNECT to: %s:%d\n", host, port)

		targetConn, err := hp.forward("tcp", fmt.Sprintf("%s:%d", host, port))
		if err != nil {
			fmt.Printf("[HTTP Proxy] Failed to forward: %v\n", err)
			fmt.Fprintf(conn, "HTTP/1.1 502 Bad Gateway\r\n\r\n")
			return
		}
		defer targetConn.Close()

		fmt.Printf("[HTTP Proxy] Sending SOCKS5 request to node...\n")
		hp.sendSOCKS5Request(targetConn, host, port)

		socksResp, err := ReadResponse(targetConn)
		if err != nil {
			fmt.Printf("[HTTP Proxy] SOCKS5 response error: %v\n", err)
			fmt.Fprintf(conn, "HTTP/1.1 502 Bad Gateway\r\n\r\n")
			return
		}
		if socksResp.Reply != Succeeded {
			fmt.Printf("[HTTP Proxy] SOCKS5 response failed: reply: %d\n", socksResp.Reply)
			fmt.Fprintf(conn, "HTTP/1.1 502 Bad Gateway\r\n\r\n")
			return
		}

		fmt.Printf("[HTTP Proxy] SOCKS5 response succeeded, sending HTTP 200\n")
		fmt.Fprintf(conn, "HTTP/1.1 200 Connection Established\r\n\r\n")

		fmt.Printf("[HTTP Proxy] Starting data relay...\n")
		go func() {
			io.Copy(targetConn, conn)
			targetConn.Close()
		}()

		io.Copy(conn, targetConn)
		fmt.Printf("[HTTP Proxy] Data relay completed\n")
		return
	}

	hostStart := strings.Index(requestURI, "//")
	if hostStart == -1 {
		return
	}

	hostEnd := strings.Index(requestURI[hostStart+2:], "/")
	if hostEnd == -1 {
		hostEnd = len(requestURI) - hostStart - 2
	}

	hostPort := requestURI[hostStart+2 : hostStart+2+hostEnd]
	if strings.Contains(hostPort, ":") {
		hp := strings.Split(hostPort, ":")
		host = hp[0]
		port, _ = strconv.Atoi(hp[1])
	} else {
		host = hostPort
		port = 80
	}

	targetConn, err := hp.forward("tcp", fmt.Sprintf("%s:%d", host, port))
	if err != nil {
		fmt.Fprintf(conn, "HTTP/1.1 502 Bad Gateway\r\n\r\n")
		return
	}
	defer targetConn.Close()

	hp.sendSOCKS5Request(targetConn, host, port)

	socksResp, err := ReadResponse(targetConn)
	if err != nil || socksResp.Reply != Succeeded {
		fmt.Fprintf(conn, "HTTP/1.1 502 Bad Gateway\r\n\r\n")
		return
	}

	targetConn.Write(data)

	go func() {
		io.Copy(targetConn, conn)
	}()

	io.Copy(conn, targetConn)
}

func (hp *HTTPProxy) sendSOCKS5Request(conn net.Conn, host string, port int) {
	requestBytes := make([]byte, 0, 10+len(host))
	requestBytes = append(requestBytes, Version)
	requestBytes = append(requestBytes, Connect)
	requestBytes = append(requestBytes, 0x00)

	if ip := net.ParseIP(host); ip != nil {
		if ip4 := ip.To4(); ip4 != nil {
			requestBytes = append(requestBytes, IPv4)
			requestBytes = append(requestBytes, ip4...)
		} else {
			requestBytes = append(requestBytes, IPv6)
			requestBytes = append(requestBytes, ip...)
		}
	} else {
		requestBytes = append(requestBytes, DomainName)
		requestBytes = append(requestBytes, byte(len(host)))
		requestBytes = append(requestBytes, []byte(host)...)
	}

	portBytes := make([]byte, 2)
	binary.BigEndian.PutUint16(portBytes, uint16(port))
	requestBytes = append(requestBytes, portBytes...)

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
