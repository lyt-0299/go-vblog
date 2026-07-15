package job

import (
	"container/heap"
	"context"
	"errors"
	"sync"
	"time"
)

var (
	ErrPriorityQueueClosed  = errors.New("priority queue is closed")
	ErrPriorityItemExists   = errors.New("priority item already exists")
	ErrPriorityItemNotFound = errors.New("priority item not found")
)

// PriorityItem is the value transferred from a producer to a worker.
// A larger Priority runs first; Sequence keeps FIFO order for equal priorities.
type PriorityItem struct {
	ID       string
	Payload  any
	Priority int
	Sequence uint64
}

type queuedPriorityItem struct {
	PriorityItem
	enqueuedAt time.Time
	index      int
}

type priorityHeap struct {
	items         []*queuedPriorityItem
	now           func() time.Time
	agingInterval time.Duration
}

func (h priorityHeap) Len() int { return len(h.items) }
func (h priorityHeap) Less(i, j int) bool {
	left, right := h.items[i], h.items[j]
	leftPriority := left.Priority + h.age(left)
	rightPriority := right.Priority + h.age(right)
	if leftPriority == rightPriority {
		return left.Sequence < right.Sequence
	}
	return leftPriority > rightPriority
}
func (h priorityHeap) Swap(i, j int) {
	h.items[i], h.items[j] = h.items[j], h.items[i]
	h.items[i].index, h.items[j].index = i, j
}
func (h *priorityHeap) Push(value any) {
	item := value.(*queuedPriorityItem)
	item.index = len(h.items)
	h.items = append(h.items, item)
}
func (h *priorityHeap) Pop() any {
	last := len(h.items) - 1
	item := h.items[last]
	h.items[last] = nil
	h.items = h.items[:last]
	item.index = -1
	return item
}
func (h priorityHeap) age(item *queuedPriorityItem) int {
	if h.agingInterval <= 0 {
		return 0
	}
	waited := h.now().Sub(item.enqueuedAt)
	if waited <= 0 {
		return 0
	}
	return int(waited / h.agingInterval)
}

// PriorityQueue owns the heap, item index and wake-up channel behind one mutex.
// Workers call Take; producers call Put, UpdatePriority or Cancel.
type PriorityQueue struct {
	mu       sync.Mutex
	heap     priorityHeap
	byID     map[string]*queuedPriorityItem
	notify   chan struct{}
	closed   bool
	sequence uint64
}

func NewPriorityQueue(agingInterval time.Duration) *PriorityQueue {
	return newPriorityQueue(agingInterval, time.Now)
}

func newPriorityQueue(agingInterval time.Duration, now func() time.Time) *PriorityQueue {
	if now == nil {
		now = time.Now
	}
	q := &PriorityQueue{
		byID:   make(map[string]*queuedPriorityItem),
		notify: make(chan struct{}),
	}
	q.heap.now = now
	q.heap.agingInterval = agingInterval
	heap.Init(&q.heap)
	return q
}

func (q *PriorityQueue) Put(id string, payload any, priority int) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return ErrPriorityQueueClosed
	}
	if id == "" {
		return errors.New("priority item id is required")
	}
	if _, exists := q.byID[id]; exists {
		return ErrPriorityItemExists
	}
	q.sequence++
	item := &queuedPriorityItem{
		PriorityItem: PriorityItem{ID: id, Payload: payload, Priority: priority, Sequence: q.sequence},
		enqueuedAt:   q.heap.now(),
	}
	heap.Push(&q.heap, item)
	q.byID[id] = item
	q.signalLocked()
	return nil
}

func (q *PriorityQueue) UpdatePriority(id string, priority int) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	item, exists := q.byID[id]
	if !exists {
		return ErrPriorityItemNotFound
	}
	item.Priority = priority
	heap.Fix(&q.heap, item.index)
	q.signalLocked()
	return nil
}

func (q *PriorityQueue) Cancel(id string) (PriorityItem, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	item, exists := q.byID[id]
	if !exists {
		return PriorityItem{}, ErrPriorityItemNotFound
	}
	removed := heap.Remove(&q.heap, item.index).(*queuedPriorityItem)
	delete(q.byID, id)
	q.signalLocked()
	return removed.PriorityItem, nil
}

// Take waits without polling. Put/Update/Cancel/Close replace and close notify,
// so every waiter rechecks state; ctx owns cancellation for this individual wait.
func (q *PriorityQueue) Take(ctx context.Context) (PriorityItem, error) {
	for {
		q.mu.Lock()
		if q.heap.Len() > 0 {
			// Aging changes effective priorities over time, so rebuild before choosing.
			heap.Init(&q.heap)
			item := heap.Pop(&q.heap).(*queuedPriorityItem)
			delete(q.byID, item.ID)
			q.mu.Unlock()
			return item.PriorityItem, nil
		}
		if q.closed {
			q.mu.Unlock()
			return PriorityItem{}, ErrPriorityQueueClosed
		}
		notify := q.notify
		q.mu.Unlock()

		select {
		case <-ctx.Done():
			return PriorityItem{}, ctx.Err()
		case <-notify:
		}
	}
}

func (q *PriorityQueue) Close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return
	}
	q.closed = true
	q.signalLocked()
}

func (q *PriorityQueue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.heap.Len()
}

func (q *PriorityQueue) signalLocked() {
	close(q.notify)
	q.notify = make(chan struct{})
}
