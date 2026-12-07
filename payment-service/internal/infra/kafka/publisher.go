package kafka

import (
	"context"
	"fmt"
	"time"

	kafkago "github.com/segmentio/kafka-go"

	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/domain/entity"
)

const DefaultPaymentsTopic = "payments.events"

type Publisher interface {
	Publish(ctx context.Context, event *entity.OutboxEvent) error
	Close() error
}

type EventPublisher struct {
	writer *kafkago.Writer
}

func NewEventPublisher(brokers []string, topic string) *EventPublisher {
	if topic == "" {
		topic = DefaultPaymentsTopic
	}

	writer := &kafkago.Writer{
		Addr:                   kafkago.TCP(brokers...),
		Topic:                  topic,
		Balancer:               &kafkago.Hash{},
		AllowAutoTopicCreation: true,
		BatchTimeout:           20 * time.Millisecond,
	}

	return &EventPublisher{writer: writer}
}

func (p *EventPublisher) Publish(ctx context.Context, event *entity.OutboxEvent) error {
	msg := kafkago.Message{
		Key:   []byte(event.AggregateID),
		Value: event.Payload,
		Headers: []kafkago.Header{
			{Key: "event_id", Value: []byte(event.ID)},
			{Key: "event_type", Value: []byte(event.EventType)},
			{Key: "aggregate_type", Value: []byte(event.AggregateType)},
		},
		Time: time.Now().UTC(),
	}

	if err := p.writer.WriteMessages(ctx, msg); err != nil {
		return fmt.Errorf("write kafka message: %w", err)
	}
	return nil
}

func (p *EventPublisher) Close() error {
	return p.writer.Close()
}
