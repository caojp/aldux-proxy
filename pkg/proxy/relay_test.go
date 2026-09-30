package proxy

import (
	"bytes"
	"errors"
	"io"
	"net"
	"testing"
	"time"
)

// failingReader 立刻返回固定错误，用于确定性地触发 onCopyErr。
type failingReader struct{ err error }

func (r failingReader) Read([]byte) (int, error) { return 0, r.err }

// 双向转发：client → target 与 target → client 都要通。
func TestRelay_ForwardsBothDirections(t *testing.T) {
	client, clientPeer := net.Pipe()
	target, targetPeer := net.Pipe()

	done := make(chan struct{})
	go func() {
		Relay(client, target, client, nil)
		close(done)
	}()

	go func() { _, _ = clientPeer.Write([]byte("ping")) }()

	got := make([]byte, 4)
	if _, err := io.ReadFull(targetPeer, got); err != nil {
		t.Fatalf("上传方向读取失败: %v", err)
	}
	if string(got) != "ping" {
		t.Errorf("上传方向 = %q, want ping", got)
	}

	go func() { _, _ = targetPeer.Write([]byte("pong")) }()

	if _, err := io.ReadFull(clientPeer, got); err != nil {
		t.Fatalf("下载方向读取失败: %v", err)
	}
	if string(got) != "pong" {
		t.Errorf("下载方向 = %q, want pong", got)
	}

	clientPeer.Close()
	targetPeer.Close()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("连接关闭后 Relay 未返回")
	}
}

// 复制失败时必须带着方向回调，且原样传出底层错误。
// 上行读取失败是确定性的：failingReader 立即返回错误。
func TestRelay_ReportsCopyErrorWithDirection(t *testing.T) {
	client, clientPeer := net.Pipe()
	defer clientPeer.Close()
	target, targetPeer := net.Pipe()
	defer targetPeer.Close()

	errBoom := errors.New("boom")

	directions := make(chan string, 4)
	errs := make(chan error, 4)

	go Relay(client, target, failingReader{err: errBoom}, func(direction string, err error) {
		directions <- direction
		errs <- err
	})

	select {
	case direction := <-directions:
		if direction != "upload" {
			t.Errorf("首个失败方向 = %q, want upload", direction)
		}
		if err := <-errs; !errors.Is(err, errBoom) {
			t.Errorf("回调错误 = %v, want %v", err, errBoom)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("复制失败时 onCopyErr 未被调用")
	}
}

func TestRelay_NilErrorCallbackIsSafe(t *testing.T) {
	client, clientPeer := net.Pipe()
	defer clientPeer.Close()
	target, targetPeer := net.Pipe()
	defer targetPeer.Close()

	done := make(chan struct{})
	go func() {
		Relay(client, target, failingReader{err: errors.New("boom")}, nil)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("onCopyErr 为 nil 时 Relay 不应阻塞")
	}
}

func TestBuildConnectRequest_EncodesDomainName(t *testing.T) {
	got := buildConnectRequest("example.com", 443)

	want := []byte{Version, Connect, 0x00, DomainName, 11}
	want = append(want, []byte("example.com")...)
	want = append(want, 0x01, 0xBB) // 443

	if !bytes.Equal(got, want) {
		t.Errorf("域名请求 = %v, want %v", got, want)
	}
}

func TestBuildConnectRequest_EncodesIPv4(t *testing.T) {
	got := buildConnectRequest("1.2.3.4", 80)

	want := []byte{Version, Connect, 0x00, IPv4, 1, 2, 3, 4, 0x00, 0x50}

	if !bytes.Equal(got, want) {
		t.Errorf("IPv4 请求 = %v, want %v", got, want)
	}
}

func TestBuildConnectRequest_EncodesIPv6(t *testing.T) {
	got := buildConnectRequest("::1", 8080)

	want := []byte{Version, Connect, 0x00, IPv6}
	want = append(want, net.ParseIP("::1").To16()...)
	want = append(want, 0x1F, 0x90) // 8080

	if !bytes.Equal(got, want) {
		t.Errorf("IPv6 请求 = %v, want %v", got, want)
	}
}

// 请求报文与 ReadRequest 必须能互相解析，避免两侧编码漂移。
func TestBuildConnectRequest_RoundTripsThroughReadRequest(t *testing.T) {
	client, peer := net.Pipe()
	defer client.Close()

	go func() {
		_, _ = peer.Write(buildConnectRequest("example.com", 443))
		peer.Close()
	}()

	req, err := ReadRequest(client)
	if err != nil {
		t.Fatalf("ReadRequest 返回错误: %v", err)
	}
	if req.Command != Connect || req.DstAddr != "example.com" || req.DstPort != 443 {
		t.Errorf("解析结果 = %+v", req)
	}
}
