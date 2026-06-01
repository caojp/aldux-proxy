package kex

import (
	"bytes"
	"crypto/rand"
	"testing"
)

func TestGenerateEd25519Keypair(t *testing.T) {
	kp, err := GenerateEd25519Keypair(rand.Reader)
	if err != nil {
		t.Fatalf("failed to generate key pair: %v", err)
	}

	if kp == nil {
		t.Fatal("key pair should not be nil")
	}

	if len(kp.PublicKey) != 32 {
		t.Errorf("expected public key length 32, got %d", len(kp.PublicKey))
	}

	if len(kp.PrivateKey) != 64 {
		t.Errorf("expected private key length 64, got %d", len(kp.PrivateKey))
	}
}

func TestEd25519Fingerprint(t *testing.T) {
	kp, err := GenerateEd25519Keypair(rand.Reader)
	if err != nil {
		t.Fatalf("failed to generate key pair: %v", err)
	}

	fp := kp.Fingerprint()
	if fp == "" {
		t.Error("fingerprint should not be empty")
	}

	if len(fp) != 64 {
		t.Errorf("expected fingerprint length 64 (hex), got %d", len(fp))
	}
}

func TestEd25519SignVerify(t *testing.T) {
	kp, err := GenerateEd25519Keypair(rand.Reader)
	if err != nil {
		t.Fatalf("failed to generate key pair: %v", err)
	}

	message := []byte("test message for signing")

	signature := kp.Sign(message)
	if len(signature) == 0 {
		t.Error("signature should not be empty")
	}

	if !Ed25519Verify(kp.PublicKey, message, signature) {
		t.Error("signature verification failed")
	}

	wrongMessage := []byte("wrong message")
	if Ed25519Verify(kp.PublicKey, wrongMessage, signature) {
		t.Error("verification should fail for wrong message")
	}
}

func TestLoadEd25519PrivateKey(t *testing.T) {
	kp, err := GenerateEd25519Keypair(rand.Reader)
	if err != nil {
		t.Fatalf("failed to generate key pair: %v", err)
	}

	loaded, err := LoadEd25519PrivateKey(kp.PrivateKey)
	if err != nil {
		t.Fatalf("failed to load private key: %v", err)
	}

	if !bytes.Equal(kp.PublicKey, loaded.PublicKey) {
		t.Error("public keys should match")
	}

	if !bytes.Equal(kp.PrivateKey, loaded.PrivateKey) {
		t.Error("private keys should match")
	}
}
