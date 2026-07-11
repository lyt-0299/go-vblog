package collector

import (
	"context"
	"errors"
	"fmt"
	"time"
)

type Target struct {
	ID  string
	URL string
}

type Observation struct {
	TargetID   string        `json:"target_id"`
	State      string        `json:"state"`
	Value      float64       `json:"value"`
	Latency    time.Duration `json:"latency"`
	CapturedAt time.Time     `json:"captured_at"`
}

// Collector 由使用方定义，只暴露批量引擎真正需要的单目标采集能力。
type Collector interface {
	Collect(context.Context, Target) (Observation, error)
}

type CollectorFunc func(context.Context, Target) (Observation, error)

func (f CollectorFunc) Collect(ctx context.Context, target Target) (Observation, error) {
	return f(ctx, target)
}

// Result 用泛型统一 worker 的输出信封，Index 用于恢复输入顺序。
type Result[T any] struct {
	Index int
	Value T
	Err   error
}

type TargetError struct {
	TargetID string
	Err      error
}

func (e TargetError) Error() string { return fmt.Sprintf("collect target %s: %v", e.TargetID, e.Err) }
func (e TargetError) Unwrap() error { return e.Err }

type BatchError struct{ Errors []error }

func (e *BatchError) Error() string   { return fmt.Sprintf("%d target(s) failed", len(e.Errors)) }
func (e *BatchError) Unwrap() []error { return e.Errors }

func (e *BatchError) Add(err error) {
	if err != nil {
		e.Errors = append(e.Errors, err)
	}
}

func (e *BatchError) ErrOrNil() error {
	if len(e.Errors) == 0 {
		return nil
	}
	return e
}

func IsTimeout(err error) bool {
	return errors.Is(err, context.DeadlineExceeded)
}
