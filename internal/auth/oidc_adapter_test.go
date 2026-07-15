package auth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeOIDCProvider struct {
	server   *httptest.Server
	key      *rsa.PrivateKey
	mu       sync.Mutex
	usedCode map[string]bool
	nonce    string
	active   bool
	delay    time.Duration
}

func newFakeOIDCProvider(t *testing.T) *fakeOIDCProvider {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	provider := &fakeOIDCProvider{key: key, usedCode: make(map[string]bool), nonce: "expected-nonce", active: true}
	provider.server = httptest.NewTLSServer(http.HandlerFunc(provider.serveHTTP))
	t.Cleanup(provider.server.Close)
	return provider
}

func (p *fakeOIDCProvider) serveHTTP(response http.ResponseWriter, request *http.Request) {
	switch request.URL.Path {
	case "/.well-known/openid-configuration":
		writeJSON(response, map[string]any{
			"issuer": p.server.URL, "authorization_endpoint": p.server.URL + "/authorize",
			"token_endpoint": p.server.URL + "/token", "jwks_uri": p.server.URL + "/keys",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	case "/keys":
		n := base64.RawURLEncoding.EncodeToString(p.key.PublicKey.N.Bytes())
		e := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(p.key.PublicKey.E)).Bytes())
		writeJSON(response, map[string]any{"keys": []map[string]any{{"kty": "RSA", "kid": "lesson-key", "use": "sig", "alg": "RS256", "n": n, "e": e}}})
	case "/token":
		if p.delay > 0 {
			time.Sleep(p.delay)
		}
		_ = request.ParseForm()
		code := request.Form.Get("code")
		if code == "" || request.Form.Get("code_verifier") != "lesson-verifier" {
			http.Error(response, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		p.mu.Lock()
		if p.usedCode[code] {
			p.mu.Unlock()
			http.Error(response, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		p.usedCode[code] = true
		p.mu.Unlock()
		idToken, err := p.signIDToken()
		if err != nil {
			http.Error(response, err.Error(), http.StatusInternalServerError)
			return
		}
		response.Header().Set("Content-Type", "application/json")
		writeJSON(response, map[string]any{"access_token": "provider-access", "token_type": "Bearer", "expires_in": 60, "id_token": idToken})
	default:
		http.NotFound(response, request)
	}
}

func (p *fakeOIDCProvider) signIDToken() (string, error) {
	header, _ := json.Marshal(map[string]any{"alg": "RS256", "kid": "lesson-key", "typ": "JWT"})
	claims, _ := json.Marshal(map[string]any{
		"iss": p.server.URL, "aud": "vblog", "sub": "directory-42",
		"exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Unix(),
		"nonce": p.nonce, "preferred_username": "ops-user", "email": "OPS@example.com",
		"groups": []string{"ops", "release"}, "active": p.active,
	})
	unsigned := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(claims)
	digest := crypto.SHA256.New()
	_, _ = digest.Write([]byte(unsigned))
	signature, err := rsa.SignPKCS1v15(rand.Reader, p.key, crypto.SHA256, digest.Sum(nil))
	if err != nil {
		return "", err
	}
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

func writeJSON(response http.ResponseWriter, value any) {
	response.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(response).Encode(value)
}

func newTestOIDCAdapter(t *testing.T, provider *fakeOIDCProvider, timeout time.Duration) *OIDCAdapter {
	t.Helper()
	adapter, err := NewOIDCAdapter(context.Background(), OIDCConfig{
		Name: "corp", Issuer: provider.server.URL, ClientID: "vblog", ClientSecret: "test-only",
		RedirectURI: "https://vblog.example.com/auth/callback", Scopes: []string{"profile", "email"},
		Timeout: timeout, HTTPClient: provider.server.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return adapter
}

func TestOIDCAdapterExchangesCodeAndValidatesIdentity(t *testing.T) {
	provider := newFakeOIDCProvider(t)
	adapter := newTestOIDCAdapter(t, provider, time.Second)
	principal, err := adapter.Exchange(context.Background(), ExternalCredential{
		Code: "once", Nonce: "expected-nonce", PKCEVerifier: "lesson-verifier",
	})
	if err != nil {
		t.Fatal(err)
	}
	if principal.Provider != "corp" || principal.Subject != "directory-42" || principal.Email != "ops@example.com" {
		t.Fatalf("unexpected principal: %#v", principal)
	}
	if strings.Join(principal.Groups, ",") != "ops,release" {
		t.Fatalf("unexpected groups: %v", principal.Groups)
	}
}

func TestOIDCAdapterRejectsNonceDisabledUserAndReplay(t *testing.T) {
	t.Run("nonce mismatch", func(t *testing.T) {
		provider := newFakeOIDCProvider(t)
		adapter := newTestOIDCAdapter(t, provider, time.Second)
		_, err := adapter.Exchange(context.Background(), ExternalCredential{Code: "nonce", Nonce: "wrong", PKCEVerifier: "lesson-verifier"})
		if err == nil || !strings.Contains(err.Error(), "nonce mismatch") {
			t.Fatalf("expected nonce mismatch, got %v", err)
		}
	})
	t.Run("disabled", func(t *testing.T) {
		provider := newFakeOIDCProvider(t)
		provider.active = false
		adapter := newTestOIDCAdapter(t, provider, time.Second)
		_, err := adapter.Exchange(context.Background(), ExternalCredential{Code: "disabled", Nonce: provider.nonce, PKCEVerifier: "lesson-verifier"})
		if err != ErrExternalUserDisabled {
			t.Fatalf("expected disabled user, got %v", err)
		}
	})
	t.Run("code replay", func(t *testing.T) {
		provider := newFakeOIDCProvider(t)
		adapter := newTestOIDCAdapter(t, provider, time.Second)
		credential := ExternalCredential{Code: "replay", Nonce: provider.nonce, PKCEVerifier: "lesson-verifier"}
		if _, err := adapter.Exchange(context.Background(), credential); err != nil {
			t.Fatal(err)
		}
		if _, err := adapter.Exchange(context.Background(), credential); err == nil {
			t.Fatal("expected replay to fail")
		}
	})
}

func TestOIDCAdapterReportsProviderTimeout(t *testing.T) {
	provider := newFakeOIDCProvider(t)
	provider.delay = 100 * time.Millisecond
	adapter := newTestOIDCAdapter(t, provider, 20*time.Millisecond)
	_, err := adapter.Exchange(context.Background(), ExternalCredential{Code: "slow", Nonce: provider.nonce, PKCEVerifier: "lesson-verifier"})
	if err == nil || !strings.Contains(err.Error(), ErrExternalProviderUnavailable.Error()) {
		t.Fatalf("expected provider timeout classification, got %v", err)
	}
}

func TestOIDCConfigRejectsUntrustedShapes(t *testing.T) {
	for name, mutate := range map[string]func(*OIDCConfig){
		"http issuer":       func(config *OIDCConfig) { config.Issuer = "http://idp.example.com" },
		"relative redirect": func(config *OIDCConfig) { config.RedirectURI = "/callback" },
		"missing secret":    func(config *OIDCConfig) { config.ClientSecret = "" },
	} {
		t.Run(name, func(t *testing.T) {
			config := OIDCConfig{Name: "corp", Issuer: "https://idp.example.com", ClientID: "vblog", ClientSecret: "secret", RedirectURI: "https://vblog.example.com/callback", Timeout: time.Second}
			mutate(&config)
			if err := validateOIDCConfig(config); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}
