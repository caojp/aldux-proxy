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

	if config.MaxFrameSize != 64*1024 {
		t.Errorf("expected MaxFrameSize 65536, got %d", config.MaxFrameSize)
	}

	if config.MaxReceiveBuffer != 256*1024 {
		t.Errorf("expected MaxReceiveBuffer 262144, got %d", config.MaxReceiveBuffer)
	}
}
