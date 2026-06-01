package kex

import (
	"crypto/ecdh"
	"crypto/rand"
	"fmt"
)

type X25519Keypair struct {
	PublicKey  *ecdh.PublicKey
	PrivateKey *ecdh.PrivateKey
}

func GenerateX25519Keypair() (*X25519Keypair, error) {
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return &X25519Keypair{
		PublicKey:  priv.PublicKey(),
		PrivateKey: priv,
	}, nil
}

func (kp *X25519Keypair) ComputeSharedSecret(peerPublicKey []byte) ([]byte, error) {
	pub, err := ecdh.X25519().NewPublicKey(peerPublicKey)
	if err != nil {
		return nil, fmt.Errorf("invalid peer public key: %w", err)
	}
	return kp.PrivateKey.ECDH(pub)
}

func LoadX25519PublicKey(data []byte) (*ecdh.PublicKey, error) {
	return ecdh.X25519().NewPublicKey(data)
}
