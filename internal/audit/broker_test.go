package audit

import (
	"context"
	"testing"
)

type captureWriter struct{ messages []BrokerMessage }

func (w *captureWriter) Write(_ context.Context, items ...BrokerMessage) error {
	w.messages = append(w.messages, items...)
	return nil
}

func TestKafkaPublisherUsesResourceKey(t *testing.T) {
	writer := &captureWriter{}
	publisher, err := NewKafkaPublisher(writer, "audit.events.v1")
	if err != nil {
		t.Fatal(err)
	}
	event := Event{EventID: "evt-1", ResourceType: "host", ResourceID: "42"}
	if err := publisher.Publish(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	if got := string(writer.messages[0].Key); got != "host:42" {
		t.Fatalf("key=%s", got)
	}
}
