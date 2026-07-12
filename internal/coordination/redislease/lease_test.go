package redislease

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestLeaseOwnershipAndFencing(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	ctx := context.Background()

	first, err := Acquire(ctx, client, "job:scheduler", 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Acquire(ctx, client, "job:scheduler", 10*time.Second); !errors.Is(err, ErrNotAcquired) {
		t.Fatalf("second acquire error = %v", err)
	}
	if err := first.Renew(ctx); err != nil {
		t.Fatal(err)
	}
	if err := first.Release(ctx); err != nil {
		t.Fatal(err)
	}

	second, err := Acquire(ctx, client, "job:scheduler", 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if second.FencingToken() <= first.FencingToken() {
		t.Fatalf("tokens first=%d second=%d", first.FencingToken(), second.FencingToken())
	}
	if err := first.Release(ctx); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("old owner release error = %v", err)
	}
}

func TestExpiredLeaseCannotRenew(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	lease, err := Acquire(context.Background(), client, "job:scheduler", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	server.FastForward(2 * time.Second)
	if err := lease.Renew(context.Background()); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("renew error = %v", err)
	}
}
