package proxy

import (
	"encoding/binary"
	"fmt"
	"net"
	"sync"
	"time"
)

type DNSResolver struct {
	mu           sync.RWMutex
	remoteDNS    bool
	dnsServer    string
	dnsCache     *DNSCache
	pendingReqs  map[uint16]chan []byte
	pendingMu    sync.Mutex
}

var dnsResolverInstance *DNSResolver
var dnsResolverOnce sync.Once

func GetDNSResolver() *DNSResolver {
	dnsResolverOnce.Do(func() {
		dnsResolverInstance = &DNSResolver{
			remoteDNS:   true,
			dnsServer:   "8.8.8.8:53",
			dnsCache:    NewDNSCache(300),
			pendingReqs: make(map[uint16]chan []byte),
		}
	})
	return dnsResolverInstance
}

func (d *DNSResolver) SetRemoteDNS(remote bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.remoteDNS = remote
}

func (d *DNSResolver) IsRemoteDNS() bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.remoteDNS
}

func (d *DNSResolver) SetDNSServer(server string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.dnsServer = server
}

func (d *DNSResolver) Resolve(domain string) ([]net.IP, error) {
	if cached := d.dnsCache.Get(domain); cached != nil {
		return cached, nil
	}

	if d.IsRemoteDNS() {
		return d.resolveRemote(domain)
	}
	return d.resolveLocal(domain)
}

func (d *DNSResolver) resolveRemote(domain string) ([]net.IP, error) {
	conn, err := net.Dial("udp", d.dnsServer)
	if err != nil {
		return nil, fmt.Errorf("连接DNS服务器失败: %v", err)
	}
	defer conn.Close()

	req := d.buildDNSQuery(domain)
	conn.SetDeadline(time.Now().Add(5 * time.Second))

	_, err = conn.Write(req)
	if err != nil {
		return nil, fmt.Errorf("发送DNS请求失败: %v", err)
	}

	buf := make([]byte, 512)
	n, err := conn.Read(buf)
	if err != nil {
		return nil, fmt.Errorf("读取DNS响应失败: %v", err)
	}

	ips := d.parseDNSResponse(buf[:n])
	if len(ips) == 0 {
		return nil, fmt.Errorf("未找到域名解析: %s", domain)
	}

	d.dnsCache.Set(domain, ips)
	return ips, nil
}

func (d *DNSResolver) resolveLocal(domain string) ([]net.IP, error) {
	ips, err := net.LookupIP(domain)
	if err != nil {
		return nil, err
	}

	var result []net.IP
	for _, ip := range ips {
		if ip.To4() != nil || ip.To16() != nil {
			result = append(result, ip)
		}
	}

	if len(result) > 0 {
		d.dnsCache.Set(domain, result)
	}
	return result, nil
}

func (d *DNSResolver) buildDNSQuery(domain string) []byte {
	req := make([]byte, 12)
	binary.BigEndian.PutUint16(req[0:2], 0x0001)
	binary.BigEndian.PutUint16(req[2:4], 0x0100)
	binary.BigEndian.PutUint16(req[4:6], 0x0001)
	binary.BigEndian.PutUint16(req[6:8], 0x0000)
	binary.BigEndian.PutUint16(req[8:10], 0x0000)
	binary.BigEndian.PutUint16(req[10:12], 0x0000)

	labels := append([]byte{0}, []byte(domain)...)
	labels = append(labels, 0)

	offset := 12
	for i, label := range labels {
		if label == '.' {
			req = append(req, byte(i-offset))
			offset = i + 1
		} else {
			req = append(req, label)
		}
	}
	req = append(req, 0x00, 0x00, 0x01, 0x00, 0x01)

	return req
}

func (d *DNSResolver) parseDNSResponse(data []byte) []net.IP {
	if len(data) < 12 {
		return nil
	}

	flags := binary.BigEndian.Uint16(data[2:4])
	if flags&0x8180 != 0x8180 {
		return nil
	}

	qdCount := binary.BigEndian.Uint16(data[4:6])
	anCount := binary.BigEndian.Uint16(data[6:8])

	offset := 12
	for i := 0; i < int(qdCount); i++ {
		for offset < len(data) && data[offset] != 0 {
			offset += int(data[offset]) + 1
		}
		offset += 5
	}

	var ips []net.IP
	for i := 0; i < int(anCount) && offset < len(data); i++ {
		offset += 2
		rtype := binary.BigEndian.Uint16(data[offset : offset+2])
		offset += 8

		rdLength := binary.BigEndian.Uint16(data[offset : offset+2])
		offset += 2

		if rtype == 1 && rdLength == 4 {
			ip := net.IP(data[offset : offset+4])
			ips = append(ips, ip)
		}
		offset += int(rdLength)
	}

	return ips
}

type DNSCache struct {
	entries map[string]*dnsEntry
	mu      sync.RWMutex
	ttl     time.Duration
}

type dnsEntry struct {
	ips      []net.IP
	expireAt time.Time
}

func NewDNSCache(ttlSeconds int) *DNSCache {
	return &DNSCache{
		entries: make(map[string]*dnsEntry),
		ttl:     time.Duration(ttlSeconds) * time.Second,
	}
}

func (c *DNSCache) Get(domain string) []net.IP {
	c.mu.RLock()
	defer c.mu.RUnlock()

	entry, ok := c.entries[domain]
	if !ok {
		return nil
	}

	if time.Now().After(entry.expireAt) {
		return nil
	}

	return entry.ips
}

func (c *DNSCache) Set(domain string, ips []net.IP) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.entries[domain] = &dnsEntry{
		ips:      ips,
		expireAt: time.Now().Add(c.ttl),
	}
}

func (c *DNSCache) Delete(domain string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, domain)
}

func (c *DNSCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = make(map[string]*dnsEntry)
}

func (c *DNSCache) Size() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.entries)
}

type DNSRelay struct {
	mu       sync.RWMutex
	server   string
	enabled  bool
	resolver *DNSResolver
}

var dnsRelayInstance *DNSRelay
var dnsRelayOnce sync.Once

func GetDNSRelay() *DNSRelay {
	dnsRelayOnce.Do(func() {
		dnsRelayInstance = &DNSRelay{
			resolver: GetDNSResolver(),
			enabled:  true,
			server:   "8.8.8.8:53",
		}
	})
	return dnsRelayInstance
}

func (r *DNSRelay) Enable() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.enabled = true
	GetDNSResolver().SetRemoteDNS(true)
}

func (r *DNSRelay) Disable() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.enabled = false
	GetDNSResolver().SetRemoteDNS(false)
}

func (r *DNSRelay) IsEnabled() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.enabled
}

func (r *DNSRelay) SetServer(server string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.server = server
	r.resolver.SetDNSServer(server)
}

func (r *DNSRelay) GetServer() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.server
}

func (r *DNSRelay) Resolve(domain string) ([]net.IP, error) {
	return r.resolver.Resolve(domain)
}

type LocalDNSProxy struct {
	addr      string
	relay     *DNSRelay
	cache     *DNSCache
	listener  *net.UDPConn
	stopChan  chan struct{}
	mu        sync.RWMutex
	running   bool
}

func NewLocalDNSProxy(addr string) *LocalDNSProxy {
	return &LocalDNSProxy{
		addr:     addr,
		relay:    GetDNSRelay(),
		cache:    NewDNSCache(300),
		stopChan: make(chan struct{}),
	}
}

func (p *LocalDNSProxy) Start() error {
	p.mu.Lock()
	if p.running {
		p.mu.Unlock()
		return fmt.Errorf("DNS代理已在运行")
	}

	addr, err := net.ResolveUDPAddr("udp", p.addr)
	if err != nil {
		p.mu.Unlock()
		return err
	}

	listener, err := net.ListenUDP("udp", addr)
	if err != nil {
		p.mu.Unlock()
		return err
	}

	p.listener = listener
	p.running = true
	p.mu.Unlock()

	go p.serve()
	return nil
}

func (p *LocalDNSProxy) Stop() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.running {
		return nil
	}

	close(p.stopChan)
	p.stopChan = make(chan struct{})
	p.running = false

	if p.listener != nil {
		p.listener.Close()
		p.listener = nil
	}

	return nil
}

func (p *LocalDNSProxy) serve() {
	buf := make([]byte, 512)
	for {
		select {
		case <-p.stopChan:
			return
		default:
		}

		p.listener.SetReadDeadline(time.Now().Add(1 * time.Second))
		n, clientAddr, err := p.listener.ReadFromUDP(buf)
		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				continue
			}
			return
		}

		go p.handleQuery(buf[:n], clientAddr)
	}
}

func (p *LocalDNSProxy) handleQuery(data []byte, clientAddr *net.UDPAddr) {
	if len(data) < 12 {
		return
	}

	id := binary.BigEndian.Uint16(data[0:2])

	domain := p.extractDomain(data[12:])
	if domain == "" {
		return
	}

	if cached := p.cache.Get(domain); cached != nil {
		response := p.buildResponse(data, cached, id)
		p.listener.WriteToUDP(response, clientAddr)
		return
	}

	ips, err := p.relay.Resolve(domain)
	if err != nil {
		return
	}

	p.cache.Set(domain, ips)
	response := p.buildResponse(data, ips, id)
	p.listener.WriteToUDP(response, clientAddr)
}

func (p *LocalDNSProxy) extractDomain(data []byte) string {
	var domain []byte
	i := 0
	for i < len(data) && data[i] != 0 {
		length := int(data[i])
		if i+1+length > len(data) {
			return ""
		}
		domain = append(domain, data[i+1:i+1+length]...)
		domain = append(domain, '.')
		i += length + 1
	}
	if len(domain) > 0 {
		domain = domain[:len(domain)-1]
	}
	return string(domain)
}

func (p *LocalDNSProxy) buildResponse(query []byte, ips []net.IP, id uint16) []byte {
	response := make([]byte, 12)
	binary.BigEndian.PutUint16(response[0:2], id)
	binary.BigEndian.PutUint16(response[2:4], 0x8180)
	binary.BigEndian.PutUint16(response[4:6], 0x0001)
	binary.BigEndian.PutUint16(response[6:8], uint16(len(ips)))
	binary.BigEndian.PutUint16(response[8:10], 0x0000)
	binary.BigEndian.PutUint16(response[10:12], 0x0000)

	response = append(response, query[12:]...)

	for _, ip := range ips {
		response = append(response, 0xc0, 0x0c)
		response = append(response, 0x00, 0x01)
		response = append(response, 0x00, 0x01)
		response = append(response, 0x00, 0x00)
		response = append(response, 0x00, 0x3c)
		response = append(response, 0x00, 0x04)
		response = append(response, ip.To4()...)
	}

	return response
}
