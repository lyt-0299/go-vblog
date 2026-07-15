package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

var (
	ErrLoginTemporarilyLocked = errors.New("login temporarily locked")
	ErrLoginRateLimited       = errors.New("login rate limited")
)

type LoginGuardConfig struct {
	Window       time.Duration
	LockDuration time.Duration
	MaxUser      int
	MaxIP        int
	MaxPair      int
}

func DefaultLoginGuardConfig() LoginGuardConfig {
	return LoginGuardConfig{Window: 5 * time.Minute, LockDuration: 10 * time.Minute, MaxUser: 5, MaxIP: 30, MaxPair: 5}
}

// LoginFailureStore is the Service boundary. Production can use Redis with
// atomic counters and TTL; tests and the single-process lesson use memory.
type LoginFailureStore interface {
	Check(context.Context, string, string, time.Time) error
	RecordFailure(context.Context, string, string, time.Time) error
	RecordSuccess(context.Context, string, string, time.Time) error
	Unlock(context.Context, string) error
}

type failureWindow struct {
	count   int
	resetAt time.Time
}

type MemoryLoginFailureStore struct {
	mu          sync.Mutex
	config      LoginGuardConfig
	windows     map[string]failureWindow
	lockedUntil map[string]time.Time
}

func NewMemoryLoginFailureStore(config LoginGuardConfig) (*MemoryLoginFailureStore, error) {
	if config.Window <= 0 || config.LockDuration <= 0 || config.MaxUser <= 0 || config.MaxIP <= 0 || config.MaxPair <= 0 {
		return nil, errors.New("positive login window, lock duration and limits are required")
	}
	return &MemoryLoginFailureStore{config: config, windows: make(map[string]failureWindow), lockedUntil: make(map[string]time.Time)}, nil
}

func (s *MemoryLoginFailureStore) Check(ctx context.Context, username, clientIP string, now time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	username, clientIP = normalizeLoginDimension(username, clientIP)
	s.mu.Lock()
	defer s.mu.Unlock()
	if until := s.lockedUntil[username]; until.After(now) {
		return fmt.Errorf("%w until %s", ErrLoginTemporarilyLocked, until.Format(time.RFC3339))
	}
	delete(s.lockedUntil, username)
	if s.activeCount("ip:"+clientIP, now) >= s.config.MaxIP || s.activeCount("pair:"+username+"\x00"+clientIP, now) >= s.config.MaxPair {
		return ErrLoginRateLimited
	}
	return nil
}

func (s *MemoryLoginFailureStore) RecordFailure(ctx context.Context, username, clientIP string, now time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	username, clientIP = normalizeLoginDimension(username, clientIP)
	s.mu.Lock()
	defer s.mu.Unlock()
	userCount := s.increment("user:"+username, now)
	s.increment("ip:"+clientIP, now)
	s.increment("pair:"+username+"\x00"+clientIP, now)
	if userCount >= s.config.MaxUser {
		s.lockedUntil[username] = now.Add(s.config.LockDuration)
	}
	return nil
}

func (s *MemoryLoginFailureStore) RecordSuccess(ctx context.Context, username, clientIP string, _ time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	username, clientIP = normalizeLoginDimension(username, clientIP)
	s.mu.Lock()
	delete(s.windows, "user:"+username)
	delete(s.windows, "pair:"+username+"\x00"+clientIP)
	delete(s.lockedUntil, username)
	s.mu.Unlock()
	return nil
}

func (s *MemoryLoginFailureStore) Unlock(ctx context.Context, username string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	username = strings.ToLower(strings.TrimSpace(username))
	if username == "" {
		return errors.New("username is required")
	}
	s.mu.Lock()
	delete(s.windows, "user:"+username)
	delete(s.lockedUntil, username)
	for key := range s.windows {
		if strings.HasPrefix(key, "pair:"+username+"\x00") {
			delete(s.windows, key)
		}
	}
	s.mu.Unlock()
	return nil
}

func (s *MemoryLoginFailureStore) activeCount(key string, now time.Time) int {
	window := s.windows[key]
	if !window.resetAt.After(now) {
		delete(s.windows, key)
		return 0
	}
	return window.count
}

func (s *MemoryLoginFailureStore) increment(key string, now time.Time) int {
	window := s.windows[key]
	if !window.resetAt.After(now) {
		window = failureWindow{resetAt: now.Add(s.config.Window)}
	}
	window.count++
	s.windows[key] = window
	return window.count
}

func normalizeLoginDimension(username, clientIP string) (string, string) {
	username = strings.ToLower(strings.TrimSpace(username))
	clientIP = strings.TrimSpace(clientIP)
	if clientIP == "" {
		clientIP = "unknown"
	}
	return username, clientIP
}
