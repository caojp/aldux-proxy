package proxy

import (
	"errors"
	"fmt"
	"math/rand"
	"net"
	"sync"
	"time"
)

var (
	ErrNoServersAvailable = errors.New("no servers available")
	ErrServerTimeout      = errors.New("server connection timeout")
	ErrServerUnreachable  = errors.New("server unreachable")
)

type ServerInfo struct {
	Address      string
	Weight       int
	Latency      time.Duration
	LastChecked  time.Time
	IsAvailable  bool
	FailCount    int
	MaxFailCount int
}

type ServerSelector struct {
	servers      []*ServerInfo
	mu           sync.RWMutex
	selected     *ServerInfo
	healthCheck  time.Duration
	stopChan     chan struct{}
	isRunning    bool
}

func NewServerSelector(servers []string, healthCheck time.Duration) *ServerSelector {
	infos := make([]*ServerInfo, len(servers))
	for i, addr := range servers {
		infos[i] = &ServerInfo{
			Address:      addr,
			Weight:       1,
			Latency:      time.Duration(-1),
			IsAvailable:  false,
			FailCount:    0,
			MaxFailCount: 3,
		}
	}

	selector := &ServerSelector{
		servers:     infos,
		healthCheck: healthCheck,
		stopChan:    make(chan struct{}),
	}

	return selector
}

func (s *ServerSelector) Start() {
	s.mu.Lock()
	if s.isRunning {
		s.mu.Unlock()
		return
	}
	s.isRunning = true
	s.mu.Unlock()

	go s.healthCheckLoop()
	go s.speedTestLoop()
}

func (s *ServerSelector) Stop() {
	s.mu.Lock()
	if !s.isRunning {
		s.mu.Unlock()
		return
	}
	s.isRunning = false
	s.mu.Unlock()

	close(s.stopChan)
}

func (s *ServerSelector) healthCheckLoop() {
	ticker := time.NewTicker(s.healthCheck)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			s.checkAllServers()
		case <-s.stopChan:
			return
		}
	}
}

func (s *ServerSelector) speedTestLoop() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			s.testAllServersSpeed()
		case <-s.stopChan:
			return
		}
	}
}

func (s *ServerSelector) checkAllServers() {
	s.mu.RLock()
	servers := make([]*ServerInfo, len(s.servers))
	copy(servers, s.servers)
	s.mu.RUnlock()

	var wg sync.WaitGroup
	for _, server := range servers {
		wg.Add(1)
		go func(srv *ServerInfo) {
			defer wg.Done()
			s.checkServer(srv)
		}(server)
	}
	wg.Wait()
}

func (s *ServerSelector) checkServer(server *ServerInfo) {
	conn, err := net.DialTimeout("tcp", server.Address, 5*time.Second)
	if err != nil {
		s.mu.Lock()
		server.FailCount++
		if server.FailCount >= server.MaxFailCount {
			server.IsAvailable = false
		}
		s.mu.Unlock()
		return
	}
	defer conn.Close()

	s.mu.Lock()
	server.IsAvailable = true
	server.FailCount = 0
	server.LastChecked = time.Now()
	s.mu.Unlock()
}

func (s *ServerSelector) testAllServersSpeed() {
	s.mu.RLock()
	servers := make([]*ServerInfo, len(s.servers))
	copy(servers, s.servers)
	s.mu.RUnlock()

	var wg sync.WaitGroup
	for _, server := range servers {
		wg.Add(1)
		go func(srv *ServerInfo) {
			defer wg.Done()
			s.testServerSpeed(srv)
		}(server)
	}
	wg.Wait()
}

func (s *ServerSelector) testServerSpeed(server *ServerInfo) {
	s.mu.RLock()
	isAvailable := server.IsAvailable
	s.mu.RUnlock()

	if !isAvailable {
		return
	}

	start := time.Now()
	conn, err := net.DialTimeout("tcp", server.Address, 10*time.Second)
	if err != nil {
		return
	}
	defer conn.Close()

	latency := time.Since(start)

	testData := make([]byte, 1024)
	if _, err := rand.Read(testData); err != nil {
		return
	}

	conn.SetDeadline(time.Now().Add(5 * time.Second))
	_, err = conn.Write(testData)
	if err != nil {
		return
	}

	buf := make([]byte, 1024)
	_, err = conn.Read(buf)
	if err != nil {
		return
	}

	s.mu.Lock()
	server.Latency = latency
	server.LastChecked = time.Now()
	s.mu.Unlock()
}

func (s *ServerSelector) SelectBestServer() (*ServerInfo, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	available := make([]*ServerInfo, 0)
	for _, server := range s.servers {
		if server.IsAvailable && server.Latency >= 0 {
			available = append(available, server)
		}
	}

	if len(available) == 0 {
		return nil, ErrNoServersAvailable
	}

	best := available[0]
	for _, server := range available[1:] {
		if server.Latency < best.Latency {
			best = server
		}
	}

	return best, nil
}

func (s *ServerSelector) SelectServerWithRetry(maxRetries int) (*ServerInfo, error) {
	for i := 0; i < maxRetries; i++ {
		server, err := s.SelectBestServer()
		if err == nil {
			return server, nil
		}

		if i < maxRetries-1 {
			time.Sleep(time.Duration(i+1) * 200 * time.Millisecond)
		}
	}

	return nil, ErrNoServersAvailable
}

func (s *ServerSelector) GetServerByAddress(addr string) *ServerInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, server := range s.servers {
		if server.Address == addr {
			return server
		}
	}
	return nil
}

func (s *ServerSelector) MarkServerFailed(addr string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, server := range s.servers {
		if server.Address == addr {
			server.FailCount++
			if server.FailCount >= server.MaxFailCount {
				server.IsAvailable = false
				fmt.Printf("[ServerSelector] Server %s marked as unavailable\n", addr)
			}
			return
		}
	}
}

func (s *ServerSelector) GetAvailableServers() []*ServerInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()

	available := make([]*ServerInfo, 0)
	for _, server := range s.servers {
		if server.IsAvailable {
			available = append(available, server)
		}
	}
	return available
}

func (s *ServerSelector) AddServer(addr string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, server := range s.servers {
		if server.Address == addr {
			return
		}
	}

	s.servers = append(s.servers, &ServerInfo{
		Address:      addr,
		Weight:       1,
		Latency:      time.Duration(-1),
		IsAvailable:  false,
		FailCount:    0,
		MaxFailCount: 3,
	})
}

func (s *ServerSelector) RemoveServer(addr string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i, server := range s.servers {
		if server.Address == addr {
			s.servers = append(s.servers[:i], s.servers[i+1:]...)
			return
		}
	}
}

func (s *ServerSelector) GetServerStats() []map[string]interface{} {
	s.mu.RLock()
	defer s.mu.RUnlock()

	stats := make([]map[string]interface{}, len(s.servers))
	for i, server := range s.servers {
		stats[i] = map[string]interface{}{
			"address":      server.Address,
			"latency":      server.Latency.String(),
			"is_available": server.IsAvailable,
			"fail_count":   server.FailCount,
			"last_checked": server.LastChecked.Format(time.RFC3339),
		}
	}
	return stats
}

type ConnectionMonitor struct {
	selector     *ServerSelector
	currentConn  net.Conn
	currentAddr  string
	retryCount   int
	maxRetries   int
	mu           sync.Mutex
}

func NewConnectionMonitor(selector *ServerSelector, maxRetries int) *ConnectionMonitor {
	return &ConnectionMonitor{
		selector:   selector,
		maxRetries: maxRetries,
	}
}

func (c *ConnectionMonitor) GetConnection() (net.Conn, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.currentConn != nil {
		return c.currentConn, nil
	}

	return c.establishNewConnection()
}

func (c *ConnectionMonitor) establishNewConnection() (net.Conn, error) {
	for i := 0; i < c.maxRetries; i++ {
		server, err := c.selector.SelectBestServer()
		if err != nil {
			if i < c.maxRetries-1 {
				time.Sleep(time.Duration(i+1) * 500 * time.Millisecond)
				continue
			}
			return nil, err
		}

		conn, err := net.DialTimeout("tcp", server.Address, 10*time.Second)
		if err != nil {
			c.selector.MarkServerFailed(server.Address)
			if i < c.maxRetries-1 {
				time.Sleep(time.Duration(i+1) * 500 * time.Millisecond)
				continue
			}
			return nil, err
		}

		c.currentConn = conn
		c.currentAddr = server.Address
		c.retryCount = 0
		return conn, nil
	}

	return nil, ErrNoServersAvailable
}

func (c *ConnectionMonitor) ReportFailure() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.currentConn != nil {
		c.currentConn.Close()
		c.currentConn = nil
	}

	if c.currentAddr != "" {
		c.selector.MarkServerFailed(c.currentAddr)
	}

	c.retryCount++
}

func (c *ConnectionMonitor) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.currentConn != nil {
		c.currentConn.Close()
		c.currentConn = nil
	}
}
