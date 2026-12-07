package entity

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestNewMoney(t *testing.T) {
	tests := []struct {
		name        string
		amountCents int64
		currency    string
		wantErr     error
	}{
		{name: "valid money", amountCents: 15990, currency: "brl", wantErr: nil},
		{name: "zero amount", amountCents: 0, currency: "BRL", wantErr: ErrInvalidAmount},
		{name: "negative amount", amountCents: -100, currency: "BRL", wantErr: ErrInvalidAmount},
		{name: "invalid currency", amountCents: 100, currency: "BR", wantErr: ErrInvalidCurrency},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NewMoney(tc.amountCents, tc.currency)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected error %v, got %v", tc.wantErr, err)
			}
			if tc.wantErr == nil && got.Currency != "BRL" {
				t.Fatalf("expected normalized currency BRL, got %s", got.Currency)
			}
		})
	}
}

func TestPaymentLifecycleAndOutbox(t *testing.T) {
	money, err := NewMoney(10000, "BRL")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	payment, err := NewPayment("ord-1", "cust-1", money, PaymentMethodPix, "idem-123")
	if err != nil {
		t.Fatalf("unexpected error creating payment: %v", err)
	}
	if payment.Status != PaymentStatusPending {
		t.Fatalf("expected PENDING status, got %s", payment.Status)
	}

	if err := payment.Authorize(); err != nil {
		t.Fatalf("unexpected error authorizing: %v", err)
	}
	if payment.Status != PaymentStatusAuthorized {
		t.Fatalf("expected AUTHORIZED status, got %s", payment.Status)
	}

	// Não deve permitir transição dupla
	if err := payment.Decline("late fraud"); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("expected ErrInvalidTransition, got %v", err)
	}

	outbox, err := NewPaymentOutboxEvent(payment)
	if err != nil {
		t.Fatalf("unexpected error creating outbox event: %v", err)
	}
	if outbox.EventType != EventPaymentAuthorized || outbox.Status != OutboxStatusPending {
		t.Fatalf("unexpected outbox state: type=%s status=%s", outbox.EventType, outbox.Status)
	}

	var payload PaymentEventPayload
	if err := json.Unmarshal(outbox.Payload, &payload); err != nil {
		t.Fatalf("invalid outbox payload json: %v", err)
	}
	if payload.AggregateID != payment.ID || payload.OrderID != "ord-1" {
		t.Fatalf("unexpected payload contents: %+v", payload)
	}
}
