package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"vblog-stage1-book-api/internal/pkg/apperror"
	"vblog-stage1-book-api/internal/user"
)

func TestMemoryLoginFailureStoreLocksRecoversAndUnlocks(t *testing.T) {
	config := LoginGuardConfig{Window: time.Minute, LockDuration: 2 * time.Minute, MaxUser: 2, MaxIP: 10, MaxPair: 10}
	store, err := NewMemoryLoginFailureStore(config)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 7, 15, 10, 0, 0, 0, time.UTC)
	for range 2 {
		if err := store.RecordFailure(context.Background(), "Admin", "192.0.2.10", now); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.Check(context.Background(), "admin", "192.0.2.10", now); !errors.Is(err, ErrLoginTemporarilyLocked) {
		t.Fatalf("expected temporary lock, got %v", err)
	}
	if err := store.Check(context.Background(), "admin", "192.0.2.10", now.Add(3*time.Minute)); err != nil {
		t.Fatalf("expected automatic recovery, got %v", err)
	}
	if err := store.RecordFailure(context.Background(), "admin", "192.0.2.10", now.Add(4*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := store.Unlock(context.Background(), "admin"); err != nil {
		t.Fatal(err)
	}
	if err := store.Check(context.Background(), "admin", "192.0.2.10", now.Add(4*time.Minute)); err != nil {
		t.Fatalf("expected administrator unlock, got %v", err)
	}
}

func TestMemoryLoginFailureStoreSeparatesUserIPAndPair(t *testing.T) {
	config := LoginGuardConfig{Window: time.Minute, LockDuration: time.Minute, MaxUser: 10, MaxIP: 2, MaxPair: 10}
	store, _ := NewMemoryLoginFailureStore(config)
	now := time.Now()
	if err := store.RecordFailure(context.Background(), "alice", "192.0.2.20", now); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordFailure(context.Background(), "bob", "192.0.2.20", now); err != nil {
		t.Fatal(err)
	}
	if err := store.Check(context.Background(), "carol", "192.0.2.20", now); !errors.Is(err, ErrLoginRateLimited) {
		t.Fatalf("expected IP dimension to block password spraying, got %v", err)
	}
	if err := store.Check(context.Background(), "carol", "192.0.2.21", now); err != nil {
		t.Fatalf("different IP should not inherit the block: %v", err)
	}
}

func TestServiceBcryptCapacityReturnsBusyAndRaceSafe(t *testing.T) {
	svc, userRepo, _ := newTestAuthService()
	addTestUser(t, userRepo, "admin", "admin123", user.UserStatusActive)
	guard, _ := NewMemoryLoginFailureStore(LoginGuardConfig{Window: time.Minute, LockDuration: time.Minute, MaxUser: 100, MaxIP: 100, MaxPair: 100})
	if err := svc.ConfigureLoginProtection(guard, 1, time.Nanosecond); err != nil {
		t.Fatal(err)
	}
	// Occupy the single permit deterministically; the next login must not start another expensive bcrypt comparison.
	svc.bcryptGate <- struct{}{}
	_, err := svc.Login(context.Background(), LoginRequest{Username: "admin", Password: "admin123", ClientIP: "192.0.2.30"})
	<-svc.bcryptGate
	if appErr, ok := apperror.From(err); !ok || appErr.HTTPStatus != 503 {
		t.Fatalf("expected busy 503, got %v", err)
	}
}

func TestServiceLoginLockUsesEnumerationSafeError(t *testing.T) {
	svc, userRepo, _ := newTestAuthService()
	addTestUser(t, userRepo, "admin", "admin123", user.UserStatusActive)
	guard, _ := NewMemoryLoginFailureStore(LoginGuardConfig{Window: time.Minute, LockDuration: time.Minute, MaxUser: 1, MaxIP: 10, MaxPair: 10})
	if err := svc.ConfigureLoginProtection(guard, 1, time.Second); err != nil {
		t.Fatal(err)
	}
	_, _ = svc.Login(context.Background(), LoginRequest{Username: "admin", Password: "wrong123", ClientIP: "192.0.2.40"})
	_, err := svc.Login(context.Background(), LoginRequest{Username: "admin", Password: "admin123", ClientIP: "192.0.2.40"})
	if appErr, ok := apperror.From(err); !ok || appErr.HTTPStatus != 401 || appErr.Message != "invalid username or password" {
		t.Fatalf("expected enumeration-safe lock response, got %v", err)
	}
	if err := svc.UnlockLogin(context.Background(), "admin"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Login(context.Background(), LoginRequest{Username: "admin", Password: "admin123", ClientIP: "192.0.2.40"}); err != nil {
		t.Fatalf("expected login after administrator unlock, got %v", err)
	}
}
