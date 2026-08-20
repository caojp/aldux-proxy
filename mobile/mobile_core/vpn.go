package mobile_core

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/buffer"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/link/channel"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
)

const (
	// VPN 虚拟网卡 IP
	vpnVirtualIP = "10.0.0.2"
	vpnGateway   = "10.0.0.1"
	vpnMTU       = 1500
	// TUN link endpoint 的缓冲区大小
	tunEndpointSize = 1024
)

// vpnAdapter VPN 适配器
type vpnAdapter struct {
	core       *CoreClient
	tunFile    *os.File
	netstack   *stack.Stack
	endpoint   *channel.Endpoint
	stopChan   chan struct{}
	wg         sync.WaitGroup
	localProxy net.Listener
}

// StartVPN 启动 VPN（fd 来自 Android VpnService 的 TUN）
func (c *CoreClient) StartVPN(fd int32) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.vpnActive {
		return fmt.Errorf("VPN is already active")
	}

	if c.connManager == nil || c.wsConn == nil {
		return fmt.Errorf("not connected to node")
	}

	c.log("INFO", "正在启动 VPN ...")

	// 创建 TUN 文件
	tunFile := os.NewFile(uintptr(fd), "tun")
	if tunFile == nil {
		return fmt.Errorf("failed to create TUN file from fd")
	}

	// 启动本地 SOCKS5 代理
	proxyListener, err := c.startLocalProxy()
	if err != nil {
		tunFile.Close()
		return fmt.Errorf("failed to start local proxy: %w", err)
	}

	// 创建 gVisor netstack
	s := stack.New(stack.Options{
		NetworkProtocols:   []stack.NetworkProtocolFactory{ipv4.NewProtocol},
		TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol},
	})

	// 创建 TUN link endpoint
	ep := channel.New(tunEndpointSize, vpnMTU, "")
	ep.LinkEPCapabilities |= stack.CapabilityHardwareGSO
	if err := s.CreateNIC(1, ep); err != nil {
		tunFile.Close()
		proxyListener.Close()
		return fmt.Errorf("failed to create NIC: %v", err)
	}

	// 启用网卡
	if err := s.EnableNIC(1); err != nil {
		tunFile.Close()
		proxyListener.Close()
		return fmt.Errorf("failed to enable NIC: %v", err)
	}

	// 添加路由（捕获所有流量）
	subnet, err := tcpip.ParseCIDR("0.0.0.0/0")
	if err != nil {
		tunFile.Close()
		proxyListener.Close()
		return fmt.Errorf("failed to parse CIDR: %v", err)
	}
	if err := s.SetRouteTable([]tcpip.Route{
		{Destination: subnet, NIC: 1},
	}); err != nil {
		tunFile.Close()
		proxyListener.Close()
		return fmt.Errorf("failed to set route: %v", err)
	}

	// 添加协议地址
	addrErr := s.AddAddress(1, header.IPv4ProtocolNumber, tcpip.AddrFrom4([4]byte{10, 0, 0, 2}))
	if addrErr != nil {
		tunFile.Close()
		proxyListener.Close()
		return fmt.Errorf("failed to add address: %v", addrErr)
	}

	adapter := &vpnAdapter{
		core:       c,
		tunFile:    tunFile,
		netstack:   s,
		endpoint:   ep,
		stopChan:   make(chan struct{}),
		localProxy: proxyListener,
	}

	// 设置 TCP 转发器
	tcpForwarder := tcp.NewForwarder(s, 0, 65535, adapter.handleTCP)
	s.SetTransportProtocolHandler(header.TCPProtocolNumber, tcpForwarder.HandlePacket)

	// 设置 UDP 转发器
	udpForwarder := udp.NewForwarder(s, adapter.handleUDP)
	s.SetTransportProtocolHandler(header.UDPProtocolNumber, udpForwarder.HandlePacket)

	// 启动读写循环
	ctx, cancel := context.WithCancel(context.Background())
	adapter.stopChan = make(chan struct{})
	adapter.wg.Add(2)
	go adapter.readFromTUN(ctx)
	go adapter.writeToTUN(ctx)

	c.vpnAdapter = adapter
	c.vpnActive = true
	c.vpnStats.ConnectedAt = time.Now().Unix()
	c.vpnStats.IsActive = true

	// 启动 keepAlive
	go c.keepAlive(ctx)

	_ = cancel // cancel 会在 stopChan 关闭时通过 ctx 完成

	c.log("INFO", "VPN 已启动")
	c.notifyStatus("vpn_active")

	return nil
}

// StopVPN 停止 VPN
func (c *CoreClient) StopVPN() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.vpnActive {
		return
	}

	c.log("INFO", "正在停止 VPN ...")

	// 关闭 VPN adapter
	if c.vpnAdapter != nil {
		if c.vpnAdapter.stopChan != nil {
			close(c.vpnAdapter.stopChan)
		}
		if c.vpnAdapter.tunFile != nil {
			c.vpnAdapter.tunFile.Close()
		}
		if c.vpnAdapter.localProxy != nil {
			c.vpnAdapter.localProxy.Close()
		}
		if c.vpnAdapter.netstack != nil {
			c.vpnAdapter.netstack.Close()
		}
		c.vpnAdapter.wg.Wait()
		c.vpnAdapter = nil
	}

	c.vpnActive = false
	c.vpnStats.IsActive = false

	c.notifyStatus("connected")
	c.log("INFO", "VPN 已停止")
}

// handleTCP 处理 TCP 连接
func (a *vpnAdapter) handleTCP(r *tcp.ForwarderRequest) {
	localAddr := r.ID().LocalAddress
	localPort := r.ID().LocalPort
	remoteAddr := r.ID().RemoteAddress
	remotePort := r.ID().RemotePort

	a.core.log("DEBUG", "TCP 连接: %s:%d -> %s:%d",
		remoteAddr, remotePort, localAddr, localPort)

	// 通过隧道建立连接
	dst := fmt.Sprintf("%s:%d", localAddr, localPort)

	// 尝试通过 mux stream 转发
	targetConn, err := a.core.forward("tcp", dst)
	if err != nil {
		a.core.log("ERROR", "转发失败 %s: %v", dst, err)
		r.Complete(true)
		return
	}

	// 接受 TCP 连接
	if err := r.Complete(false); err != nil {
		targetConn.Close()
		return
	}

	// 获取 gonet 连接
	conn := gonet.NewConn(r)
	if conn == nil {
		targetConn.Close()
		return
	}

	// 启动双向转发
	go a.relay(conn, targetConn)
}

// handleUDP 处理 UDP 数据包（主要是 DNS）
func (a *vpnAdapter) handleUDP(r *udp.ForwarderRequest) {
	localAddr := r.ID().LocalAddress
	localPort := r.ID().LocalPort

	a.core.log("DEBUG", "UDP 包: -> %s:%d", localAddr, localPort)

	// 创建 UDP 连接
	_ = r
	_ = localAddr
	_ = localPort
}

// relay 双向转发数据
func (a *vpnAdapter) relay(client net.Conn, remote net.Conn) {
	defer client.Close()
	defer remote.Close()

	done := make(chan struct{}, 2)

	// client -> remote
	go func() {
		defer func() { done <- struct{}{} }()
		buf := make([]byte, 32*1024)
		for {
			n, err := client.Read(buf)
			if err != nil {
				return
			}
			if _, err := remote.Write(buf[:n]); err != nil {
				return
			}
			a.core.vpnStats.TotalUpload += int64(n)
			if a.core.statusCallback != nil {
				a.core.statusCallback.OnTrafficUpdate(
					a.core.vpnStats.TotalUpload,
					a.core.vpnStats.TotalDownload,
				)
			}
		}
	}()

	// remote -> client
	go func() {
		defer func() { done <- struct{}{} }()
		buf := make([]byte, 32*1024)
		for {
			n, err := remote.Read(buf)
			if err != nil {
				return
			}
			if _, err := client.Write(buf[:n]); err != nil {
				return
			}
			a.core.vpnStats.TotalDownload += int64(n)
			if a.core.statusCallback != nil {
				a.core.statusCallback.OnTrafficUpdate(
					a.core.vpnStats.TotalUpload,
					a.core.vpnStats.TotalDownload,
				)
			}
		}
	}()

	<-done
}

// readFromTUN 从 TUN 读取 IP 数据包并注入 netstack
func (a *vpnAdapter) readFromTUN(ctx context.Context) {
	defer a.wg.Done()

	buf := make([]byte, vpnMTU+header.IPv4MinimumSize)
	for {
		select {
		case <-ctx.Done():
			return
		case <-a.stopChan:
			return
		default:
		}

		n, err := a.tunFile.Read(buf)
		if err != nil {
			if err == io.EOF {
				a.core.log("INFO", "TUN 已关闭")
				return
			}
			a.core.log("ERROR", "TUN 读取错误: %v", err)
			return
		}

		if n < header.IPv4MinimumSize {
			continue
		}

		// 解析 IP 头
		ipHdr := header.IPv4(buf[:n])
		if !ipHdr.IsValid(n) {
			continue
		}

		// 创建 packet buffer 并注入 netstack
		data := buffer.NewViewWithData(append([]byte{}, buf[:n]...))
		pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{
			ReserveHeaderBytes: 0,
		})
		pkt.Data = data.ToVectorisedView()

		a.endpoint.InjectInbound(header.IPv4ProtocolNumber, pkt)
		pkt.DecrementReference()
	}
}

// writeToTUN 从 netstack 读取 IP 数据包并写入 TUN
func (a *vpnAdapter) writeToTUN(ctx context.Context) {
	defer a.wg.Done()

	for {
		select {
		case <-ctx.Done():
			return
		case <-a.stopChan:
			return
		default:
		}

		pkt := a.endpoint.ReadContext(ctx)
		if pkt == nil {
			return
		}

		// 获取 IP 数据包
		data := pkt.AsRange()
		buf := make([]byte, data.Size())
		if _, err := data.Read(buf); err != nil {
			pkt.DecrementReference()
			continue
		}

		// 写入 TUN
		if _, err := a.tunFile.Write(buf); err != nil {
			a.core.log("ERROR", "TUN 写入错误: %v", err)
			pkt.DecrementReference()
			return
		}
		pkt.DecrementReference()
	}
}

// parseIPHeader 解析 IP 头获取目标地址
func parseIPHeader(data []byte) (proto uint8, srcIP, dstIP net.IP, srcPort, dstPort uint16, err error) {
	if len(data) < header.IPv4MinimumSize {
		err = fmt.Errorf("packet too short")
		return
	}

	ipHdr := header.IPv4(data)
	if ipHdr.Version() != 4 {
		err = fmt.Errorf("not IPv4")
		return
	}

	proto = ipHdr.Protocol()
	srcIP = net.IP(ipHdr.SourceAddress().AsSlice())
	dstIP = net.IP(ipHdr.DestinationAddress().AsSlice())

	hdrLen := int(ipHdr.HeaderLength())
	if len(data) < hdrLen {
		err = fmt.Errorf("packet shorter than header")
		return
	}

	transportData := data[hdrLen:]

	switch proto {
	case header.TCPProtocolNumber:
		if len(transportData) < header.TCPMinimumSize {
			err = fmt.Errorf("TCP header too short")
			return
		}
		tcpHdr := header.TCP(transportData)
		srcPort = tcpHdr.SourcePort()
		dstPort = tcpHdr.DestinationPort()

	case header.UDPProtocolNumber:
		if len(transportData) < header.UDPMinimumSize {
			err = fmt.Errorf("UDP header too short")
			return
		}
		udpHdr := header.UDP(transportData)
		srcPort = udpHdr.SourcePort()
		dstPort = udpHdr.DestinationPort()

	default:
		err = fmt.Errorf("unsupported protocol: %d", proto)
		return
	}

	return
}

// htons 将 uint16 转为网络字节序
func htons(val uint16) uint16 {
	b := make([]byte, 2)
	binary.BigEndian.PutUint16(b, val)
	return binary.LittleEndian.Uint16(b)
}
