package kafka

import (
	"context"
	"errors"
	"testing"

	segmentio "github.com/segmentio/kafka-go"

	"vblog-stage1-book-api/internal/audit"
)

type fakeReader struct {
	message segmentio.Message
	commits int
}

func (r *fakeReader) FetchMessage(context.Context) (segmentio.Message, error) { return r.message, nil }
func (r *fakeReader) CommitMessages(_ context.Context, messages ...segmentio.Message) error {
	r.commits += len(messages)
	return nil
}
func (r *fakeReader) Close() error { return nil }

type handlerFunc func(context.Context, audit.BrokerMessage) error

func (f handlerFunc) Handle(ctx context.Context, message audit.BrokerMessage) error {
	return f(ctx, message)
}

func TestConsumerCommitsOnlyAfterHandlerSuccess(t *testing.T) {
	reader := &fakeReader{message: segmentio.Message{Topic: "audit.events.v1", Partition: 2, Offset: 8, Value: []byte(`{}`)}}
	consumer, err := NewConsumer(reader, handlerFunc(func(context.Context, audit.BrokerMessage) error {
		return errors.New("database unavailable")
	}))
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.ConsumeOne(context.Background()); err == nil {
		t.Fatal("expected handler error")
	}
	if reader.commits != 0 {
		t.Fatalf("commits after failure = %d", reader.commits)
	}

	consumer, _ = NewConsumer(reader, handlerFunc(func(context.Context, audit.BrokerMessage) error { return nil }))
	if err := consumer.ConsumeOne(context.Background()); err != nil {
		t.Fatal(err)
	}
	if reader.commits != 1 {
		t.Fatalf("commits after success = %d", reader.commits)
	}
}

func TestNewWriterRejectsBlankBroker(t *testing.T) {
	if _, err := NewWriter([]string{"kafka-1:9092", "  "}); err == nil {
		t.Fatal("expected blank broker error")
	}
}
