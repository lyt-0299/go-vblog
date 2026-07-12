package kafka

import (
	"context"
	"fmt"
	"time"

	segmentio "github.com/segmentio/kafka-go"

	"vblog-stage1-book-api/internal/audit"
)

// WriterAdapter 把 kafka-go Writer 适配成 audit.BrokerWriter，领域层不直接依赖 Kafka SDK。
type WriterAdapter struct{ writer *segmentio.Writer }

func NewWriter(brokers []string) (*WriterAdapter, error) {
	if len(brokers) == 0 {
		return nil, fmt.Errorf("at least one kafka broker is required")
	}
	writer := &segmentio.Writer{
		Addr: segmentio.TCP(brokers...), Balancer: &segmentio.Hash{},
		RequiredAcks: segmentio.RequireAll, Async: false, BatchTimeout: 10 * time.Millisecond,
	}
	return &WriterAdapter{writer: writer}, nil
}

func (w *WriterAdapter) Write(ctx context.Context, messages ...audit.BrokerMessage) error {
	items := make([]segmentio.Message, 0, len(messages))
	for _, message := range messages {
		if message.Topic == "" {
			return fmt.Errorf("kafka topic is required")
		}
		items = append(items, segmentio.Message{
			Topic: message.Topic,
			// SDK 可能在 Write 返回前持有切片；复制后调用方可以安全复用自己的缓冲区。
			Key: append([]byte(nil), message.Key...), Value: append([]byte(nil), message.Value...),
			Time: time.Now().UTC(),
		})
	}
	if err := w.writer.WriteMessages(ctx, items...); err != nil {
		return fmt.Errorf("write kafka messages: %w", err)
	}
	return nil
}

func (w *WriterAdapter) Close() error { return w.writer.Close() }

// Reader 只暴露手动拉取、手动提交和关闭，测试不需要真实 Broker。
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

// ConsumeOne 使用 FetchMessage，保证业务 Handler 成功后才提交原始 offset。
func (c *Consumer) ConsumeOne(ctx context.Context) error {
	message, err := c.reader.FetchMessage(ctx)
	if err != nil {
		return fmt.Errorf("fetch kafka message: %w", err)
	}
	brokerMessage := audit.BrokerMessage{
		Topic: message.Topic, Key: append([]byte(nil), message.Key...), Value: append([]byte(nil), message.Value...),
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
