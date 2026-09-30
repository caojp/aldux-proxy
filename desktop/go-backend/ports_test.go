package main

import (
	"net"
	"testing"
	"time"
)

// busyPort 返回一个"已被占用"的端口，以及持有它的 listener（由调用方关闭）。
func busyPort(t *testing.T) (int, net.Listener) {
	t.Helper()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to reserve a port: %v", err)
	}
	return l.Addr().(*net.TCPAddr).Port, l
}

// freePort 返回一个当前空闲的端口号。
func freePort(t *testing.T) int {
	t.Helper()

	port, l := busyPort(t)
	if err := l.Close(); err != nil {
		t.Fatalf("failed to release port %d: %v", port, err)
	}
	return port
}

func TestLocalAddrIsLoopback(t *testing.T) {
	if got, want := localAddr(8080), "127.0.0.1:8080"; got != want {
		t.Fatalf("localAddr(8080) = %q, want %q", got, want)
	}
}

func TestIsPortAvailable(t *testing.T) {
	port, l := busyPort(t)
	defer l.Close()

	if isPortAvailable(port) {
		t.Fatalf("port %d is held by a listener and must not be reported as available", port)
	}
}

func TestIsPortAvailableOnFreePort(t *testing.T) {
	if port := freePort(t); !isPortAvailable(port) {
		t.Fatalf("port %d was just released and should be available", port)
	}
}

func TestWaitForPortDetectsListener(t *testing.T) {
	port, l := busyPort(t)
	defer l.Close()

	if !waitForPort(port, time.Second) {
		t.Fatalf("expected waitForPort to detect the listener on %d", port)
	}
}

func TestWaitForPortTimesOutOnClosedPort(t *testing.T) {
	port := freePort(t)

	if waitForPort(port, 300*time.Millisecond) {
		t.Fatalf("expected waitForPort to time out on closed port %d", port)
	}
}

func TestPortListening(t *testing.T) {
	t.Run("non-positive port means not applicable", func(t *testing.T) {
		// 只开了 HTTP 代理时 SOCKS5 端口为 0，这种情况不能算失败。
		if !portListening(0) {
			t.Error("portListening(0) = false, want true")
		}
		if !portListening(-1) {
			t.Error("portListening(-1) = false, want true")
		}
	})

	t.Run("detects a live listener", func(t *testing.T) {
		port, l := busyPort(t)
		defer l.Close()

		if !portListening(port) {
			t.Errorf("portListening(%d) = false, want true", port)
		}
	})

	t.Run("detects a closed port", func(t *testing.T) {
		if port := freePort(t); portListening(port) {
			t.Errorf("portListening(%d) = true, want false", port)
		}
	})
}
