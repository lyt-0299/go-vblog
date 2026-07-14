package observability

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"

	"vblog-stage1-book-api/internal/release"
)

type fakeReleaseStateSource struct {
	mu      sync.Mutex
	results []map[string]int64
	errors  []error
	calls   int
}

func (f *fakeReleaseStateSource) CountReleaseStates(context.Context) (map[string]int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	index := f.calls
	f.calls++
	if index < len(f.errors) && f.errors[index] != nil {
		return nil, f.errors[index]
	}
	if index < len(f.results) {
		return f.results[index], nil
	}
	return map[string]int64{}, nil
}

func TestRefresherKeepsLastSuccessfulValuesAfterFailure(t *testing.T) {
	metrics, err := New("vblog", "test", func() uint64 { return 0 })
	if err != nil {
		t.Fatal(err)
	}
	source := &fakeReleaseStateSource{
		results: []map[string]int64{{
			release.StatusPendingApproval: 3,
			release.StatusApproved:        1,
		}},
		errors: []error{nil, errors.New("database unavailable")},
	}
	refresher := newRefresher(
		source,
		metrics,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		time.Hour,
		time.Second,
	)

	refresher.attempt(context.Background())
	firstSuccess := testutil.ToFloat64(metrics.RefreshSuccess)
	refresher.attempt(context.Background())

	if got := testutil.ToFloat64(
		metrics.ReleaseRecords.WithLabelValues(release.StatusPendingApproval),
	); got != 3 {
		t.Fatalf("pending gauge=%v", got)
	}
	if got := testutil.ToFloat64(metrics.RefreshErrors); got != 1 {
		t.Fatalf("refresh errors=%v", got)
	}
	if got := testutil.ToFloat64(metrics.RefreshSuccess); got != firstSuccess {
		t.Fatalf("last success changed after failure: before=%v after=%v", firstSuccess, got)
	}
}

type blockingReleaseStateSource struct{}

func (blockingReleaseStateSource) CountReleaseStates(ctx context.Context) (map[string]int64, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestRefresherAttemptHasIndependentTimeout(t *testing.T) {
	metrics, err := New("vblog", "test", func() uint64 { return 0 })
	if err != nil {
		t.Fatal(err)
	}
	refresher := newRefresher(
		blockingReleaseStateSource{},
		metrics,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		time.Hour,
		10*time.Millisecond,
	)
	startedAt := time.Now()
	refresher.attempt(context.Background())
	if elapsed := time.Since(startedAt); elapsed > time.Second {
		t.Fatalf("attempt ignored timeout: %s", elapsed)
	}
	if got := testutil.ToFloat64(metrics.RefreshErrors); got != 1 {
		t.Fatalf("refresh errors=%v", got)
	}
}

func TestRefresherStopsItsGoroutine(t *testing.T) {
	metrics, err := New("vblog", "test", func() uint64 { return 0 })
	if err != nil {
		t.Fatal(err)
	}
	refresher := newRefresher(
		&fakeReleaseStateSource{},
		metrics,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		time.Hour,
		time.Second,
	)
	if err := refresher.Init(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := refresher.Destroy(ctx); err != nil {
		t.Fatal(err)
	}
}
