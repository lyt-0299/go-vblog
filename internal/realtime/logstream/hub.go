package logstream

import (
	"sync"
	"time"
)

type Entry struct {
	RunID     uint      `json:"run_id"`
	Sequence  uint64    `json:"sequence"`
	Level     string    `json:"level"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
}

type Hub struct {
	mu          sync.Mutex
	next        uint64
	history     []Entry
	historySize int
	subscribers map[uint64]chan Entry
	nextSubID   uint64
}

func NewHub(historySize int) *Hub {
	if historySize <= 0 {
		historySize = 1000
	}
	return &Hub{historySize: historySize, subscribers: make(map[uint64]chan Entry)}
}

func (h *Hub) Publish(entry Entry) Entry {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.next++
	entry.Sequence = h.next
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now().UTC()
	}
	h.history = append(h.history, entry)
	if len(h.history) > h.historySize {
		h.history = append([]Entry(nil), h.history[len(h.history)-h.historySize:]...)
	}
	for id, output := range h.subscribers {
		select {
		case output <- entry:
		default:
			// A slow client must reconnect with its last sequence and replay history.
			close(output)
			delete(h.subscribers, id)
		}
	}
	return entry
}

func (h *Hub) Subscribe(after uint64, buffer int) ([]Entry, <-chan Entry, func()) {
	if buffer <= 0 {
		buffer = 64
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	backlog := make([]Entry, 0)
	for _, entry := range h.history {
		if entry.Sequence > after {
			backlog = append(backlog, entry)
		}
	}
	h.nextSubID++
	id := h.nextSubID
	output := make(chan Entry, buffer)
	h.subscribers[id] = output
	var once sync.Once
	cancel := func() {
		once.Do(func() {
			h.mu.Lock()
			if current, ok := h.subscribers[id]; ok {
				delete(h.subscribers, id)
				close(current)
			}
			h.mu.Unlock()
		})
	}
	return backlog, output, cancel
}

func (h *Hub) SubscriberCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subscribers)
}
