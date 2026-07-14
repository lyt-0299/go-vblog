package observability

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"gorm.io/gorm"

	"vblog-stage1-book-api/internal/release"
)

type ReleaseStateSource interface {
	CountReleaseStates(context.Context) (map[string]int64, error)
}

type gormReleaseStateSource struct {
	db *gorm.DB
}

func (s *gormReleaseStateSource) CountReleaseStates(ctx context.Context) (map[string]int64, error) {
	var rows []struct {
		Status string
		Count  int64
	}
	if err := s.db.WithContext(ctx).
		Model(&release.Release{}).
		Select("status, COUNT(*) AS count").
		Group("status").
		Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("count releases by status: %w", err)
	}
	counts := make(map[string]int64, len(rows))
	for _, row := range rows {
		counts[row.Status] = row.Count
	}
	return counts, nil
}

type Refresher struct {
	source   ReleaseStateSource
	metrics  *Metrics
	log      *slog.Logger
	interval time.Duration
	timeout  time.Duration

	mu     sync.Mutex
	cancel context.CancelFunc
	closed bool
	wg     sync.WaitGroup
}

func NewRefresher(db *gorm.DB, metrics *Metrics, log *slog.Logger) *Refresher {
	return newRefresher(&gormReleaseStateSource{db: db}, metrics, log, 15*time.Second, 2*time.Second)
}

func newRefresher(
	source ReleaseStateSource,
	metrics *Metrics,
	log *slog.Logger,
	interval time.Duration,
	timeout time.Duration,
) *Refresher {
	if log == nil {
		log = slog.Default()
	}
	return &Refresher{
		source: source, metrics: metrics, log: log,
		interval: interval, timeout: timeout,
	}
}

func (r *Refresher) Init(ctx context.Context) error {
	if ctx == nil {
		return errors.New("metrics refresher context is required")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return errors.New("metrics refresher is closed")
	}
	if r.cancel != nil {
		return nil
	}
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	r.cancel = cancel
	r.wg.Add(1)
	go r.run(runCtx)
	return nil
}

func (r *Refresher) run(ctx context.Context) {
	defer r.wg.Done()
	r.attempt(ctx)

	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.attempt(ctx)
		}
	}
}

func (r *Refresher) attempt(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, r.timeout)
	defer cancel()

	counts, err := r.source.CountReleaseStates(ctx)
	if err != nil {
		r.metrics.RefreshErrors.Inc()
		r.log.Error("refresh release metrics failed", "error", err)
		return
	}
	r.metrics.SetReleaseStates(counts)
	r.metrics.RefreshSuccess.SetToCurrentTime()
}

func (r *Refresher) Destroy(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	r.mu.Lock()
	r.closed = true
	cancel := r.cancel
	r.cancel = nil
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}

	done := make(chan struct{})
	go func() {
		r.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("stop metrics refresher: %w", ctx.Err())
	}
}
