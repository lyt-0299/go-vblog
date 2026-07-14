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
	repo      RecorderRepository
	log       *slog.Logger
	queue     chan Event
	stop      chan struct{}
	emitMu    sync.RWMutex
	closed    bool
	wg        sync.WaitGroup
	closeOnce sync.Once
	dropped   atomic.Uint64
}

func NewRecorder(repo RecorderRepository, log *slog.Logger, queueSize int) *Recorder {
	if queueSize < 1 {
		queueSize = 256
	}
	return &Recorder{repo: repo, log: log, queue: make(chan Event, queueSize), stop: make(chan struct{})}
}
func (r *Recorder) Init(context.Context) error {
	r.wg.Add(2)
	go r.runQueue()
	go r.runOutbox()
	return nil
}
func (r *Recorder) Emit(event Event) bool {
	event = prepare(event)
	// Emit 持有读锁直到本次非阻塞发送结束；Destroy 取得写锁后，后续事件不能再进入队列。
	r.emitMu.RLock()
	defer r.emitMu.RUnlock()
	if r.closed {
		r.dropped.Add(1)
		return false
	}
	select {
	case r.queue <- event:
		return true
	default:
		r.dropped.Add(1)
		return false
	}
}
func (r *Recorder) EmitCritical(ctx context.Context, event Event) error {
	return r.repo.Enqueue(ctx, prepare(event))
}

func prepare(event Event) Event {
	event.Payload = SanitizeJSON(event.Payload)
	return event
}
func (r *Recorder) Dropped() uint64 { return r.dropped.Load() }
func (r *Recorder) runQueue() {
	defer r.wg.Done()
	for {
		select {
		case event := <-r.queue:
			r.persist(event)
		case <-r.stop:
			for {
				select {
				case event := <-r.queue:
					r.persist(event)
				default:
					return
				}
			}
		}
	}
}

func (r *Recorder) persist(event Event) {
	// 每条落库都有独立预算；关闭排空也不能因为数据库永久阻塞而卡死整个进程。
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := r.repo.InsertEvent(ctx, event); err != nil {
		r.log.Error("write audit event failed", "event_id", event.EventID, "error", err)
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
			err = r.repo.InsertEvent(ctx, event)
		}
		if err != nil {
			// 批次 Context 可能已在解码/写入阶段耗尽；状态推进使用独立短预算，
			// 否则同一到期记录会每秒被重新取出且没有任何失败证据。
			markCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			markErr := r.repo.MarkFailed(markCtx, item.ID, err, time.Now().UTC().Add(time.Minute))
			cancel()
			if markErr != nil {
				r.log.Error("mark audit outbox failed", "id", item.ID, "error", markErr)
			}
			continue
		}
		if err := r.repo.MarkPublished(ctx, item.ID); err != nil {
			r.log.Error("mark audit outbox published failed", "id", item.ID, "error", err)
		}
	}
}
func (r *Recorder) Destroy(ctx context.Context) error {
	r.closeOnce.Do(func() {
		// 写锁会等待正在 Emit 的发送结束；closed=true 后不再接受新事件，再通知 worker 排空。
		r.emitMu.Lock()
		r.closed = true
		close(r.stop)
		r.emitMu.Unlock()
	})
	done := make(chan struct{})
	go func() { r.wg.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("stop audit recorder: %w", ctx.Err())
	}
}
