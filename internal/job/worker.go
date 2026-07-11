package job

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"
)

type WorkerPool struct {
	repo     Repository
	registry *Registry
	log      *slog.Logger
	owner    string
	workers  int
	stop     context.CancelFunc
	wg       sync.WaitGroup
}

func NewWorkerPool(repo Repository, registry *Registry, log *slog.Logger, owner string, workers int) *WorkerPool {
	if workers < 1 {
		workers = 2
	}
	return &WorkerPool{repo: repo, registry: registry, log: log, owner: owner, workers: workers}
}
func (p *WorkerPool) Init(ctx context.Context) error {
	workerCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	p.stop = cancel
	for i := 0; i < p.workers; i++ {
		p.wg.Add(1)
		go p.run(workerCtx)
	}
	return nil
}
func (p *WorkerPool) run(ctx context.Context) {
	defer p.wg.Done()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run, err := p.repo.Claim(ctx, p.owner, 30*time.Second)
			if errors.Is(err, ErrNoPendingRun) {
				continue
			}
			if err != nil {
				p.log.Error("claim job failed", "error", err)
				continue
			}
			p.execute(ctx, run)
		}
	}
}
func (p *WorkerPool) execute(parent context.Context, run Run) {
	executor, ok := p.registry.Get(run.Executor)
	if !ok {
		_ = p.repo.Complete(parent, run.ID, p.owner, run.FencingToken, StatusFailed, nil, "executor not registered")
		return
	}
	timeout := time.Duration(run.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	// 每个 Run 独立维护日志序号，前端可使用 after_seq 增量拉取。
	var logSeq atomic.Uint64
	writer := &runLogWriter{repo: p.repo, runID: run.ID, seq: &logSeq}
	go p.watchCancel(ctx, cancel, run.ID)
	result, err := executor.Execute(ctx, json.RawMessage(run.Params), writer)
	status := StatusSuccess
	failure := ""
	if err != nil {
		status = StatusFailed
		failure = err.Error()
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		status = StatusTimeout
		failure = ctx.Err().Error()
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		status = StatusCanceled
		failure = ctx.Err().Error()
	}
	if completeErr := p.repo.Complete(context.WithoutCancel(parent), run.ID, p.owner, run.FencingToken, status, result, failure); completeErr != nil {
		p.log.Error("complete job failed", "run_id", run.ID, "error", completeErr)
	}
}

func (p *WorkerPool) watchCancel(ctx context.Context, cancel context.CancelFunc, runID uint) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run, err := p.repo.GetRun(ctx, runID)
			if err == nil && run.CancelRequested {
				cancel()
				return
			}
		}
	}
}
func (p *WorkerPool) Destroy(ctx context.Context) error {
	if p.stop != nil {
		p.stop()
	}
	done := make(chan struct{})
	go func() { p.wg.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("stop workers: %w", ctx.Err())
	}
}

type runLogWriter struct {
	repo  Repository
	runID uint
	seq   *atomic.Uint64
}

func (w *runLogWriter) Write(ctx context.Context, level, message string) error {
	return w.repo.AppendLog(ctx, Log{RunID: w.runID, Seq: w.seq.Add(1), Level: level, Message: message, CreatedAt: time.Now().UTC()})
}
