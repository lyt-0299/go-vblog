package logstream

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

type Handler struct {
	hub *Hub
}

func NewHandler(hub *Hub) (*Handler, error) {
	if hub == nil {
		return nil, fmt.Errorf("log stream hub is required")
	}
	return &Handler{hub: hub}, nil
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	after, err := strconv.ParseUint(r.URL.Query().Get("after_sequence"), 10, 64)
	if err != nil && r.URL.Query().Get("after_sequence") != "" {
		http.Error(w, "invalid after_sequence", http.StatusBadRequest)
		return
	}
	// Default origin verification accepts same-host browser requests; production may configure explicit patterns.
	connection, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer connection.CloseNow()

	backlog, live, cancel := h.hub.Subscribe(after, 64)
	defer cancel()
	for _, entry := range backlog {
		if err := wsjson.Write(r.Context(), connection, entry); err != nil {
			return
		}
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case entry, ok := <-live:
			if !ok {
				_ = connection.Close(websocket.StatusPolicyViolation, "slow consumer; reconnect with after_sequence")
				return
			}
			writeCtx, cancelWrite := context.WithTimeout(r.Context(), 5*time.Second)
			err := wsjson.Write(writeCtx, connection, entry)
			cancelWrite()
			if err != nil {
				return
			}
		}
	}
}
