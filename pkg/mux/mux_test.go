package mux

import (
	"testing"
	"time"
)

func TestDefaultConfig(t *testing.T) {
	config := DefaultConfig()

	if config.KeepAliveDisabled {
		t.Error("KeepAlive should not be disabled by default")
	}

	if config.KeepAliveInterval != 10*time.Second {
		t.Errorf("expected KeepAliveInterval 10s, got %v", config.KeepAliveInterval)
	}

	if config.KeepAliveTimeout != 30*time.Second {
		t.Errorf("expected KeepAliveTimeout 30s, got %v", config.KeepAliveTimeout)
	}

	// 使用 smux 默认值，不修改 MaxFrameSize 和 MaxReceiveBuffer
	if config.MaxFrameSize != 32768 {
		t.Errorf("expected MaxFrameSize 32768, got %d", config.MaxFrameSize)
	}

	if config.MaxReceiveBuffer != 4194304 {
		t.Errorf("expected MaxReceiveBuffer 4194304, got %d", config.MaxReceiveBuffer)
	}
}
