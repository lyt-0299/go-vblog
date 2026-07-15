package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var errStateNotFound = errors.New("state not found")

type memoryLoginStateStore struct {
	mu     sync.Mutex
	values map[string]ExternalLoginAttempt
}

func (s *memoryLoginStateStore) Save(_ context.Context, state string, attempt ExternalLoginAttempt, _ time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.values == nil {
		s.values = map[string]ExternalLoginAttempt{}
	}
	if _, exists := s.values[state]; exists {
		return errors.New("duplicate state")
	}
	s.values[state] = attempt
	return nil
}

func (s *memoryLoginStateStore) Take(_ context.Context, state string) (ExternalLoginAttempt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	attempt, ok := s.values[state]
	if !ok {
		return ExternalLoginAttempt{}, errStateNotFound
	}
	delete(s.values, state)
	return attempt, nil
}

func TestExternalLoginFlowPKCEAndConcurrentSingleUse(t *testing.T) {
	flow, err := NewExternalLoginFlow(&memoryLoginStateStore{}, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	start, err := flow.BeginPKCE(context.Background(), "/admin/jobs?tab=failed")
	if err != nil {
		t.Fatal(err)
	}
	if start.State == start.Nonce || start.Nonce == start.PKCEVerifier || len(start.PKCEVerifier) < 43 {
		t.Fatalf("values must be independent: %+v", start)
	}
	sum := sha256.Sum256([]byte(start.PKCEVerifier))
	if start.PKCEChallenge != base64.RawURLEncoding.EncodeToString(sum[:]) {
		t.Fatal("PKCE S256 challenge mismatch")
	}

	var success atomic.Int32
	var wait sync.WaitGroup
	for range 50 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			attempt, err := flow.ConsumeAttempt(context.Background(), start.State)
			if err == nil {
				if attempt.PKCEVerifier != start.PKCEVerifier || attempt.RedirectPath != start.RedirectPath {
					t.Errorf("attempt=%+v", attempt)
				}
				success.Add(1)
			}
		}()
	}
	wait.Wait()
	if success.Load() != 1 {
		t.Fatalf("successful consumes=%d", success.Load())
	}
}

func TestExternalLoginFlowRejectsOpenRedirect(t *testing.T) {
	flow, _ := NewExternalLoginFlow(&memoryLoginStateStore{}, time.Minute)
	for _, redirect := range []string{"https://evil.example/callback", "//evil.example/callback", "relative/path"} {
		if _, err := flow.BeginPKCE(context.Background(), redirect); err == nil {
			t.Fatalf("redirect %q must be rejected", redirect)
		}
	}
}

func TestExternalLoginFlowStateIsSingleUse(t *testing.T) {
	flow, err := NewExternalLoginFlow(&memoryLoginStateStore{}, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	state, nonce, err := flow.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if state == "" || nonce == "" || state == nonce {
		t.Fatalf("invalid state/nonce: state=%q nonce=%q", state, nonce)
	}
	consumed, err := flow.ConsumeState(context.Background(), state)
	if err != nil {
		t.Fatal(err)
	}
	if consumed != nonce {
		t.Fatalf("nonce=%q want=%q", consumed, nonce)
	}
	if _, err := flow.ConsumeState(context.Background(), state); err == nil {
		t.Fatal("replayed state must be rejected")
	}
}

func TestNewExternalLoginFlowRejectsInvalidConfig(t *testing.T) {
	if _, err := NewExternalLoginFlow(nil, time.Minute); err == nil {
		t.Fatal("expected missing store error")
	}
	if _, err := NewExternalLoginFlow(&memoryLoginStateStore{}, 0); err == nil {
		t.Fatal("expected invalid ttl error")
	}
}
