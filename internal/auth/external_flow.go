package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"time"
)

// ExternalLoginStateStore persists a short-lived, single-use state and its expected nonce.
// A production implementation can use Redis; tests use an in-memory fake.
type ExternalLoginStateStore interface {
	Save(context.Context, string, string, time.Duration) error
	Take(context.Context, string) (string, error)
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
	state, err = randomURLToken(32)
	if err != nil {
		return "", "", fmt.Errorf("generate OIDC state: %w", err)
	}
	nonce, err = randomURLToken(32)
	if err != nil {
		return "", "", fmt.Errorf("generate OIDC nonce: %w", err)
	}
	if err := f.store.Save(ctx, state, nonce, f.ttl); err != nil {
		return "", "", fmt.Errorf("save OIDC state: %w", err)
	}
	return state, nonce, nil
}

// ConsumeState removes a state and returns the nonce expected during ID-token verification.
// Calling it twice must fail in the Store so a callback cannot be replayed.
func (f *ExternalLoginFlow) ConsumeState(ctx context.Context, state string) (string, error) {
	if state == "" {
		return "", fmt.Errorf("OIDC state is required")
	}
	nonce, err := f.store.Take(ctx, state)
	if err != nil {
		return "", fmt.Errorf("consume OIDC state: %w", err)
	}
	return nonce, nil
}

func randomURLToken(size int) (string, error) {
	buffer := make([]byte, size)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buffer), nil
}
