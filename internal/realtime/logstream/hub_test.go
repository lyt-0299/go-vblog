package logstream

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func TestHubReplaysAfterSequenceAndStreamsLive(t *testing.T) {
	hub := NewHub(10)
	hub.Publish(Entry{RunID: 7, Level: "info", Message: "one"})
	hub.Publish(Entry{RunID: 7, Level: "info", Message: "two"})
	handler, err := NewHandler(hub)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	connection, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http")+"?after_sequence=1", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.CloseNow()

	var replayed Entry
	if err := wsjson.Read(ctx, connection, &replayed); err != nil {
		t.Fatal(err)
	}
	if replayed.Sequence != 2 || replayed.Message != "two" {
		t.Fatalf("unexpected replay: %#v", replayed)
	}
	hub.Publish(Entry{RunID: 7, Level: "info", Message: "three"})
	var live Entry
	if err := wsjson.Read(ctx, connection, &live); err != nil {
		t.Fatal(err)
	}
	if live.Sequence != 3 || live.Message != "three" {
		t.Fatalf("unexpected live entry: %#v", live)
	}
}

func TestHubDisconnectsSlowSubscriber(t *testing.T) {
	hub := NewHub(10)
	_, output, _ := hub.Subscribe(0, 1)
	hub.Publish(Entry{Message: "one"})
	hub.Publish(Entry{Message: "two"})
	if hub.SubscriberCount() != 0 {
		t.Fatal("slow subscriber must be removed")
	}
	if _, ok := <-output; !ok {
		t.Fatal("buffered first entry should remain readable")
	}
	if _, ok := <-output; ok {
		t.Fatal("subscriber channel must be closed after backlog is drained")
	}
}
