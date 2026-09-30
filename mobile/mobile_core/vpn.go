package mobile_core

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"sync/atomic"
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

	// tunEndpointSize 是 TUN link endpoint 的缓冲区大小
	tunEndpointSize = 1024

	// vpnNICID 是 netstack 中虚拟网卡的编号
	vpnNICID = 1

	// maxVPNConnections 是 TCP 转发器允许的并发连接上限
	maxVPNConnections = 65535

	// vpnRelayBufSize 是单条 VPN 连接的转发缓冲大小
	vpnRelayBufSize = 32 * 1024
)

// vpnAddr 是 vpnVirtualIP（10.0.0.2）的字节形式——netstack 的 AddAddress 需要定长数组。
var vpnAddr = [4]byte{10, 0, 0, 2}

// vpnAdapter VPN 适配器
type vpnAdapter struct {
	core       *CoreClient
	tunFile    *os.File
	netstack   *stack.Stack
	endpoint   *channel.Endpoint
	stopChan   chan struct{}
	wg         sync.WaitGroup
	localProxy net.Listener

	// cancel 用于在停止 VPN 时回收 context：keepAlive 依赖它退出。
	cancel context.CancelFunc

	// 累计流量。旧实现直接对 core.vpnStats 的字段做 `+=`，而多个并发连接
	// 会同时自增同一字段——既是数据竞争，这些字段也从未被读取过。
	upload   atomic.Int64
	download atomic.Int64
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

	adapter, err := c.buildVPNAdapter(fd)
	if err != nil {
		return err
	}

	c.vpnAdapter = adapter
	c.vpnActive = true
	c.vpnStats.ConnectedAt = time.Now().Unix()
	c.vpnStats.IsActive = true

	c.log("INFO", "VPN 已启动")
	c.notifyStatus("vpn_active")

	return nil
}

// buildVPNAdapter 组装 TUN 文件、本地代理、netstack 与转发器，并启动读写循环。
//
// 旧实现把这套构造逻辑和 5 处重复的清理代码混在 StartVPN 里，共 110 行。
// 现在构造失败一律经由 closeVPNResources 回滚，不再有漏关文件描述符的路径。
func (c *CoreClient) buildVPNAdapter(fd int32) (*vpnAdapter, error) {
	// 创建 TUN 文件
	tunFile := os.NewFile(uintptr(fd), "tun")
	if tunFile == nil {
		return nil, fmt.Errorf("failed to create TUN file from fd")
	}

	// 启动本地 SOCKS5 代理
	proxyListener, err := c.startLocalProxy()
	if err != nil {
		_ = tunFile.Close()
		return nil, fmt.Errorf("failed to start local proxy: %w", err)
	}

	netstack, endpoint, err := newVPNNetstack()
	if err != nil {
		closeVPNResources(tunFile, proxyListener)
		return nil, err
	}

	adapter := &vpnAdapter{
		core:       c,
		tunFile:    tunFile,
		netstack:   netstack,
		endpoint:   endpoint,
		stopChan:   make(chan struct{}),
		localProxy: proxyListener,
	}

	adapter.installForwarders()
	adapter.startLoops()

	return adapter, nil
}

// closeVPNResources 释放 TUN 文件与本地代理监听。nil 安全。
func closeVPNResources(tunFile *os.File, listener net.Listener) {
	if tunFile != nil {
		_ = tunFile.Close()
	}
	if listener != nil {
		_ = listener.Close()
	}
}

// newVPNNetstack 创建 gVisor netstack、TUN link endpoint，并完成网卡、路由与地址配置。
// 任何一步失败都会销毁 netstack，避免泄漏其内部的转发器与缓冲区。
func newVPNNetstack() (s *stack.Stack, ep *channel.Endpoint, err error) {
	s = stack.New(stack.Options{
		NetworkProtocols:   []stack.NetworkProtocolFactory{ipv4.NewProtocol},
		TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol},
	})

	defer func() {
		if err != nil {
			s.Close()
			s, ep = nil, nil
		}
	}()

	// 创建 TUN link endpoint
	ep = channel.New(tunEndpointSize, vpnMTU, "")
	ep.LinkEPCapabilities |= stack.CapabilityHardwareGSO

	if err = s.CreateNIC(vpnNICID, ep); err != nil {
		return nil, nil, fmt.Errorf("failed to create NIC: %v", err)
	}
	if err = s.EnableNIC(vpnNICID); err != nil {
		return nil, nil, fmt.Errorf("failed to enable NIC: %v", err)
	}

	// 添加路由（捕获所有流量）
	subnet, err := tcpip.ParseCIDR("0.0.0.0/0")
	if err != nil {
		return nil, nil, fmt.Errorf("failed to parse CIDR: %v", err)
	}
	if err = s.SetRouteTable([]tcpip.Route{{Destination: subnet, NIC: vpnNICID}}); err != nil {
		return nil, nil, fmt.Errorf("failed to set route: %v", err)
	}

	// 添加协议地址
	if err = s.AddAddress(vpnNICID, header.IPv4ProtocolNumber, tcpip.AddrFrom4(vpnAddr)); err != nil {
		return nil, nil, fmt.Errorf("failed to add address: %v", err)
	}

	return s, ep, nil
}

// installForwarders 注册 TCP / UDP 转发器。
func (a *vpnAdapter) installForwarders() {
	tcpForwarder := tcp.NewForwarder(a.netstack, 0, maxVPNConnections, a.handleTCP)
	a.netstack.SetTransportProtocolHandler(header.TCPProtocolNumber, tcpForwarder.HandlePacket)

	udpForwarder := udp.NewForwarder(a.netstack, a.handleUDP)
	a.netstack.SetTransportProtocolHandler(header.UDPProtocolNumber, udpForwarder.HandlePacket)
}

// startLoops 启动 TUN 读写循环与保活协程。
func (a *vpnAdapter) startLoops() {
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel

	a.wg.Add(2)
	go a.readFromTUN(ctx)
	go a.writeToTUN(ctx)

	go a.core.keepAlive(ctx)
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
		// 回收 context：否则 keepAlive 会一直挂到多路复用会话断开为止。
		if c.vpnAdapter.cancel != nil {
			c.vpnAdapter.cancel()
		}
		closeVPNResources(c.vpnAdapter.tunFile, c.vpnAdapter.localProxy)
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
		a.copyStream(remote, client, &a.upload)
	}()

	// remote -> client
	go func() {
		defer func() { done <- struct{}{} }()
		a.copyStream(client, remote, &a.download)
	}()

	<-done
}

// copyStream 把 src 的数据搬运到 dst，并把字节数累加到 counter。
//
// 旧实现在两个方向各抄了一遍同样的循环，且直接对共享的
// core.vpnStats.TotalUpload / TotalDownload 做 `+=`——多个并发连接会同时
// 自增同一字段，是实打实的数据竞争。改用适配器私有的原子计数器。
func (a *vpnAdapter) copyStream(dst, src net.Conn, counter *atomic.Int64) {
	buf := make([]byte, vpnRelayBufSize)
	for {
		n, err := src.Read(buf)
		if err != nil {
			return
		}
		if _, err := dst.Write(buf[:n]); err != nil {
			return
		}
		counter.Add(int64(n))
		a.reportTraffic()
	}
}

// reportTraffic 把累计流量推给上层回调。
func (a *vpnAdapter) reportTraffic() {
	if cb := a.core.statusCallback; cb != nil {
		cb.OnTrafficUpdate(a.upload.Load(), a.download.Load())
	}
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
