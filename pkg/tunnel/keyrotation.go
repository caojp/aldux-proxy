package tunnel

import (
	"crypto/rand"
	"fmt"
	"sync"
	"time"

	"aldux-proxy/pkg/crypto"
	"aldux-proxy/pkg/kex"
)

const (
	DefaultKeyRotationInterval = 30 * time.Minute
	MinKeyRotationInterval     = 5 * time.Minute
	MaxKeyRotationInterval     = 120 * time.Minute
)

type KeyRotationManager struct {
	secureTunnel *SecureTunnel
	interval     time.Duration
	stopChan     chan struct{}
	running      bool
	mu           sync.Mutex
}

func NewKeyRotationManager(st *SecureTunnel, interval time.Duration) *KeyRotationManager {
	if interval < MinKeyRotationInterval {
		interval = MinKeyRotationInterval
	}
	if interval > MaxKeyRotationInterval {
		interval = MaxKeyRotationInterval
	}

	return &KeyRotationManager{
		secureTunnel: st,
		interval:     interval,
		stopChan:     make(chan struct{}),
		running:      false,
	}
}

func (m *KeyRotationManager) Start() {
	if m.running {
		return
	}
	m.running = true

	go func() {
		ticker := time.NewTicker(m.interval)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				m.rotateKeys()
			case <-m.stopChan:
				return
			}
		}
	}()
}

func (m *KeyRotationManager) Stop() {
	if !m.running {
		return
	}
	close(m.stopChan)
	m.running = false
}

func (m *KeyRotationManager) rotateKeys() error {
	clientEphemeral, err := kex.GenerateX25519Keypair()
	if err != nil {
		return err
	}

	if err := m.secureTunnel.writeFrameRaw(clientEphemeral.PublicKey.Bytes()); err != nil {
		return err
	}

	resp, err := m.secureTunnel.readFrame()
	if err != nil {
		return err
	}

	if len(resp) < 32 {
		return fmt.Errorf("invalid server public key length: expected 32 bytes, got %d", len(resp))
	}

	serverPubKey := resp[:32]
	sharedSecret, err := clientEphemeral.ComputeSharedSecret(serverPubKey)
	if err != nil {
		return err
	}

	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return fmt.Errorf("failed to generate salt: %w", err)
	}

	readKey, writeKey, err := crypto.DeriveKeysForTunnel(sharedSecret, string(salt), []byte("client-read"), []byte("client-write"))
	if err != nil {
		return err
	}

	c, err := crypto.GetCipher("aes-256-gcm")
	if err != nil {
		return err
	}

	newReadAEAD, err := c.New(readKey)
	if err != nil {
		return err
	}

	newWriteAEAD, err := c.New(writeKey)
	if err != nil {
		return err
	}

	m.secureTunnel.mu.Lock()
	m.secureTunnel.readAEAD = newReadAEAD
	m.secureTunnel.writeAEAD = newWriteAEAD
	m.secureTunnel.mu.Unlock()

	return nil
}

func (m *KeyRotationManager) IsRunning() bool {
	return m.running
}

func (m *KeyRotationManager) SetInterval(interval time.Duration) {
	if interval < MinKeyRotationInterval {
		interval = MinKeyRotationInterval
	}
	if interval > MaxKeyRotationInterval {
		interval = MaxKeyRotationInterval
	}
	m.interval = interval
}