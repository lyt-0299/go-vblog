package collector

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"
)

func TestEngineBoundsConcurrencyAndPreservesOrder(t *testing.T) {
	var running atomic.Int64
	var maximum atomic.Int64
	collector := CollectorFunc(func(ctx context.Context, target Target) (Observation, error) {
		current := running.Add(1)
		defer running.Add(-1)
		for {
			old := maximum.Load()
			if current <= old || maximum.CompareAndSwap(old, current) {
				break
			}
		}
		select {
		case <-ctx.Done():
			return Observation{}, ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
		return Observation{TargetID: target.ID}, nil
	})

	engine, err := NewEngine(collector, 2, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	targets := make([]Target, 6)
	for i := range targets {
		targets[i] = Target{ID: fmt.Sprintf("target-%d", i)}
	}
	observations, err := engine.CollectAll(context.Background(), targets)
	if err != nil {
		t.Fatal(err)
	}
	if maximum.Load() > 2 {
		t.Fatalf("maximum concurrency = %d", maximum.Load())
	}
	for i := range observations {
		if observations[i].TargetID != targets[i].ID {
			t.Fatalf("index %d target = %s", i, observations[i].TargetID)
		}
	}
}

func TestEngineCollectsOtherTargetsAfterOneFails(t *testing.T) {
	collector := CollectorFunc(func(_ context.Context, target Target) (Observation, error) {
		if target.ID == "bad" {
			return Observation{}, errors.New("endpoint unavailable")
		}
		return Observation{TargetID: target.ID}, nil
	})
	engine, _ := NewEngine(collector, 2, time.Second)
	observations, err := engine.CollectAll(context.Background(), []Target{{ID: "good"}, {ID: "bad"}})
	if observations[0].TargetID != "good" {
		t.Fatalf("successful target was lost: %#v", observations)
	}
	var batchErr *BatchError
	if !errors.As(err, &batchErr) || len(batchErr.Errors) != 1 {
		t.Fatalf("error = %#v", err)
	}
}
