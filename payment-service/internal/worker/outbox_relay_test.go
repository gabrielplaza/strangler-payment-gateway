package worker

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/domain/entity"
)

type stubOutboxRepo struct {
	events  []*entity.OutboxEvent
	updated []*entity.OutboxEvent
}

func (r *stubOutboxRepo) FetchPendingForUpdate(_ context.Context, _ int) ([]*entity.OutboxEvent, error) {
	var pending []*entity.OutboxEvent
	for _, ev := range r.events {
		if ev.Status == entity.OutboxStatusPending {
			pending = append(pending, ev)
		}
	}
	return pending, nil
}

func (r *stubOutboxRepo) UpdateStatus(_ context.Context, event *entity.OutboxEvent) error {
	r.updated = append(r.updated, event)
	return nil
}

type stubPublisher struct {
	err       error
	published []*entity.OutboxEvent
}

func (p *stubPublisher) Publish(_ context.Context, event *entity.OutboxEvent) error {
	if p.err != nil {
		return p.err
	}
	p.published = append(p.published, event)
	return nil
}

func (p *stubPublisher) Close() error { return nil }

func TestOutboxRelay_ProcessOnce_SuccessAndFailure(t *testing.T) {
	money, _ := entity.NewMoney(5000, "BRL")
	payment, _ := entity.NewPayment("ord-1", "cust-1", money, entity.PaymentMethodPix, "idem-1")
	_ = payment.Authorize()
	ev, _ := entity.NewPaymentOutboxEvent(payment)

	repo := &stubOutboxRepo{events: []*entity.OutboxEvent{ev}}
	pub := &stubPublisher{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	relay := NewOutboxRelay(repo, pub, logger, time.Second, 10, 2)
	relay.ProcessOnce(context.Background())

	if len(pub.published) != 1 || ev.Status != entity.OutboxStatusPublished {
		t.Fatalf("expected event to be published, status=%s published=%d", ev.Status, len(pub.published))
	}

	// Testa falha até atingir maxAttempts = 2 -> FAILED
	evFail, _ := entity.NewPaymentOutboxEvent(payment)
	repoFail := &stubOutboxRepo{events: []*entity.OutboxEvent{evFail}}
	pubFail := &stubPublisher{err: errors.New("broker unavailable")}
	relayFail := NewOutboxRelay(repoFail, pubFail, logger, time.Second, 10, 2)

	relayFail.ProcessOnce(context.Background())
	if evFail.Status != entity.OutboxStatusPending || evFail.Attempts != 1 {
		t.Fatalf("expected PENDING after 1st failure, got status=%s attempts=%d", evFail.Status, evFail.Attempts)
	}

	relayFail.ProcessOnce(context.Background())
	if evFail.Status != entity.OutboxStatusFailed || evFail.Attempts != 2 {
		t.Fatalf("expected FAILED after 2nd failure, got status=%s attempts=%d", evFail.Status, evFail.Attempts)
	}
}
