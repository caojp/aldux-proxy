package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func validTunTestConfig() tunConfig {
	return tunConfig{
		SocksAddress: "127.0.0.1:1080",
		ServerHost:   "node.example.com",
		ServerPort:   443,
		ServerIPs:    []string{"203.0.113.10", "203.0.113.11"},
	}
}

func TestValidateTunConfig(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*tunConfig)
		wantErr string
	}{
		{name: "valid"},
		{name: "missing socks", mutate: func(c *tunConfig) { c.SocksAddress = "" }, wantErr: "SOCKS5"},
		{name: "invalid socks", mutate: func(c *tunConfig) { c.SocksAddress = "not-an-address" }, wantErr: "SOCKS5"},
		{name: "missing host", mutate: func(c *tunConfig) { c.ServerHost = "" }, wantErr: "server address"},
		{name: "invalid port", mutate: func(c *tunConfig) { c.ServerPort = 0 }, wantErr: "port"},
		{name: "no resolved addresses", mutate: func(c *tunConfig) { c.ServerIPs = nil }, wantErr: "no resolved"},
		{name: "IPv6 bypass", mutate: func(c *tunConfig) { c.ServerIPs = []string{"2001:db8::1"} }, wantErr: "IPv4"},
		{name: "invalid IP", mutate: func(c *tunConfig) { c.ServerIPs = []string{"bad"} }, wantErr: "IPv4"},
		{name: "duplicate IP", mutate: func(c *tunConfig) { c.ServerIPs = []string{"203.0.113.10", "203.0.113.10"} }, wantErr: "duplicate"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validTunTestConfig()
			if tt.mutate != nil {
				tt.mutate(&cfg)
			}
			err := validateTunConfig(cfg)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("validateTunConfig() = %v, want nil", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("validateTunConfig() = %v, want error containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestCurrentTunConfigUsesConnectedSOCKSAndNode(t *testing.T) {
	globals := saveConnGlobals()
	defer globals.restore()

	clientMutex.Lock()
	isConnected = true
	currentSocksPort = 11080
	lastConnParams = &connParams{req: ConnectRequest{
		ServerAddress: "node.example.com",
		ServerPort:    8443,
	}, token: "proxy-login-token-must-not-leak"}
	clientMutex.Unlock()

	cfg, err := currentTunConfig()
	if err != nil {
		t.Fatalf("currentTunConfig() error = %v", err)
	}
	if cfg.SocksAddress != "127.0.0.1:11080" {
		t.Errorf("SocksAddress = %q, want 127.0.0.1:11080", cfg.SocksAddress)
	}
	if cfg.ServerHost != "node.example.com" || cfg.ServerPort != 8443 {
		t.Errorf("server = %s:%d, want node.example.com:8443", cfg.ServerHost, cfg.ServerPort)
	}
	for _, arg := range tunHelperArgs(cfg) {
		if strings.Contains(arg, "proxy-login-token") {
			t.Fatal("proxy login token leaked into helper arguments")
		}
	}
}

func TestCurrentTunConfigRequiresConnection(t *testing.T) {
	globals := saveConnGlobals()
	defer globals.restore()
	setConnected(false, "")
	if _, err := currentTunConfig(); err == nil || !strings.Contains(err.Error(), "connected") {
		t.Fatalf("currentTunConfig() error = %v, want connected prerequisite", err)
	}
}

func TestResolveTunServerIPsLiteral(t *testing.T) {
	ips, err := resolveTunServerIPs("203.0.113.8")
	if err != nil {
		t.Fatalf("resolveTunServerIPs() error = %v", err)
	}
	if !reflect.DeepEqual(ips, []string{"203.0.113.8"}) {
		t.Fatalf("ips = %v, want one literal address", ips)
	}
	if _, err := resolveTunServerIPs("2001:db8::1"); err == nil {
		t.Fatal("IPv6-only literal should be rejected for IPv4 routes")
	}
}

func TestTunManagerStatus(t *testing.T) {
	manager := &tunManager{
		helper:        &tunHelperProcess{},
		starting:      true,
		interfaceName: "tun-test",
		lastError:     "previous error",
	}
	status := manager.status()
	if !status.Enabled || !status.Starting {
		t.Errorf("status enabled/starting = %v/%v, want true/true", status.Enabled, status.Starting)
	}
	if status.Supported != tunSupported || status.Platform != runtime.GOOS {
		t.Errorf("platform support = %v/%q, want %v/%q", status.Supported, status.Platform, tunSupported, runtime.GOOS)
	}
	if status.InterfaceName != "tun-test" || status.Error != "previous error" {
		t.Errorf("status = %+v, want interface and error preserved", status)
	}
}

func TestHandleTunGetAndOptions(t *testing.T) {
	if err := defaultTunManager.stop(); err != nil {
		t.Fatalf("reset TUN manager: %v", err)
	}
	rec := httptest.NewRecorder()
	handleTun(rec, httptest.NewRequest(http.MethodGet, "/api/tun", nil))
	var status tunStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode GET response: %v", err)
	}
	if status.Enabled || status.Starting || status.Platform != runtime.GOOS || status.Supported != tunSupported {
		t.Errorf("GET status = %+v", status)
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Error("GET is missing CORS header")
	}

	preflight := httptest.NewRecorder()
	handleTun(preflight, httptest.NewRequest(http.MethodOptions, "/api/tun", nil))
	if preflight.Code != http.StatusOK || preflight.Body.Len() != 0 {
		t.Errorf("OPTIONS code/body = %d/%q", preflight.Code, preflight.Body.String())
	}
}

func TestHandleTunEnableDisconnectedFailsWithoutElevation(t *testing.T) {
	globals := saveConnGlobals()
	defer globals.restore()
	setConnected(false, "")
	_ = defaultTunManager.stop()

	rec := httptest.NewRecorder()
	handleTun(rec, httptest.NewRequest(http.MethodPost, "/api/tun", strings.NewReader(`{"enabled":true}`)))
	var status tunStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode POST response: %v", err)
	}
	if status.Enabled || status.Starting || !strings.Contains(status.Error, "connected") {
		t.Fatalf("POST status = %+v, want disconnected error without helper launch", status)
	}
}

func TestHandleTunDisableIsIdempotent(t *testing.T) {
	_ = defaultTunManager.stop()
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		handleTun(rec, httptest.NewRequest(http.MethodPost, "/api/tun", strings.NewReader(`{"enabled":false}`)))
		var status tunStatus
		if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
			t.Fatalf("decode POST response: %v", err)
		}
		if status.Enabled || status.Starting || status.Error != "" {
			t.Fatalf("disable response = %+v", status)
		}
	}
}

func TestHandleTunRejectsInvalidJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	handleTun(rec, httptest.NewRequest(http.MethodPost, "/api/tun", strings.NewReader("{")))
	var status tunStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode POST response: %v", err)
	}
	if status.Error != "Invalid request" {
		t.Fatalf("error = %q, want Invalid request", status.Error)
	}
}

func TestDNSFrameRoundTrip(t *testing.T) {
	payload := []byte{0x12, 0x34, 0x01, 0x00, 0x00, 0x01}
	var buffer bytes.Buffer
	if err := writeDNSFrame(&buffer, payload); err != nil {
		t.Fatalf("writeDNSFrame() error = %v", err)
	}
	if got := binary.BigEndian.Uint16(buffer.Bytes()[:2]); int(got) != len(payload) {
		t.Fatalf("length prefix = %d, want %d", got, len(payload))
	}
	got, err := readDNSFrame(&buffer)
	if err != nil {
		t.Fatalf("readDNSFrame() error = %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("payload = %v, want %v", got, payload)
	}
}

func TestDNSFrameLengthValidation(t *testing.T) {
	if err := writeDNSFrame(io.Discard, nil); err == nil {
		t.Fatal("zero-length query should fail")
	}
	if err := writeDNSFrame(io.Discard, make([]byte, maxDNSFrameSize+1)); err == nil {
		t.Fatal("oversized query should fail")
	}
	if _, err := readDNSFrame(bytes.NewReader([]byte{0, 0})); err == nil {
		t.Fatal("zero-length response should fail")
	}
	if _, err := readDNSFrame(bytes.NewReader([]byte{0, 4, 1, 2})); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated response error = %v, want io.ErrUnexpectedEOF", err)
	}
}

type shortWriter struct{}

func (shortWriter) Write([]byte) (int, error) { return 0, nil }

func TestWriteAllRejectsZeroProgress(t *testing.T) {
	if err := writeAll(shortWriter{}, []byte{1}); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("writeAll() error = %v, want io.ErrShortWrite", err)
	}
}

func TestHelperStopWaitsForExitAfterDisconnect(t *testing.T) {
	h := &tunHelperProcess{
		exited:       make(chan struct{}),
		disconnected: make(chan struct{}),
		events:       make(chan tunHelperEvent, 1),
	}
	close(h.disconnected)
	done := make(chan error, 1)
	go func() { done <- h.stop(time.Second) }()
	select {
	case err := <-done:
		t.Fatalf("stop returned before helper rollback completed: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(h.exited)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("stop() error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("stop did not return after helper exited")
	}
}

func TestHelperStopReportsRollbackError(t *testing.T) {
	h := &tunHelperProcess{
		exited:       make(chan struct{}),
		disconnected: make(chan struct{}),
		events:       make(chan tunHelperEvent, 1),
	}
	h.events <- tunHelperEvent{message: tunControlMessage{Type: "stopped", Error: "restore DNS failed"}}
	if err := h.stop(time.Second); err == nil || !strings.Contains(err.Error(), "restore DNS failed") {
		t.Fatalf("stop() error = %v, want rollback error", err)
	}
}

func TestTunHelperEnvironmentOmitsProxyLoginToken(t *testing.T) {
	t.Setenv("ALDUX_PROXY_TOKEN", "proxy-login-token-must-not-leak")
	t.Setenv("ALDUX_TUN_TEST_KEEP", "keep")
	for _, entry := range tunHelperEnvironment() {
		if strings.Contains(entry, "proxy-login-token-must-not-leak") {
			t.Fatal("proxy login token leaked into helper environment")
		}
		if strings.HasPrefix(entry, "ALDUX_PROXY_TOKEN=") {
			t.Fatal("proxy token variable was not removed")
		}
	}
	found := false
	for _, entry := range tunHelperEnvironment() {
		if entry == "ALDUX_TUN_TEST_KEEP=keep" {
			found = true
		}
	}
	if !found {
		t.Fatal("unrelated helper environment variable was removed")
	}
}

func TestTunCleanupRunsReverseOrder(t *testing.T) {
	cleanup := &tunCleanup{}
	var order []int
	for _, value := range []int{1, 2, 3} {
		value := value
		cleanup.add(func() error {
			order = append(order, value)
			return nil
		})
	}
	if err := cleanup.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if !reflect.DeepEqual(order, []int{3, 2, 1}) {
		t.Fatalf("cleanup order = %v, want [3 2 1]", order)
	}
	if err := cleanup.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
	if len(order) != 3 {
		t.Fatalf("cleanup ran more than once: %v", order)
	}
}
