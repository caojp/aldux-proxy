package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"fmt"
)

func init() {
	RegisterCipher("aes-256-gcm", func() AEADCipher {
		return &aesgcmCipher{}
	})
}

type aesgcmCipher struct{}

func (c *aesgcmCipher) Name() string {
	return "aes-256-gcm"
}

func (c *aesgcmCipher) KeySize() int {
	return 32
}

func (c *aesgcmCipher) New(key []byte) (AEAD, error) {
	if len(key) != c.KeySize() {
		return nil, fmt.Errorf("invalid key size: expected %d, got %d", c.KeySize(), len(key))
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	return &aesgcmAEAD{gcm: gcm}, nil
}

type aesgcmAEAD struct {
	gcm cipher.AEAD
}

func (a *aesgcmAEAD) Seal(dst, nonce, plaintext, additionalData []byte) []byte {
	return a.gcm.Seal(dst, nonce, plaintext, additionalData)
}

func (a *aesgcmAEAD) Open(dst, nonce, ciphertext, additionalData []byte) ([]byte, error) {
	return a.gcm.Open(dst, nonce, ciphertext, additionalData)
}

func (a *aesgcmAEAD) NonceSize() int {
	return a.gcm.NonceSize()
}

func (a *aesgcmAEAD) Overhead() int {
	return a.gcm.Overhead()
}
