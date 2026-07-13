package kafka

import (
	"context"
	"fmt"
	"strings"
	"time"

	segmentio "github.com/segmentio/kafka-go"

	"vblog-stage1-book-api/internal/audit"
)

// WriterAdapter 使用多 Topic Writer，因此 Topic 必须写在每条 BrokerMessage 中。
type WriterAdapter struct{ writer *segmentio.Writer }

func NewWriter(brokers []string) (*WriterAdapter, error) {
	if len(brokers) == 0 {
		return nil, fmt.Errorf("at least one kafka broker is required")
	}
	cleaned := make([]string, 0, len(brokers))
	for _, broker := range brokers {
		broker = strings.TrimSpace(broker)
		if broker == "" {
			return nil, fmt.Errorf("kafka broker address must not be empty")
		}
		cleaned = append(cleaned, broker)
	}
	writer := &segmentio.Writer{
		Addr:         segmentio.TCP(cleaned...),
		Balancer:     &segmentio.Hash{},
		RequiredAcks: segmentio.RequireAll,
		Async:        false,
		BatchTimeout: 10 * time.Millisecond,
	}
	return &WriterAdapter{writer: writer}, nil
}

func (w *WriterAdapter) Write(ctx context.Context, messages ...audit.BrokerMessage) error {
	items := make([]segmentio.Message, 0, len(messages))
	for _, message := range messages {
		message.Topic = strings.TrimSpace(message.Topic)
		if message.Topic == "" {
			return fmt.Errorf("kafka topic is required")
		}
		items = append(items, segmentio.Message{
			Topic: message.Topic,
			Key:   append([]byte(nil), message.Key...),
			Value: append([]byte(nil), message.Value...),
			Time:  time.Now().UTC(),
		})
	}
	if err := w.writer.WriteMessages(ctx, items...); err != nil {
		return fmt.Errorf("write kafka messages: %w", err)
	}
	return nil
}

func (w *WriterAdapter) Close() error { return w.writer.Close() }

type Reader interface {
	FetchMessage(context.Context) (segmentio.Message, error)
	CommitMessages(context.Context, ...segmentio.Message) error
	Close() error
}

type Handler interface {
	Handle(context.Context, audit.BrokerMessage) error
}

type Consumer struct {
	reader  Reader
	handler Handler
}

func NewConsumer(reader Reader, handler Handler) (*Consumer, error) {
	if reader == nil || handler == nil {
		return nil, fmt.Errorf("kafka reader and handler are required")
	}
	return &Consumer{reader: reader, handler: handler}, nil
}

// ConsumeOne 使用 FetchMessage 而不是 ReadMessage，确保业务成功后才显式提交 offset。
func (c *Consumer) ConsumeOne(ctx context.Context) error {
	message, err := c.reader.FetchMessage(ctx)
	if err != nil {
		return fmt.Errorf("fetch kafka message: %w", err)
	}
	brokerMessage := audit.BrokerMessage{
		Topic: message.Topic,
		Key:   append([]byte(nil), message.Key...),
		Value: append([]byte(nil), message.Value...),
	}
	if err := c.handler.Handle(ctx, brokerMessage); err != nil {
		return fmt.Errorf("handle kafka message %s/%d/%d: %w", message.Topic, message.Partition, message.Offset, err)
	}
	if err := c.reader.CommitMessages(ctx, message); err != nil {
		return fmt.Errorf("commit kafka message %s/%d/%d: %w", message.Topic, message.Partition, message.Offset, err)
	}
	return nil
}

func (c *Consumer) Run(ctx context.Context) error {
	for {
		if err := c.ConsumeOne(ctx); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
	}
}

func (c *Consumer) Close() error { return c.reader.Close() }
