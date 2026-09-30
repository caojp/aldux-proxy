package crypto

import (
	"bytes"
	"crypto/rand"
	"testing"
)

func TestAEADRegistry(t *testing.T) {
	tests := []struct {
		name      string
		algName   string
		keySize   int
		shouldErr bool
	}{
		{"AES-256-GCM", "aes-256-gcm", 32, false},
		{"ChaCha20-Poly1305", "chacha20-poly1305", 32, false},
		{"Unknown", "unknown", 32, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cipher, err := GetCipher(tt.algName)
			if tt.shouldErr {
				if err == nil {
					t.Errorf("expected error for %s, got nil", tt.algName)
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error for %s: %v", tt.algName, err)
				return
			}

			if cipher.Name() != tt.algName {
				t.Errorf("expected name %s, got %s", tt.algName, cipher.Name())
			}

			if cipher.KeySize() != tt.keySize {
				t.Errorf("expected key size %d, got %d", tt.keySize, cipher.KeySize())
			}
		})
	}
}

func TestAES256GCM(t *testing.T) {
	cipher, err := GetCipher("aes-256-gcm")
	if err != nil {
		t.Fatalf("failed to get cipher: %v", err)
	}

	key := make([]byte, cipher.KeySize())
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("failed to generate key: %v", err)
	}

	aead, err := cipher.New(key)
	if err != nil {
		t.Fatalf("failed to create AEAD: %v", err)
	}

	plaintext := []byte("hello, world!")
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		t.Fatalf("failed to generate nonce: %v", err)
	}

	ciphertext := aead.Seal(nil, nonce, plaintext, nil)

	decrypted, err := aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		t.Fatalf("failed to decrypt: %v", err)
	}

	if !bytes.Equal(plaintext, decrypted) {
		t.Errorf("decrypted text doesn't match: got %s, want %s", decrypted, plaintext)
	}
}

func TestChaCha20Poly1305(t *testing.T) {
	cipher, err := GetCipher("chacha20-poly1305")
	if err != nil {
		t.Fatalf("failed to get cipher: %v", err)
	}

	key := make([]byte, cipher.KeySize())
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("failed to generate key: %v", err)
	}

	aead, err := cipher.New(key)
	if err != nil {
		t.Fatalf("failed to create AEAD: %v", err)
	}

	plaintext := []byte("hello, world!")
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		t.Fatalf("failed to generate nonce: %v", err)
	}

	ciphertext := aead.Seal(nil, nonce, plaintext, nil)

	decrypted, err := aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		t.Fatalf("failed to decrypt: %v", err)
	}

	if !bytes.Equal(plaintext, decrypted) {
		t.Errorf("decrypted text doesn't match: got %s, want %s", decrypted, plaintext)
	}
}

func TestAEADOverhead(t *testing.T) {
	ciphers := []string{"aes-256-gcm", "chacha20-poly1305"}

	for _, name := range ciphers {
		t.Run(name, func(t *testing.T) {
			cipher, err := GetCipher(name)
			if err != nil {
				t.Fatalf("failed to get cipher: %v", err)
			}

			key := make([]byte, cipher.KeySize())
			aead, err := cipher.New(key)
			if err != nil {
				t.Fatalf("failed to create AEAD: %v", err)
			}

			plaintext := []byte("test")
			nonce := make([]byte, aead.NonceSize())

			ciphertext := aead.Seal(nil, nonce, plaintext, nil)

			expectedLen := len(plaintext) + aead.Overhead()
			if len(ciphertext) != expectedLen {
				t.Errorf("ciphertext length mismatch: got %d, want %d", len(ciphertext), expectedLen)
			}
		})
	}
}

func TestRegisterCipher(t *testing.T) {
	testCipher := &mockCipher{name: "test-cipher", keySize: 16}
	RegisterCipher("test-cipher", func() AEADCipher { return testCipher })

	cipher, err := GetCipher("test-cipher")
	if err != nil {
		t.Fatalf("failed to get registered cipher: %v", err)
	}

	if cipher.Name() != "test-cipher" {
		t.Errorf("expected name test-cipher, got %s", cipher.Name())
	}
}

type mockCipher struct {
	name    string
	keySize int
}

func (m *mockCipher) Name() string                 { return m.name }
func (m *mockCipher) KeySize() int                 { return m.keySize }
func (m *mockCipher) New(key []byte) (AEAD, error) { return nil, nil }
