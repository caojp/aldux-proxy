package crypto

import (
	"bytes"
	"crypto/rand"
	"testing"
)

func TestDeriveKey(t *testing.T) {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		t.Fatalf("failed to generate secret: %v", err)
	}

	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		t.Fatalf("failed to generate salt: %v", err)
	}

	key1, err := DeriveKey(secret, salt, []byte("key1"), 32)
	if err != nil {
		t.Fatalf("failed to derive key: %v", err)
	}

	key2, err := DeriveKey(secret, salt, []byte("key2"), 32)
	if err != nil {
		t.Fatalf("failed to derive key: %v", err)
	}

	if len(key1) != 32 {
		t.Errorf("expected key length 32, got %d", len(key1))
	}

	if bytes.Equal(key1, key2) {
		t.Error("different info should produce different keys")
	}

	key1Again, err := DeriveKey(secret, salt, []byte("key1"), 32)
	if err != nil {
		t.Fatalf("failed to derive key: %v", err)
	}

	if !bytes.Equal(key1, key1Again) {
		t.Error("same inputs should produce same key")
	}
}

func TestDeriveKeyDifferentSecrets(t *testing.T) {
	secret1 := make([]byte, 32)
	secret2 := make([]byte, 32)
	rand.Read(secret1)
	rand.Read(secret2)

	salt := make([]byte, 16)
	rand.Read(salt)

	key1, _ := DeriveKey(secret1, salt, []byte("test"), 32)
	key2, _ := DeriveKey(secret2, salt, []byte("test"), 32)

	if bytes.Equal(key1, key2) {
		t.Error("different secrets should produce different keys")
	}
}

func TestDeriveKeyDifferentSalts(t *testing.T) {
	secret := make([]byte, 32)
	rand.Read(secret)

	salt1 := make([]byte, 16)
	salt2 := make([]byte, 16)
	rand.Read(salt1)
	rand.Read(salt2)

	key1, _ := DeriveKey(secret, salt1, []byte("test"), 32)
	key2, _ := DeriveKey(secret, salt2, []byte("test"), 32)

	if bytes.Equal(key1, key2) {
		t.Error("different salts should produce different keys")
	}
}

func TestDeriveKeyKeyLength(t *testing.T) {
	secret := make([]byte, 32)
	salt := make([]byte, 16)
	rand.Read(secret)
	rand.Read(salt)

	tests := []int{16, 24, 32, 64}

	for _, length := range tests {
		t.Run(string(rune(length)), func(t *testing.T) {
			key, err := DeriveKey(secret, salt, []byte("test"), length)
			if err != nil {
				t.Fatalf("failed to derive key: %v", err)
			}
			if len(key) != length {
				t.Errorf("expected key length %d, got %d", length, len(key))
			}
		})
	}
}

func TestDeriveKeys(t *testing.T) {
	secret := make([]byte, 32)
	salt := make([]byte, 16)
	rand.Read(secret)
	rand.Read(salt)

	c2s, s2c, meta, err := DeriveKeys(secret, salt)
	if err != nil {
		t.Fatalf("failed to derive keys: %v", err)
	}

	if len(c2s) != 32 || len(s2c) != 32 || len(meta) != 32 {
		t.Error("all keys should be 32 bytes")
	}

	if bytes.Equal(c2s, s2c) || bytes.Equal(c2s, meta) || bytes.Equal(s2c, meta) {
		t.Error("derived keys should be different")
	}
}
