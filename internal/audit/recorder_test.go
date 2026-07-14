package audit

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"
)

func TestRecorderRejectsWhenQueueIsFull(t *testing.T) {
	recorder := NewRecorder(newRecorderRepository(), discardLogger(), 1)
	if !recorder.Emit(Event{EventID: "event-1"}) {
		t.Fatal("expected first event to enter queue")
	}
	if recorder.Emit(Event{EventID: "event-2"}) {
		t.Fatal("expected second event to be rejected when queue is full")
	}
	if recorder.Dropped() != 1 {
		t.Fatalf("expected dropped=1, got %d", recorder.Dropped())
	}
}

func TestRecorderDestroyDrainsQueueAndRejectsLaterEvents(t *testing.T) {
	repo := newRecorderRepository()
	recorder := NewRecorder(repo, discardLogger(), 4)
	if !recorder.Emit(Event{EventID: "event-1"}) || !recorder.Emit(Event{EventID: "event-2"}) {
		t.Fatal("expected events to enter queue before recorder starts")
	}
	if err := recorder.Init(context.Background()); err != nil {
		t.Fatalf("init recorder: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := recorder.Destroy(ctx); err != nil {
		t.Fatalf("destroy recorder: %v", err)
	}
	if err := recorder.Destroy(ctx); err != nil {
		t.Fatalf("second destroy recorder: %v", err)
	}
	if got := repo.eventCount(); got != 2 {
		t.Fatalf("expected 2 persisted events after drain, got %d", got)
	}
	if recorder.Emit(Event{EventID: "event-3"}) {
		t.Fatal("expected event after Destroy to be rejected")
	}
	if recorder.Dropped() != 1 {
		t.Fatalf("expected post-close rejection to increment dropped, got %d", recorder.Dropped())
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type recorderRepository struct {
	mu     sync.Mutex
	events []Event
}

func newRecorderRepository() *recorderRepository { return &recorderRepository{} }

func (r *recorderRepository) InsertEvent(_ context.Context, event Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, event)
	return nil
}

func (r *recorderRepository) eventCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.events)
}

func (r *recorderRepository) Enqueue(context.Context, Event) error { return nil }
func (r *recorderRepository) Pending(context.Context, int) ([]Outbox, error) {
	return nil, nil
}
func (r *recorderRepository) MarkPublished(context.Context, uint) error { return nil }
func (r *recorderRepository) MarkFailed(context.Context, uint, error, time.Time) error {
	return nil
}
func (r *recorderRepository) List(context.Context, Filter) ([]Event, int64, error) {
	return nil, 0, nil
}
