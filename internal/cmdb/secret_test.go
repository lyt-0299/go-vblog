package cmdb

import "testing"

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
