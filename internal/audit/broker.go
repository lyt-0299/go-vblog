package audit

import (
	"context"
	"encoding/json"
	"fmt"
)

// BrokerMessage 是 Kafka 等消息客户端的最小适配契约。
// Key 决定同一资源事件是否进入同一分区，Value 保存稳定事件信封。
type BrokerMessage struct {
	Topic string
	Key   []byte
	Value []byte
}

type BrokerWriter interface {
	Write(context.Context, ...BrokerMessage) error
}

type KafkaPublisher struct {
	writer BrokerWriter
	topic  string
}

func NewKafkaPublisher(writer BrokerWriter, topic string) (*KafkaPublisher, error) {
	if writer == nil || topic == "" {
		return nil, fmt.Errorf("audit broker writer and topic are required")
	}
	return &KafkaPublisher{writer: writer, topic: topic}, nil
}

func (p *KafkaPublisher) Publish(ctx context.Context, event Event) error {
	value, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode audit event: %w", err)
	}
	key := []byte(event.ResourceType + ":" + event.ResourceID)
	return p.writer.Write(ctx, BrokerMessage{Topic: p.topic, Key: key, Value: value})
}

// ConsumerHandler 在提交 broker offset 前完成解析、二次脱敏和 event_id 幂等入库。
// 具体 Kafka Consumer 只在 Handle 成功后提交 offset。
type ConsumerHandler struct{ repo Repository }

func NewConsumerHandler(repo Repository) *ConsumerHandler { return &ConsumerHandler{repo: repo} }

func (h *ConsumerHandler) Handle(ctx context.Context, message BrokerMessage) error {
	var event Event
	if err := json.Unmarshal(message.Value, &event); err != nil {
		return fmt.Errorf("decode audit broker message: %w", err)
	}
	if event.EventID == "" {
		return fmt.Errorf("audit event_id is required")
	}
	event.Payload = SanitizeJSON(event.Payload)
	return h.repo.InsertEvent(ctx, event)
}
