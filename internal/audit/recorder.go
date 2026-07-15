package audit

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"
)

type Recorder struct {
	repo      Repository
	log       *slog.Logger
	queue     chan Event
	stop      chan struct{}
	wg        sync.WaitGroup
	closeOnce sync.Once
	dropped   atomic.Uint64
	enricher  EventEnricher
}

func NewRecorder(repo Repository, log *slog.Logger, queueSize int) *Recorder {
	return NewRecorderWithEnricher(repo, log, queueSize, nil)
}

func NewRecorderWithEnricher(repo Repository, log *slog.Logger, queueSize int, enricher EventEnricher) *Recorder {
	if queueSize < 1 {
		queueSize = 256
	}
	return &Recorder{repo: repo, log: log, queue: make(chan Event, queueSize), stop: make(chan struct{}), enricher: enricher}
}
func (r *Recorder) Init(context.Context) error {
	r.wg.Add(2)
	go r.runQueue()
	go r.runOutbox()
	return nil
}
func (r *Recorder) Emit(event Event) bool {
	select {
	case r.queue <- event:
		return true
	default:
		r.dropped.Add(1)
		return false
	}
}
func (r *Recorder) EmitCritical(ctx context.Context, event Event) error {
	if r.enricher != nil {
		event = r.enricher.Enrich(ctx, event)
	}
	return r.repo.Enqueue(ctx, event)
}
func (r *Recorder) Dropped() uint64 { return r.dropped.Load() }
func (r *Recorder) runQueue() {
	defer r.wg.Done()
	for {
		select {
		case event := <-r.queue:
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			if r.enricher != nil {
				event = r.enricher.Enrich(ctx, event)
			}
			err := r.repo.InsertEvent(ctx, event)
			cancel()
			if err != nil {
				r.log.Error("write audit event failed", "event_id", event.EventID, "error", err)
			}
		case <-r.stop:
			for {
				select {
				case event := <-r.queue:
					if r.enricher != nil {
						event = r.enricher.Enrich(context.Background(), event)
					}
					_ = r.repo.InsertEvent(context.Background(), event)
				default:
					return
				}
			}
		}
	}
}
func (r *Recorder) runOutbox() {
	defer r.wg.Done()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			r.relayBatch()
		case <-r.stop:
			r.relayBatch()
			return
		}
	}
}
func (r *Recorder) relayBatch() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	items, err := r.repo.Pending(ctx, 100)
	if err != nil {
		r.log.Error("load audit outbox failed", "error", err)
		return
	}
	for _, item := range items {
		event, err := DecodeOutbox(item)
		if err == nil {
			if r.enricher != nil {
				event = r.enricher.Enrich(ctx, event)
			}
			err = r.repo.InsertEvent(ctx, event)
		}
		if err != nil {
			_ = r.repo.MarkFailed(ctx, item.ID, err, time.Now().UTC().Add(time.Minute))
			continue
		}
		if err := r.repo.MarkPublished(ctx, item.ID); err != nil {
			r.log.Error("mark audit outbox published failed", "id", item.ID, "error", err)
		}
	}
}
func (r *Recorder) Destroy(ctx context.Context) error {
	r.closeOnce.Do(func() { close(r.stop) })
	done := make(chan struct{})
	go func() { r.wg.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("stop audit recorder: %w", ctx.Err())
	}
}
