package kex

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
)

type Ed25519Keypair struct {
	PublicKey  ed25519.PublicKey
	PrivateKey ed25519.PrivateKey
}

func GenerateEd25519Keypair(rand io.Reader) (*Ed25519Keypair, error) {
	pub, priv, err := ed25519.GenerateKey(rand)
	if err != nil {
		return nil, err
	}
	return &Ed25519Keypair{
		PublicKey:  pub,
		PrivateKey: priv,
	}, nil
}

func (kp *Ed25519Keypair) Fingerprint() string {
	hash := sha256.Sum256(kp.PublicKey)
	return hex.EncodeToString(hash[:])
}

func (kp *Ed25519Keypair) Sign(message []byte) []byte {
	return ed25519.Sign(kp.PrivateKey, message)
}

func Ed25519Verify(publicKey ed25519.PublicKey, message, signature []byte) bool {
	return ed25519.Verify(publicKey, message, signature)
}

func LoadEd25519PrivateKey(data []byte) (*Ed25519Keypair, error) {
	if len(data) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("invalid private key size")
	}
	priv := ed25519.PrivateKey(data)
	pub := priv.Public().(ed25519.PublicKey)
	return &Ed25519Keypair{
		PublicKey:  pub,
		PrivateKey: priv,
	}, nil
}
