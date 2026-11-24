package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"github.com/xjasonlyu/tun2socks/v2/core"
	"github.com/xjasonlyu/tun2socks/v2/core/adapter"
	"github.com/xjasonlyu/tun2socks/v2/core/device"
	"github.com/xjasonlyu/tun2socks/v2/core/device/tun"
	M "github.com/xjasonlyu/tun2socks/v2/metadata"
	"github.com/xjasonlyu/tun2socks/v2/proxy"
	"github.com/xjasonlyu/tun2socks/v2/tunnel"
	"github.com/xjasonlyu/tun2socks/v2/tunnel/statistic"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
)

const (
	// tunMTU 取 1400：隧道本身是 WebSocket/TLS，叠加头部后 1500 会因路径 MTU
	// 不足导致大包被丢弃（表现为 HTTPS 握手卡住、页面打不开）。
	tunMTU          = 1400
	dnsIOTimeout    = 10 * time.Second
	maxDNSFrameSize = 65535

	// DoH 兜底：部分节点会拦截到 53 的流量，改用 443 上的 DNS-over-HTTPS。
	dohEndpoint = "https://1.1.1.1/dns-query"
)

type tunDataPlane struct {
	interfaceName string
	device        device.Device
	stack         *stack.Stack
	transport     *tunTransportHandler
	systemCleanup *tunCleanup

	closeOnce sync.Once
	closeErr  error
}

func startTunDataPlane(cfg tunConfig) (_ *tunDataPlane, returnErr error) {
	dev, err := tun.Open(defaultTunInterfaceName(), tunMTU)
	if err != nil {
		return nil, fmt.Errorf("open TUN device: %w", err)
	}
	data := &tunDataPlane{device: dev, interfaceName: dev.Name()}
	defer func() {
		if returnErr != nil {
			_ = data.Close()
		}
	}()

	data.systemCleanup, err = configureTunSystem(data.interfaceName, cfg)
	if err != nil {
		return nil, err
	}
	socks, err := proxy.NewSocks5(cfg.SocksAddress, "", "")
	if err != nil {
		return nil, fmt.Errorf("create local SOCKS5 dialer: %w", err)
	}
	data.transport = newTunTransportHandler(socks)
	data.transport.tunnel.ProcessAsync()
	data.stack, err = core.CreateStack(&core.Config{
		LinkEndpoint:     dev,
		TransportHandler: data.transport,
	})
	if err != nil {
		return nil, fmt.Errorf("create userspace network stack: %w", err)
	}
	return data, nil
}

func (d *tunDataPlane) Close() error {
	d.closeOnce.Do(func() {
		// 先回滚系统路由/DNS：即使后面的数据面关闭卡住，
		// 也不能把机器留在"没有默认路由"的断网状态。
		if d.systemCleanup != nil {
			d.closeErr = d.systemCleanup.Close()
		}
		if d.transport != nil {
			d.transport.Close()
		}
		if d.device != nil {
			d.device.Close()
		}
		if d.stack != nil {
			// gVisor 的 Wait 在仍有长连接时可能长时间不返回，必须有上限，
			// 否则提权 helper 不退出，它的控制台窗口会一直留在桌面上。
			done := make(chan struct{})
			go func() {
				d.stack.Close()
				d.stack.Wait()
				close(done)
			}()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
			}
		}
	})
	return d.closeErr
}

// closeTunDataPlane 以超时方式关闭数据面，保证 helper 进程一定能退出。
func closeTunDataPlane(d *tunDataPlane, timeout time.Duration) error {
	done := make(chan error, 1)
	go func() { done <- d.Close() }()
	select {
	case err := <-done:
		return err
	case <-time.After(timeout):
		return errors.New("timed out closing TUN data plane")
	}
}

type tunTransportHandler struct {
	dialer proxy.Dialer
	tunnel *tunnel.Tunnel
	doh    *http.Client
	done   chan struct{}
	once   sync.Once
	dohLog sync.Once
}

func newTunTransportHandler(dialer proxy.Dialer) *tunTransportHandler {
	dohTransport := &http.Transport{
		// 所有 DoH 请求都经本地 SOCKS5 进入隧道。
		DialContext: func(ctx context.Context, _ string, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, &M.Metadata{
				Network: M.TCP,
				DstIP:   netip.MustParseAddr("1.1.1.1"),
				DstPort: 443,
			})
		},
		TLSClientConfig:    &tls.Config{MinVersion: tls.VersionTLS12},
		DisableCompression: true,
	}
	return &tunTransportHandler{
		dialer: dialer,
		tunnel: tunnel.New(dialer, statistic.DefaultManager),
		doh:    &http.Client{Transport: dohTransport, Timeout: dnsIOTimeout},
		done:   make(chan struct{}),
	}
}

func (h *tunTransportHandler) Close() {
	h.once.Do(func() {
		close(h.done)
		h.tunnel.Close()
	})
}

func (h *tunTransportHandler) HandleTCP(conn adapter.TCPConn) {
	select {
	case h.tunnel.TCPIn() <- conn:
	case <-h.done:
		_ = conn.Close()
	}
}

func (h *tunTransportHandler) HandleUDP(conn adapter.UDPConn) {
	if conn.ID().LocalPort == 53 {
		go h.handleDNS(conn)
		return
	}
	// 非 DNS UDP 仍交给 tunnel；仅支持 TCP 的本地 SOCKS5 会安全拒绝它。
	select {
	case h.tunnel.UDPIn() <- conn:
	case <-h.done:
		_ = conn.Close()
	}
}

func (h *tunTransportHandler) handleDNS(conn adapter.UDPConn) {
	defer conn.Close()
	id := conn.ID()
	destination, ok := netip.AddrFromSlice(id.LocalAddress.AsSlice())
	if !ok {
		return
	}
	metadata := &M.Metadata{
		Network: M.TCP,
		DstIP:   destination,
		DstPort: id.LocalPort,
	}

	buffer := make([]byte, maxDNSFrameSize)
	for {
		_ = conn.SetReadDeadline(time.Now().Add(tunnelUDPReadTimeout))
		n, err := conn.Read(buffer)
		if err != nil {
			return
		}
		if n == 0 {
			continue
		}
		if err := h.exchangeDNS(metadata, conn, buffer[:n]); err != nil {
			return
		}
	}
}

const tunnelUDPReadTimeout = 60 * time.Second

func (h *tunTransportHandler) exchangeDNS(metadata *M.Metadata, conn adapter.UDPConn, query []byte) error {
	response, err := h.exchangeDNSOverTCP(metadata, query)
	if err != nil {
		// 部分节点会拦截到 53 的流量，改用 443 上的 DNS-over-HTTPS 兜底。
		h.dohLog.Do(func() {
			addLog("WARN", fmt.Sprintf("DNS over TCP failed (%v); falling back to DoH", err))
		})
		if response, err = h.exchangeDNSOverDoH(query); err != nil {
			return err
		}
	}
	_ = conn.SetWriteDeadline(time.Now().Add(dnsIOTimeout))
	_, err = conn.Write(response)
	return err
}

func (h *tunTransportHandler) exchangeDNSOverTCP(metadata *M.Metadata, query []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dnsIOTimeout)
	defer cancel()
	remote, err := h.dialer.DialContext(ctx, metadata)
	if err != nil {
		return nil, err
	}
	defer remote.Close()
	_ = remote.SetDeadline(time.Now().Add(dnsIOTimeout))
	if err := writeDNSFrame(remote, query); err != nil {
		return nil, err
	}
	return readDNSFrame(remote)
}

func (h *tunTransportHandler) exchangeDNSOverDoH(query []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dnsIOTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, dohEndpoint, bytes.NewReader(query))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/dns-message")
	req.Header.Set("Accept", "application/dns-message")
	resp, err := h.doh.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("DoH returned HTTP %d", resp.StatusCode)
	}
	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxDNSFrameSize))
	if err != nil {
		return nil, err
	}
	if len(payload) == 0 {
		return nil, errors.New("empty DoH response")
	}
	return payload, nil
}

func writeDNSFrame(w io.Writer, payload []byte) error {
	if len(payload) == 0 || len(payload) > maxDNSFrameSize {
		return fmt.Errorf("invalid DNS message length %d", len(payload))
	}
	var header [2]byte
	binary.BigEndian.PutUint16(header[:], uint16(len(payload)))
	if err := writeAll(w, header[:]); err != nil {
		return err
	}
	return writeAll(w, payload)
}

func readDNSFrame(r io.Reader) ([]byte, error) {
	var header [2]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, err
	}
	length := int(binary.BigEndian.Uint16(header[:]))
	if length == 0 {
		return nil, errors.New("invalid zero-length DNS response")
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(r, payload); err != nil {
		return nil, err
	}
	return payload, nil
}

func writeAll(w io.Writer, data []byte) error {
	for len(data) > 0 {
		n, err := w.Write(data)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}
