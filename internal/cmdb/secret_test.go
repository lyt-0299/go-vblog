package cmdb

import (
	"bytes"
	"testing"
)

func TestKeyringRoundTrip(t *testing.T) {
	keyring, err := NewKeyring("v1", []byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	ciphertext, nonce, fingerprint, err := keyring.Encrypt([]byte(`{"access_key":"secret"}`))
	if err != nil {
		t.Fatal(err)
	}
	if fingerprint == "" || string(ciphertext) == `{"access_key":"secret"}` {
		t.Fatal("credential was not protected")
	}
	plaintext, err := keyring.Decrypt(ciphertext, nonce, "v1")
	if err != nil {
		t.Fatal(err)
	}
	if string(plaintext) != `{"access_key":"secret"}` {
		t.Fatalf("unexpected plaintext %s", plaintext)
	}
}

func TestKeyringRejectsTamperingAndWrongVersion(t *testing.T) {
	keyring, err := NewKeyring("v1", []byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	ciphertext, nonce, _, err := keyring.Encrypt([]byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	tampered := append([]byte(nil), ciphertext...)
	tampered[len(tampered)-1] ^= 0xff
	if _, err := keyring.Decrypt(tampered, nonce, "v1"); err == nil {
		t.Fatal("tampered ciphertext must fail authentication")
	}
	if _, err := keyring.Decrypt(ciphertext, nonce, "v2"); err == nil {
		t.Fatal("unknown key version must be rejected")
	}
	if _, err := keyring.Decrypt(ciphertext, nonce[:len(nonce)-1], "v1"); err == nil {
		t.Fatal("invalid nonce length must return an error instead of panicking")
	}
}

func TestNewKeyringCopiesCallerKey(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	keyring, err := NewKeyring("v1", key)
	if err != nil {
		t.Fatal(err)
	}
	for index := range key {
		key[index] = 0
	}
	ciphertext, nonce, _, err := keyring.Encrypt([]byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	plaintext, err := keyring.Decrypt(ciphertext, nonce, "v1")
	if err != nil || !bytes.Equal(plaintext, []byte("secret")) {
		t.Fatalf("plaintext=%q err=%v", plaintext, err)
	}
}
