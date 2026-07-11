package job

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// RunSource 抽象数据库轮询、etcd Watch 或消息流。
// List 用于启动全量同步，Watch 只传“哪个 Run 可能变化了”。
type RunSource interface {
	List(context.Context) ([]uint, error)
	Watch(context.Context) (<-chan uint, <-chan error)
}

type RunReconciler interface {
	Reconcile(context.Context, uint) error
}

type Controller struct {
	source     RunSource
	reconciler RunReconciler
	queue      chan uint
	mu         sync.Mutex
	pending    map[uint]struct{}
}

func NewController(source RunSource, reconciler RunReconciler, queueSize int) *Controller {
	if queueSize < 1 {
		queueSize = 256
	}
	return &Controller{source: source, reconciler: reconciler, queue: make(chan uint, queueSize), pending: map[uint]struct{}{}}
}

func (c *Controller) Enqueue(id uint) bool {
	if id == 0 {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.pending[id]; exists {
		return false
	}
	select {
	case c.queue <- id:
		c.pending[id] = struct{}{}
		return true
	default:
		return false
	}
}

func (c *Controller) Run(ctx context.Context, workers int) error {
	ids, err := c.source.List(ctx)
	if err != nil {
		return fmt.Errorf("initial list runs: %w", err)
	}
	for _, id := range ids {
		c.Enqueue(id)
	}
	if workers < 1 {
		workers = 1
	}
	for i := 0; i < workers; i++ {
		go c.runWorker(ctx)
	}
	events, watchErrors := c.source.Watch(ctx)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case id, ok := <-events:
			if !ok {
				return fmt.Errorf("run watch closed")
			}
			c.Enqueue(id)
		case err, ok := <-watchErrors:
			if ok && err != nil {
				return fmt.Errorf("watch runs: %w", err)
			}
		}
	}
}

func (c *Controller) runWorker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case id := <-c.queue:
			err := c.reconciler.Reconcile(ctx, id)
			c.mu.Lock()
			delete(c.pending, id)
			c.mu.Unlock()
			if err != nil {
				// 有界延迟后重新入队，避免错误对象形成无间隔热循环。
				timer := time.NewTimer(time.Second)
				select {
				case <-ctx.Done():
					timer.Stop()
					return
				case <-timer.C:
					c.Enqueue(id)
				}
			}
		}
	}
}
