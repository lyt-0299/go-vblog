package observability

import (
	"context"
	"fmt"
	"gorm.io/gorm"
	"log/slog"
	"sync"
	"time"
)

type Refresher struct {
	db      *gorm.DB
	metrics *Metrics
	dropped func() uint64
	log     *slog.Logger
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

func NewRefresher(db *gorm.DB, metrics *Metrics, dropped func() uint64, log *slog.Logger) *Refresher {
	return &Refresher{db: db, metrics: metrics, dropped: dropped, log: log}
}
func (r *Refresher) Init(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	r.cancel = cancel
	r.wg.Add(1)
	go r.run(runCtx)
	return nil
}
func (r *Refresher) run(ctx context.Context) {
	defer r.wg.Done()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := r.refresh(ctx); err != nil {
				r.metrics.RefreshErrors.Inc()
				r.log.Error("refresh business metrics failed", "error", err)
			}
		}
	}
}
func (r *Refresher) refresh(ctx context.Context) error {
	var jobs, releases int64
	if err := r.db.WithContext(ctx).Table("runs").Where("status = ?", "running").Count(&jobs).Error; err != nil {
		return err
	}
	if err := r.db.WithContext(ctx).Table("releases").Where("status IN ?", []string{"deploying", "rolling_back"}).Count(&releases).Error; err != nil {
		return err
	}
	r.metrics.RunningJobs.Set(float64(jobs))
	r.metrics.RunningReleases.Set(float64(releases))
	r.metrics.AuditDropped.Set(float64(r.dropped()))
	r.metrics.RefreshSuccess.SetToCurrentTime()
	return nil
}
func (r *Refresher) Destroy(ctx context.Context) error {
	if r.cancel != nil {
		r.cancel()
	}
	done := make(chan struct{})
	go func() { r.wg.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("stop metrics refresher: %w", ctx.Err())
	}
}
