package entity

import (
	"encoding/json"
	"time"
)

type OutboxStatus string

const (
	OutboxStatusPending   OutboxStatus = "PENDING"
	OutboxStatusPublished OutboxStatus = "PUBLISHED"
	OutboxStatusFailed    OutboxStatus = "FAILED"
)

const (
	AggregateTypePayment    = "payment"
	EventPaymentAuthorized  = "payment.authorized"
	EventPaymentDeclined    = "payment.declined"
)

// OutboxEvent representa um evento de domínio persistido atomicamente na tabela outbox_events.
type OutboxEvent struct {
	ID            string
	AggregateType string
	AggregateID   string
	EventType     string
	Payload       []byte
	Status        OutboxStatus
	Attempts      int
	LastError     string
	CreatedAt     time.Time
	PublishedAt   *time.Time
}

type PaymentEventPayload struct {
	EventID     string    `json:"event_id"`
	EventType   string    `json:"event_type"`
	AggregateID string    `json:"aggregate_id"`
	OrderID     string    `json:"order_id"`
	AmountCents int64     `json:"amount_cents"`
	Currency    string    `json:"currency"`
	Reason      string    `json:"reason,omitempty"`
	OccurredAt  time.Time `json:"occurred_at"`
}

func NewPaymentOutboxEvent(payment *Payment) (*OutboxEvent, error) {
	eventType := EventPaymentAuthorized
	if payment.Status == PaymentStatusDeclined {
		eventType = EventPaymentDeclined
	}

	eventID := newUUIDv4()
	now := time.Now().UTC()

	payloadBytes, err := json.Marshal(PaymentEventPayload{
		EventID:     eventID,
		EventType:   eventType,
		AggregateID: payment.ID,
		OrderID:     payment.OrderID,
		AmountCents: payment.Money.AmountCents,
		Currency:    payment.Money.Currency,
		Reason:      payment.DeclineReason,
		OccurredAt:  now,
	})
	if err != nil {
		return nil, err
	}

	return &OutboxEvent{
		ID:            eventID,
		AggregateType: AggregateTypePayment,
		AggregateID:   payment.ID,
		EventType:     eventType,
		Payload:       payloadBytes,
		Status:        OutboxStatusPending,
		Attempts:      0,
		CreatedAt:     now,
	}, nil
}

func (e *OutboxEvent) MarkPublished() {
	now := time.Now().UTC()
	e.Status = OutboxStatusPublished
	e.PublishedAt = &now
	e.LastError = ""
}

func (e *OutboxEvent) MarkFailed(err error, maxAttempts int) {
	e.Attempts++
	if err != nil {
		e.LastError = err.Error()
	}
	if e.Attempts >= maxAttempts {
		e.Status = OutboxStatusFailed
	}
}
