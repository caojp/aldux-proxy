package mobile_core

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/link/channel"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
	"gvisor.dev/gvisor/pkg/waiter"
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

// vpnAddr 是 vpnVirtualIP（10.0.0.2）的字节形式——netstack 的地址配置需要定长数组。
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

	// cancel 用于在停止 VPN 时回收 context：keepAlive 与 TUN 读循环依赖它退出。
	cancel context.CancelFunc

	// 累计流量。多个并发连接会同时自增，因此使用原子计数器。
	upload   atomic.Int64
	download atomic.Int64
}

// StartVPN 启动 VPN（fd 来自 Android VpnService 的 TUN）
//
// 一旦调用，fd 的所有权即转移给 Go：无论成功与否都由这里负责关闭，
// 避免 Kotlin 侧再关闭同一个 fd 造成误关其他描述符。
func (c *CoreClient) StartVPN(fd int32) error {
	tunFile := os.NewFile(uintptr(fd), "tun")
	if tunFile == nil {
		return fmt.Errorf("failed to create TUN file from fd")
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.vpnActive {
		_ = tunFile.Close()
		return fmt.Errorf("VPN is already active")
	}

	if c.muxSession == nil || c.muxSession.IsClosed() {
		_ = tunFile.Close()
		return fmt.Errorf("not connected to node")
	}

	c.log("INFO", "正在启动 VPN ...")

	adapter, err := c.buildVPNAdapter(tunFile)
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
// 构造失败一律经由 closeVPNResources 回滚，不会漏关文件描述符。
func (c *CoreClient) buildVPNAdapter(tunFile *os.File) (*vpnAdapter, error) {
	// 启动本地 SOCKS5/HTTP 混合代理（供需要显式配置代理的应用使用）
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

	if tcpipErr := s.CreateNIC(vpnNICID, ep); tcpipErr != nil {
		return nil, nil, fmt.Errorf("failed to create NIC: %v", tcpipErr)
	}
	if tcpipErr := s.EnableNIC(vpnNICID); tcpipErr != nil {
		return nil, nil, fmt.Errorf("failed to enable NIC: %v", tcpipErr)
	}

	// 透明转发必须开启 promiscuous 与 spoofing：
	//  - 入站包的目的地址是公网 IP（非本网卡的 10.0.0.2），promiscuous 模式下
	//    AcquireAssignedAddress 才会返回临时地址端点，ipv4 才会走
	//    deliverPacketLocally → 触发 TCP/UDP 转发器；否则包被 InvalidDestinationAddressesReceived 丢弃。
	//  - 出站回包的源地址是对端公网 IP，spoofing 允许 netstack 使用未分配的源地址发出。
	if tcpipErr := s.SetPromiscuousMode(vpnNICID, true); tcpipErr != nil {
		return nil, nil, fmt.Errorf("failed to enable promiscuous mode: %v", tcpipErr)
	}
	if tcpipErr := s.SetSpoofing(vpnNICID, true); tcpipErr != nil {
		return nil, nil, fmt.Errorf("failed to enable spoofing: %v", tcpipErr)
	}

	// 添加路由（捕获所有流量）
	s.SetRouteTable([]tcpip.Route{{Destination: header.IPv4EmptySubnet, NIC: vpnNICID}})

	// 添加协议地址
	if tcpipErr := s.AddProtocolAddress(vpnNICID, tcpip.ProtocolAddress{
		Protocol: header.IPv4ProtocolNumber,
		AddressWithPrefix: tcpip.AddressWithPrefix{
			Address:   tcpip.AddrFrom4(vpnAddr),
			PrefixLen: 24,
		},
	}, stack.AddressProperties{}); tcpipErr != nil {
		return nil, nil, fmt.Errorf("failed to add address: %v", tcpipErr)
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
	c.stopVPNLocked()
}

// stopVPNLocked 停止 VPN，调用方必须已持有 c.mu 写锁。
func (c *CoreClient) stopVPNLocked() {
	if !c.vpnActive {
		return
	}

	c.log("INFO", "正在停止 VPN ...")

	if c.vpnAdapter != nil {
		if c.vpnAdapter.stopChan != nil {
			close(c.vpnAdapter.stopChan)
		}
		// 回收 context：否则 keepAlive / TUN 循环会一直挂着。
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

// handleTCP 处理 TUN 中的 TCP 连接：完成握手后通过隧道转发。
func (a *vpnAdapter) handleTCP(r *tcp.ForwarderRequest) {
	id := r.ID()
	// LocalAddress/LocalPort 是应用要访问的目标地址（Remote 才是应用自身）。
	dst := net.JoinHostPort(id.LocalAddress.String(), strconv.Itoa(int(id.LocalPort)))
	a.core.log("DEBUG", "TCP 转发 %s -> 隧道", dst)

	var wq waiter.Queue
	ep, tcpipErr := r.CreateEndpoint(&wq)
	if tcpipErr != nil {
		a.core.log("ERROR", "创建 TCP endpoint 失败 %s: %v", dst, tcpipErr)
		r.Complete(true)
		return
	}

	// 先向应用完成三次握手，再连接目标：目标连接失败时应用能立刻感知。
	r.Complete(false)
	clientConn := gonet.NewTCPConn(&wq, ep)

	remoteConn, err := a.core.dialTunnel(dst)
	if err != nil {
		a.core.log("DEBUG", "TCP 转发失败 %s: %v", dst, err)
		_ = clientConn.Close()
		return
	}

	go a.relay(clientConn, remoteConn)
}

// handleUDP 处理 TUN 中的 UDP 数据包。
//
// 目前只实现 DNS（UDP/53）：节点侧尚未实现 SOCKS5 UDP ASSOCIATE，
// 因此把 DNS 查询改用 TCP DNS 走隧道，其余 UDP 流量直接丢弃
// （QUIC 等协议会自动回退到 TCP）。
func (a *vpnAdapter) handleUDP(r *udp.ForwarderRequest) bool {
	id := r.ID()
	dst := net.JoinHostPort(id.LocalAddress.String(), strconv.Itoa(int(id.LocalPort)))

	var wq waiter.Queue
	ep, tcpipErr := r.CreateEndpoint(&wq)
	if tcpipErr != nil {
		a.core.log("DEBUG", "创建 UDP endpoint 失败 %s: %v", dst, tcpipErr)
		return true
	}

	go a.serveUDP(gonet.NewUDPConn(&wq, ep), dst)
	return true
}

// serveUDP 处理单条 UDP 会话。
func (a *vpnAdapter) serveUDP(conn *gonet.UDPConn, dst string) {
	defer conn.Close()

	_, port, err := net.SplitHostPort(dst)
	if err != nil || port != "53" {
		return
	}

	buf := make([]byte, 4096)
	for {
		_ = conn.SetReadDeadline(time.Now().Add(30 * time.Second))
		n, err := conn.Read(buf)
		if err != nil {
			return
		}

		resp, err := a.core.dnsQueryOverTCP(dst, buf[:n])
		if err != nil {
			a.core.log("DEBUG", "DNS 解析失败 %s: %v", dst, err)
			return
		}

		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if _, err := conn.Write(resp); err != nil {
			return
		}
	}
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
		pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{
			Payload: buffer.MakeWithData(append([]byte(nil), buf[:n]...)),
		})
		a.endpoint.InjectInbound(header.IPv4ProtocolNumber, pkt)
		pkt.DecRef()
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

		view := pkt.ToView()
		data := view.AsSlice()
		_, err := a.tunFile.Write(data)
		view.Release()
		pkt.DecRef()

		if err != nil {
			a.core.log("ERROR", "TUN 写入错误: %v", err)
			return
		}
	}
}
