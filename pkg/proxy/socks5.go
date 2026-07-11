package proxy

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
)

const (
	Version            = 5
	NoAuth            = 0
	MethodNoAcceptable = 0xFF
	Connect           = 1
	Bind              = 2
	UDPAssociate      = 3
	IPv4              = 1
	DomainName        = 3
	IPv6              = 4
	Succeeded         = 0
	GeneralFailure    = 1
	NotAllowed        = 2
	NetworkUnreachable = 3
	HostUnreachable   = 4
	ConnectionRefused = 5
	TTLExpired        = 6
	CommandNotSupported = 7
	AddressNotSupported = 8
)

type Request struct {
	Version  byte
	Command  byte
	DstAddr  string
	DstPort  uint16
}

type Response struct {
	Version  byte
	Reply    byte
	BndAddr  string
	BndPort  uint16
}

func ReadRequest(conn net.Conn) (*Request, error) {
	header := make([]byte, 4)
	n, err := io.ReadFull(conn, header)
	if err != nil {
		return nil, err
	}

	fmt.Printf("[Proxy] ReadRequest: header bytes: %v (read: %d bytes)\n", header[:n], n)

	if header[0] != Version {
		return nil, fmt.Errorf("unsupported socks version: %d", header[0])
	}

	req := &Request{
		Version: header[0],
		Command: header[1],
	}

	var addr string
	switch header[3] {
	case IPv4:
		ip := make([]byte, 4)
		if _, err := io.ReadFull(conn, ip); err != nil {
			return nil, err
		}
		addr = net.IP(ip).String()
	case DomainName:
		lenByte := make([]byte, 1)
		if _, err := io.ReadFull(conn, lenByte); err != nil {
			return nil, err
		}
		domain := make([]byte, lenByte[0])
		if _, err := io.ReadFull(conn, domain); err != nil {
			return nil, err
		}
		addr = string(domain)
	case IPv6:
		ip := make([]byte, 16)
		if _, err := io.ReadFull(conn, ip); err != nil {
			return nil, err
		}
		addr = net.IP(ip).String()
	default:
		return nil, fmt.Errorf("unsupported address type: %d", header[3])
	}

	port := make([]byte, 2)
	if _, err := io.ReadFull(conn, port); err != nil {
		return nil, err
	}

	req.DstAddr = addr
	req.DstPort = binary.BigEndian.Uint16(port)

	return req, nil
}

func WriteResponse(conn net.Conn, resp *Response) error {
	buf := make([]byte, 0, 10)
	buf = append(buf, resp.Version)
	buf = append(buf, resp.Reply)
	buf = append(buf, 0x00)

	ip := net.ParseIP(resp.BndAddr)
	if ip == nil {
		buf = append(buf, DomainName)
		buf = append(buf, byte(len(resp.BndAddr)))
		buf = append(buf, []byte(resp.BndAddr)...)
	} else if ip4 := ip.To4(); ip4 != nil {
		buf = append(buf, IPv4)
		buf = append(buf, ip4...)
	} else {
		buf = append(buf, IPv6)
		buf = append(buf, ip...)
	}

	port := make([]byte, 2)
	binary.BigEndian.PutUint16(port, resp.BndPort)
	buf = append(buf, port...)

	_, err := conn.Write(buf)
	return err
}

func ReadResponse(conn net.Conn) (*Response, error) {
	header := make([]byte, 4)
	if _, err := io.ReadFull(conn, header); err != nil {
		return nil, err
	}

	fmt.Printf("[Proxy] ReadResponse: header bytes: %v\n", header)

	if header[0] != Version {
		return nil, fmt.Errorf("unsupported socks version: %d (expected %d), raw bytes: %v", header[0], Version, header)
	}

	resp := &Response{
		Version: header[0],
		Reply:   header[1],
	}

	var addr string
	switch header[3] {
	case IPv4:
		ip := make([]byte, 4)
		if _, err := io.ReadFull(conn, ip); err != nil {
			return nil, err
		}
		addr = net.IP(ip).String()
	case DomainName:
		lenByte := make([]byte, 1)
		if _, err := io.ReadFull(conn, lenByte); err != nil {
			return nil, err
		}
		domain := make([]byte, lenByte[0])
		if _, err := io.ReadFull(conn, domain); err != nil {
			return nil, err
		}
		addr = string(domain)
	case IPv6:
		ip := make([]byte, 16)
		if _, err := io.ReadFull(conn, ip); err != nil {
			return nil, err
		}
		addr = net.IP(ip).String()
	default:
		return nil, fmt.Errorf("unsupported address type: %d", header[3])
	}

	port := make([]byte, 2)
	if _, err := io.ReadFull(conn, port); err != nil {
		return nil, err
	}

	resp.BndAddr = addr
	resp.BndPort = binary.BigEndian.Uint16(port)

	return resp, nil
}

func Handshake(conn net.Conn) error {
	header := make([]byte, 2)
	if _, err := io.ReadFull(conn, header); err != nil {
		fmt.Printf("[SOCKS5] Handshake: failed to read header: %v\n", err)
		return err
	}

	fmt.Printf("[SOCKS5] Handshake: version=%d, nMethods=%d\n", header[0], header[1])

	if header[0] != Version {
		return fmt.Errorf("unsupported socks version: %d", header[0])
	}

	nMethods := int(header[1])
	methods := make([]byte, nMethods)
	if _, err := io.ReadFull(conn, methods); err != nil {
		fmt.Printf("[SOCKS5] Handshake: failed to read methods: %v\n", err)
		return err
	}

	fmt.Printf("[SOCKS5] Handshake: methods=%v\n", methods)

	hasNoAuth := false
	for _, m := range methods {
		if m == NoAuth {
			hasNoAuth = true
			break
		}
	}

	if !hasNoAuth {
		conn.Write([]byte{Version, MethodNoAcceptable})
		return fmt.Errorf("no acceptable auth method")
	}

	_, err := conn.Write([]byte{Version, NoAuth})
	if err != nil {
		fmt.Printf("[SOCKS5] Handshake: failed to write response: %v\n", err)
	}
	fmt.Printf("[SOCKS5] Handshake: success, selected NoAuth\n")
	return err
}

type Socks5Proxy struct {
	forward func(network, addr string) (net.Conn, error)
}

func NewSocks5Proxy(forward func(network, addr string) (net.Conn, error)) *Socks5Proxy {
	return &Socks5Proxy{
		forward: forward,
	}
}

func (sp *Socks5Proxy) Handle(conn net.Conn) {
	defer conn.Close()

	if err := Handshake(conn); err != nil {
		fmt.Printf("[SOCKS5] Handle: handshake failed: %v\n", err)
		return
	}

	req, err := ReadRequest(conn)
	if err != nil {
		fmt.Printf("[SOCKS5] Handle: failed to read request: %v\n", err)
		return
	}

	fmt.Printf("[SOCKS5] Handle: request: cmd=%d, dst=%s:%d\n", req.Command, req.DstAddr, req.DstPort)

	if req.Command != Connect {
		fmt.Printf("[SOCKS5] Handle: unsupported command: %d\n", req.Command)
		WriteResponse(conn, &Response{
			Version: Version,
			Reply:   CommandNotSupported,
			BndAddr: "0.0.0.0",
			BndPort: 0,
		})
		return
	}

	targetAddr := fmt.Sprintf("%s:%d", req.DstAddr, req.DstPort)
	targetConn, err := sp.forward("tcp", targetAddr)
	if err != nil {
		fmt.Printf("[SOCKS5] Handle: forward failed: %v\n", err)
		WriteResponse(conn, &Response{
			Version: Version,
			Reply:   ConnectionRefused,
			BndAddr: "0.0.0.0",
			BndPort: 0,
		})
		return
	}
	defer targetConn.Close()

	// 将完整的SOCKS5请求转发到节点端
	requestBytes := make([]byte, 0, 10+len(req.DstAddr))
	requestBytes = append(requestBytes, Version)
	requestBytes = append(requestBytes, req.Command)
	requestBytes = append(requestBytes, 0x00)

	if ip := net.ParseIP(req.DstAddr); ip != nil {
		if ip4 := ip.To4(); ip4 != nil {
			requestBytes = append(requestBytes, IPv4)
			requestBytes = append(requestBytes, ip4...)
		} else {
			requestBytes = append(requestBytes, IPv6)
			requestBytes = append(requestBytes, ip...)
		}
	} else {
		requestBytes = append(requestBytes, DomainName)
		requestBytes = append(requestBytes, byte(len(req.DstAddr)))
		requestBytes = append(requestBytes, []byte(req.DstAddr)...)
	}

	port := make([]byte, 2)
	binary.BigEndian.PutUint16(port, req.DstPort)
	requestBytes = append(requestBytes, port...)

	fmt.Printf("[SOCKS5] Handle: sending SOCKS5 request to node: %v (length: %d)\n", requestBytes, len(requestBytes))

	if _, err := targetConn.Write(requestBytes); err != nil {
		fmt.Printf("[SOCKS5] Handle: failed to write request to node: %v\n", err)
		WriteResponse(conn, &Response{
			Version: Version,
			Reply:   ConnectionRefused,
			BndAddr: "0.0.0.0",
			BndPort: 0,
		})
		return
	}

	// 读取节点端的响应
	resp, err := ReadResponse(targetConn)
	if err != nil {
		fmt.Printf("[SOCKS5] Handle: failed to read node response: %v\n", err)
		WriteResponse(conn, &Response{
			Version: Version,
			Reply:   GeneralFailure,
			BndAddr: "0.0.0.0",
			BndPort: 0,
		})
		return
	}

	fmt.Printf("[SOCKS5] Handle: node response: reply=%d, sending to client\n", resp.Reply)

	if err := WriteResponse(conn, resp); err != nil {
		fmt.Printf("[SOCKS5] Handle: failed to write response to client: %v\n", err)
		return
	}

	fmt.Printf("[SOCKS5] Handle: starting data relay for %s:%d\n", req.DstAddr, req.DstPort)

	go func() {
		n, _ := io.Copy(targetConn, conn)
		fmt.Printf("[SOCKS5] Handle: upload relay done: %d bytes for %s:%d\n", n, req.DstAddr, req.DstPort)
		targetConn.Close()
		conn.Close()
	}()

	n, _ := io.Copy(conn, targetConn)
	fmt.Printf("[SOCKS5] Handle: download relay done: %d bytes for %s:%d\n", n, req.DstAddr, req.DstPort)
}
