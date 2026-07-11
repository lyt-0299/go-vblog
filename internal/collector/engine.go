package collector

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type Engine struct {
	collector     Collector
	workers       int
	targetTimeout time.Duration
}

func NewEngine(collector Collector, workers int, targetTimeout time.Duration) (*Engine, error) {
	if collector == nil {
		return nil, fmt.Errorf("collector is required")
	}
	if workers < 1 {
		return nil, fmt.Errorf("workers must be positive")
	}
	if targetTimeout <= 0 {
		return nil, fmt.Errorf("target timeout must be positive")
	}
	return &Engine{collector: collector, workers: workers, targetTimeout: targetTimeout}, nil
}

type indexedTarget struct {
	index  int
	target Target
}

// CollectAll 用固定 worker 数限制并发；单个目标失败不会取消其他目标。
func (e *Engine) CollectAll(ctx context.Context, targets []Target) ([]Observation, error) {
	if len(targets) == 0 {
		return []Observation{}, nil
	}

	jobs := make(chan indexedTarget)
	results := make(chan Result[Observation], e.workers)

	var workers sync.WaitGroup
	for i := 0; i < e.workers; i++ {
		workers.Add(1)
		go e.runWorker(ctx, jobs, results, &workers)
	}

	// feeder 是 jobs 的唯一发送者，所以也由它负责关闭 jobs。
	go func() {
		defer close(jobs)
		for index, target := range targets {
			select {
			case <-ctx.Done():
				return
			case jobs <- indexedTarget{index: index, target: target}:
			}
		}
	}()

	// 所有 worker 退出后关闭 results；接收方因此可以安全 range 到结束。
	go func() {
		workers.Wait()
		close(results)
	}()

	observations := make([]Observation, len(targets))
	completed := 0
	batchErr := &BatchError{}
	for result := range results {
		completed++
		if result.Err != nil {
			batchErr.Add(result.Err)
			continue
		}
		observations[result.Index] = result.Value
	}

	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("collect batch canceled after %d/%d targets: %w", completed, len(targets), err)
	}
	return observations, batchErr.ErrOrNil()
}

func (e *Engine) runWorker(ctx context.Context, jobs <-chan indexedTarget, results chan<- Result[Observation], wg *sync.WaitGroup) {
	defer wg.Done()
	for {
		select {
		case <-ctx.Done():
			return
		case job, ok := <-jobs:
			if !ok {
				return
			}
			targetCtx, cancel := context.WithTimeout(ctx, e.targetTimeout)
			observation, err := e.collector.Collect(targetCtx, job.target)
			cancel()
			if err != nil {
				err = TargetError{TargetID: job.target.ID, Err: err}
			}

			select {
			case <-ctx.Done():
				return
			case results <- Result[Observation]{Index: job.index, Value: observation, Err: err}:
			}
		}
	}
}
