package job

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestPriorityQueueStableUpdateAndCancel(t *testing.T) {
	q := NewPriorityQueue(0)
	for _, item := range []struct {
		id       string
		priority int
	}{{"first", 10}, {"second", 10}, {"later-high", 1}} {
		if err := q.Put(item.id, nil, item.priority); err != nil {
			t.Fatal(err)
		}
	}
	if err := q.UpdatePriority("later-high", 20); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Cancel("second"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"later-high", "first"} {
		got, err := q.Take(context.Background())
		if err != nil || got.ID != want {
			t.Fatalf("got=%q want=%q err=%v", got.ID, want, err)
		}
	}
}

func TestPriorityQueueWaitWakeCancelAndClose(t *testing.T) {
	q := NewPriorityQueue(0)
	result := make(chan PriorityItem, 1)
	go func() {
		item, _ := q.Take(context.Background())
		result <- item
	}()
	if err := q.Put("wake-worker", nil, 1); err != nil {
		t.Fatal(err)
	}
	select {
	case item := <-result:
		if item.ID != "wake-worker" {
			t.Fatalf("item=%+v", item)
		}
	case <-time.After(time.Second):
		t.Fatal("waiting worker was not awakened")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := q.Take(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel err=%v", err)
	}

	waiterDone := make(chan error, 1)
	go func() { _, err := q.Take(context.Background()); waiterDone <- err }()
	q.Close()
	if err := <-waiterDone; !errors.Is(err, ErrPriorityQueueClosed) {
		t.Fatalf("close err=%v", err)
	}
}

func TestPriorityQueueAgingPreventsStarvation(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	q := newPriorityQueue(time.Second, func() time.Time { return now })
	if err := q.Put("old-low", nil, 1); err != nil {
		t.Fatal(err)
	}
	now = now.Add(10 * time.Second)
	if err := q.Put("new-high", nil, 5); err != nil {
		t.Fatal(err)
	}
	item, err := q.Take(context.Background())
	if err != nil || item.ID != "old-low" {
		t.Fatalf("item=%+v err=%v", item, err)
	}
}

func TestPriorityQueueConcurrentProducersAndWorkers(t *testing.T) {
	q := NewPriorityQueue(0)
	const count = 200
	var producers sync.WaitGroup
	for i := 0; i < count; i++ {
		producers.Add(1)
		go func(i int) {
			defer producers.Done()
			if err := q.Put(fmt.Sprintf("job-%03d", i), i, i%5); err != nil {
				t.Errorf("put: %v", err)
			}
		}(i)
	}
	producers.Wait()

	seen := make(map[string]struct{}, count)
	var mu sync.Mutex
	var workers sync.WaitGroup
	for i := 0; i < 4; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for {
				item, err := q.Take(context.Background())
				if errors.Is(err, ErrPriorityQueueClosed) {
					return
				}
				if err != nil {
					t.Errorf("take: %v", err)
					return
				}
				mu.Lock()
				if _, exists := seen[item.ID]; exists {
					t.Errorf("duplicate %s", item.ID)
				}
				seen[item.ID] = struct{}{}
				if len(seen) == count {
					q.Close()
				}
				mu.Unlock()
			}
		}()
	}
	workers.Wait()
	if len(seen) != count {
		t.Fatalf("seen=%d want=%d", len(seen), count)
	}
}

func BenchmarkPriorityQueuePutTake(b *testing.B) {
	q := NewPriorityQueue(0)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		id := fmt.Sprintf("job-%d", i)
		if err := q.Put(id, i, i%10); err != nil {
			b.Fatal(err)
		}
		if _, err := q.Take(context.Background()); err != nil {
			b.Fatal(err)
		}
	}
}
