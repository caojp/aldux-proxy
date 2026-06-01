package crypto

type AEAD interface {
	Seal(dst, nonce, plaintext, additionalData []byte) []byte
	Open(dst, nonce, ciphertext, additionalData []byte) ([]byte, error)
	NonceSize() int
	Overhead() int
}

type AEADCipher interface {
	Name() string
	KeySize() int
	New(key []byte) (AEAD, error)
}
