package crypto

import (
	"fmt"
	"sync"
)

var (
	ciphers   = make(map[string]func() AEADCipher)
	cipherMux sync.RWMutex
)

func RegisterCipher(name string, factory func() AEADCipher) {
	cipherMux.Lock()
	defer cipherMux.Unlock()

	if _, exists := ciphers[name]; exists {
		panic(fmt.Sprintf("cipher %s already registered", name))
	}
	ciphers[name] = factory
}

func GetCipher(name string) (AEADCipher, error) {
	cipherMux.RLock()
	defer cipherMux.RUnlock()

	factory, exists := ciphers[name]
	if !exists {
		return nil, fmt.Errorf("cipher %s not found", name)
	}

	return factory(), nil
}

func ListCiphers() []string {
	cipherMux.RLock()
	defer cipherMux.RUnlock()

	names := make([]string, 0, len(ciphers))
	for name := range ciphers {
		names = append(names, name)
	}
	return names
}
