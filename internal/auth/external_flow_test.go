package auth

import (
	"context"
	"errors"
	"testing"
	"time"
)

var errStateNotFound = errors.New("state not found")

type memoryLoginStateStore struct {
	values map[string]string
}

func (s *memoryLoginStateStore) Save(_ context.Context, state, nonce string, _ time.Duration) error {
	if s.values == nil {
		s.values = map[string]string{}
	}
	s.values[state] = nonce
	return nil
}

func (s *memoryLoginStateStore) Take(_ context.Context, state string) (string, error) {
	nonce, ok := s.values[state]
	if !ok {
		return "", errStateNotFound
	}
	delete(s.values, state)
	return nonce, nil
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
