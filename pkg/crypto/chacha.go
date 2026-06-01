package crypto

import (
	"crypto/cipher"
	"fmt"

	"golang.org/x/crypto/chacha20poly1305"
)

func init() {
	RegisterCipher("chacha20-poly1305", func() AEADCipher {
		return &chachaCipher{}
	})
}

type chachaCipher struct{}

func (c *chachaCipher) Name() string {
	return "chacha20-poly1305"
}

func (c *chachaCipher) KeySize() int {
	return chacha20poly1305.KeySize
}

func (c *chachaCipher) New(key []byte) (AEAD, error) {
	if len(key) != c.KeySize() {
		return nil, fmt.Errorf("invalid key size: expected %d, got %d", c.KeySize(), len(key))
	}

	aead, err := chacha20poly1305.New(key)
	if err != nil {
		return nil, err
	}

	return &chachaAEAD{aead: aead}, nil
}

type chachaAEAD struct {
	aead cipher.AEAD
}

func (c *chachaAEAD) Seal(dst, nonce, plaintext, additionalData []byte) []byte {
	return c.aead.Seal(dst, nonce, plaintext, additionalData)
}

func (c *chachaAEAD) Open(dst, nonce, ciphertext, additionalData []byte) ([]byte, error) {
	return c.aead.Open(dst, nonce, ciphertext, additionalData)
}

func (c *chachaAEAD) NonceSize() int {
	return c.aead.NonceSize()
}

func (c *chachaAEAD) Overhead() int {
	return c.aead.Overhead()
}
