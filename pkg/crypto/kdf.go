package crypto

import (
	"crypto/sha256"
	"io"

	"golang.org/x/crypto/hkdf"
)

func DeriveKey(secret []byte, salt []byte, info []byte, keyLen int) ([]byte, error) {
	if salt == nil {
		salt = make([]byte, sha256.Size)
	}

	hkdf := hkdf.New(sha256.New, secret, salt, info)
	key := make([]byte, keyLen)

	if _, err := io.ReadFull(hkdf, key); err != nil {
		return nil, err
	}

	return key, nil
}

func DeriveKeys(secret []byte, salt []byte) (c2sKey []byte, s2cKey []byte, metaKey []byte, err error) {
	c2sKey, err = DeriveKey(secret, salt, []byte("c2s"), 32)
	if err != nil {
		return nil, nil, nil, err
	}

	s2cKey, err = DeriveKey(secret, salt, []byte("s2c"), 32)
	if err != nil {
		return nil, nil, nil, err
	}

	metaKey, err = DeriveKey(secret, salt, []byte("meta"), 32)
	if err != nil {
		return nil, nil, nil, err
	}

	return c2sKey, s2cKey, metaKey, nil
}

func DeriveKeysForTunnel(secret []byte, salt string, readInfo, writeInfo []byte) (readKey []byte, writeKey []byte, err error) {
	saltBytes := []byte(salt)
	readKey, err = DeriveKey(secret, saltBytes, readInfo, 32)
	if err != nil {
		return nil, nil, err
	}

	writeKey, err = DeriveKey(secret, saltBytes, writeInfo, 32)
	if err != nil {
		return nil, nil, err
	}

	return readKey, writeKey, nil
}
