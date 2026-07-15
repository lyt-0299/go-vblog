package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"
	"time"
)

type ExternalLoginAttempt struct {
	Nonce        string
	PKCEVerifier string
	RedirectPath string
}

type ExternalLoginStart struct {
	State         string
	Nonce         string
	PKCEVerifier  string
	PKCEChallenge string
	RedirectPath  string
}

// ExternalLoginStateStore persists a short-lived, single-use state and its expected nonce.
// A production implementation can use Redis; tests use an in-memory fake.
type ExternalLoginStateStore interface {
	Save(context.Context, string, ExternalLoginAttempt, time.Duration) error
	Take(context.Context, string) (ExternalLoginAttempt, error)
}

type ExternalLoginFlow struct {
	store ExternalLoginStateStore
	ttl   time.Duration
}

func NewExternalLoginFlow(store ExternalLoginStateStore, ttl time.Duration) (*ExternalLoginFlow, error) {
	if store == nil || ttl <= 0 {
		return nil, fmt.Errorf("external login state store and positive ttl are required")
	}
	return &ExternalLoginFlow{store: store, ttl: ttl}, nil
}

// Begin generates independent state and nonce values and stores them before redirecting the browser.
func (f *ExternalLoginFlow) Begin(ctx context.Context) (state, nonce string, err error) {
	start, err := f.BeginPKCE(ctx, "/")
	if err != nil {
		return "", "", err
	}
	return start.State, start.Nonce, nil
}

// BeginPKCE creates independent state, nonce and verifier values. Only the
// challenge leaves the backend; the store keeps the verifier for one callback.
func (f *ExternalLoginFlow) BeginPKCE(ctx context.Context, redirectPath string) (ExternalLoginStart, error) {
	redirectPath, err := validateRedirectPath(redirectPath)
	if err != nil {
		return ExternalLoginStart{}, err
	}
	state, err := randomURLToken(32)
	if err != nil {
		return ExternalLoginStart{}, fmt.Errorf("generate OIDC state: %w", err)
	}
	nonce, err := randomURLToken(32)
	if err != nil {
		return ExternalLoginStart{}, fmt.Errorf("generate OIDC nonce: %w", err)
	}
	verifier, err := randomURLToken(32)
	if err != nil {
		return ExternalLoginStart{}, fmt.Errorf("generate PKCE verifier: %w", err)
	}
	attempt := ExternalLoginAttempt{Nonce: nonce, PKCEVerifier: verifier, RedirectPath: redirectPath}
	if err := f.store.Save(ctx, state, attempt, f.ttl); err != nil {
		return ExternalLoginStart{}, fmt.Errorf("save OIDC state: %w", err)
	}
	return ExternalLoginStart{
		State: state, Nonce: nonce, PKCEVerifier: verifier,
		PKCEChallenge: PKCEChallenge(verifier), RedirectPath: redirectPath,
	}, nil
}

func PKCEChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func validateRedirectPath(raw string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Path == "" || !strings.HasPrefix(parsed.Path, "/") ||
		parsed.IsAbs() || parsed.Host != "" || strings.HasPrefix(raw, "//") {
		return "", fmt.Errorf("redirect must be an absolute path on this site")
	}
	return parsed.RequestURI(), nil
}

// ConsumeState removes a state and returns the nonce expected during ID-token verification.
// Calling it twice must fail in the Store so a callback cannot be replayed.
func (f *ExternalLoginFlow) ConsumeState(ctx context.Context, state string) (string, error) {
	attempt, err := f.ConsumeAttempt(ctx, state)
	return attempt.Nonce, err
}

func (f *ExternalLoginFlow) ConsumeAttempt(ctx context.Context, state string) (ExternalLoginAttempt, error) {
	if state == "" {
		return ExternalLoginAttempt{}, fmt.Errorf("OIDC state is required")
	}
	attempt, err := f.store.Take(ctx, state)
	if err != nil {
		return ExternalLoginAttempt{}, fmt.Errorf("consume OIDC state: %w", err)
	}
	return attempt, nil
}

func randomURLToken(size int) (string, error) {
	buffer := make([]byte, size)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buffer), nil
}
