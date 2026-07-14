package cmdb

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

type Keyring struct {
	version string
	key     []byte
}

func NewKeyring(version string, key []byte) (*Keyring, error) {
	if version == "" {
		return nil, fmt.Errorf("key version is required")
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("AES-256 key must be 32 bytes")
	}
	return &Keyring{version: version, key: append([]byte(nil), key...)}, nil
}

func (k *Keyring) Encrypt(plaintext []byte) (ciphertext, nonce []byte, fingerprint string, err error) {
	block, err := aes.NewCipher(k.key)
	if err != nil {
		return nil, nil, "", err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, "", err
	}
	nonce = make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, nil, "", fmt.Errorf("generate nonce: %w", err)
	}
	ciphertext = aead.Seal(nil, nonce, plaintext, []byte(k.version))
	digest := sha256.Sum256(plaintext)
	return ciphertext, nonce, hex.EncodeToString(digest[:8]), nil
}

func (k *Keyring) Decrypt(ciphertext, nonce []byte, keyVersion string) ([]byte, error) {
	if keyVersion != k.version {
		return nil, fmt.Errorf("unsupported key version %q", keyVersion)
	}
	block, err := aes.NewCipher(k.key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(nonce) != aead.NonceSize() {
		return nil, fmt.Errorf("decrypt credential: invalid nonce length")
	}
	plaintext, err := aead.Open(nil, nonce, ciphertext, []byte(keyVersion))
	if err != nil {
		return nil, fmt.Errorf("decrypt credential: %w", err)
	}
	return plaintext, nil
}

func (k *Keyring) Version() string { return k.version }
