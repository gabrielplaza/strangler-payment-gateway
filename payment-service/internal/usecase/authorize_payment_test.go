package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/domain/entity"
	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/domain/repository"
	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/domain/service"
)

type stubPaymentRepo struct {
	paymentsByID   map[string]*entity.Payment
	paymentsByIdem map[string]*entity.Payment
	savedEvents    []*entity.OutboxEvent
	saveErr        error
}

func newStubPaymentRepo() *stubPaymentRepo {
	return &stubPaymentRepo{
		paymentsByID:   make(map[string]*entity.Payment),
		paymentsByIdem: make(map[string]*entity.Payment),
	}
}

func (r *stubPaymentRepo) SaveWithOutbox(_ context.Context, payment *entity.Payment, event *entity.OutboxEvent) error {
	if r.saveErr != nil {
		return r.saveErr
	}
	r.paymentsByID[payment.ID] = payment
	r.paymentsByIdem[payment.IdempotencyKey] = payment
	r.savedEvents = append(r.savedEvents, event)
	return nil
}

func (r *stubPaymentRepo) FindByID(_ context.Context, id string) (*entity.Payment, error) {
	p, ok := r.paymentsByID[id]
	if !ok {
		return nil, repository.ErrPaymentNotFound
	}
	return p, nil
}

func (r *stubPaymentRepo) FindByIdempotencyKey(_ context.Context, key string) (*entity.Payment, error) {
	p, ok := r.paymentsByIdem[key]
	if !ok {
		return nil, repository.ErrPaymentNotFound
	}
	return p, nil
}

type stubIdempotencyStore struct {
	records  map[string]*service.IdempotencyRecord
	released []string
}

func newStubIdempotencyStore() *stubIdempotencyStore {
	return &stubIdempotencyStore{
		records: make(map[string]*service.IdempotencyRecord),
	}
}

func (s *stubIdempotencyStore) Acquire(_ context.Context, key string, _ time.Duration) (*service.IdempotencyRecord, bool, error) {
	if existing, ok := s.records[key]; ok {
		return existing, false, nil
	}
	s.records[key] = &service.IdempotencyRecord{State: service.IdempotencyStateProcessing}
	return nil, true, nil
}

func (s *stubIdempotencyStore) Complete(_ context.Context, key string, statusCode int, body []byte, _ time.Duration) error {
	s.records[key] = &service.IdempotencyRecord{
		State:      service.IdempotencyStateCompleted,
		StatusCode: statusCode,
		Body:       body,
	}
	return nil
}

func (s *stubIdempotencyStore) Release(_ context.Context, key string) error {
	s.released = append(s.released, key)
	delete(s.records, key)
	return nil
}

func TestAuthorizePaymentUseCase_SuccessAndIdempotencyReplay(t *testing.T) {
	repo := newStubPaymentRepo()
	idem := newStubIdempotencyStore()
	uc := NewAuthorizePaymentUseCase(repo, idem)

	input := AuthorizePaymentInput{
		OrderID:        "ord-2026-0001",
		CustomerID:     "cust-991",
		AmountCents:    15990,
		Currency:       "BRL",
		PaymentMethod:  "PIX",
		IdempotencyKey: "idem-uuid-1",
	}

	first, err := uc.Execute(context.Background(), input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if first.StatusCode != http.StatusCreated || first.FromIdempotencyCache {
		t.Fatalf("expected 201 and non-cached response, got %+v", first)
	}
	if first.Payment.Status != string(entity.PaymentStatusAuthorized) {
		t.Fatalf("expected AUTHORIZED, got %s", first.Payment.Status)
	}
	if len(repo.savedEvents) != 1 || repo.savedEvents[0].EventType != entity.EventPaymentAuthorized {
		t.Fatalf("expected 1 payment.authorized outbox event, got %+v", repo.savedEvents)
	}

	// Retry com a mesma Idempotency-Key deve retornar 200 do cache sem gravar novo pagamento
	second, err := uc.Execute(context.Background(), input)
	if err != nil {
		t.Fatalf("unexpected retry error: %v", err)
	}
	if second.StatusCode != http.StatusOK || !second.FromIdempotencyCache {
		t.Fatalf("expected 200 cached replay, got %+v", second)
	}
	if second.Payment.PaymentID != first.Payment.PaymentID {
		t.Fatalf("expected same payment_id %s, got %s", first.Payment.PaymentID, second.Payment.PaymentID)
	}
	if len(repo.savedEvents) != 1 {
		t.Fatalf("expected outbox count to remain 1, got %d", len(repo.savedEvents))
	}
}

func TestAuthorizePaymentUseCase_DeclinedByPolicy(t *testing.T) {
	repo := newStubPaymentRepo()
	idem := newStubIdempotencyStore()
	uc := NewAuthorizePaymentUseCase(repo, idem)

	out, err := uc.Execute(context.Background(), AuthorizePaymentInput{
		OrderID:        "ord-2026-0002",
		CustomerID:     "cust-blocked",
		AmountCents:    5000,
		Currency:       "BRL",
		PaymentMethod:  "CREDIT_CARD",
		IdempotencyKey: "idem-uuid-2",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Payment.Status != string(entity.PaymentStatusDeclined) {
		t.Fatalf("expected DECLINED, got %s", out.Payment.Status)
	}
	if len(repo.savedEvents) != 1 || repo.savedEvents[0].EventType != entity.EventPaymentDeclined {
		t.Fatalf("expected payment.declined event, got %+v", repo.savedEvents)
	}
}

func TestAuthorizePaymentUseCase_ConcurrentLockHeld(t *testing.T) {
	repo := newStubPaymentRepo()
	idem := newStubIdempotencyStore()
	idem.records["idem-busy"] = &service.IdempotencyRecord{State: service.IdempotencyStateProcessing}
	uc := NewAuthorizePaymentUseCase(repo, idem)

	_, err := uc.Execute(context.Background(), AuthorizePaymentInput{
		OrderID:        "ord-1",
		CustomerID:     "cust-1",
		AmountCents:    1000,
		Currency:       "BRL",
		PaymentMethod:  "PIX",
		IdempotencyKey: "idem-busy",
	})
	if !errors.Is(err, service.ErrIdempotencyLockHeld) {
		t.Fatalf("expected ErrIdempotencyLockHeld, got %v", err)
	}
}

func TestAuthorizePaymentUseCase_ReleasesLockOnSaveFailure(t *testing.T) {
	repo := newStubPaymentRepo()
	repo.saveErr = errors.New("mysql connection lost")
	idem := newStubIdempotencyStore()
	uc := NewAuthorizePaymentUseCase(repo, idem)

	_, err := uc.Execute(context.Background(), AuthorizePaymentInput{
		OrderID:        "ord-1",
		CustomerID:     "cust-1",
		AmountCents:    1000,
		Currency:       "BRL",
		PaymentMethod:  "PIX",
		IdempotencyKey: "idem-fail",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if len(idem.released) != 1 || idem.released[0] != "idem-fail" {
		t.Fatalf("expected idempotency lock to be released on error, got %v", idem.released)
	}
}

func TestGetPaymentUseCase(t *testing.T) {
	repo := newStubPaymentRepo()
	idem := newStubIdempotencyStore()
	authUC := NewAuthorizePaymentUseCase(repo, idem)
	getUC := NewGetPaymentUseCase(repo)

	created, err := authUC.Execute(context.Background(), AuthorizePaymentInput{
		OrderID:        "ord-99",
		CustomerID:     "cust-99",
		AmountCents:    2500,
		Currency:       "BRL",
		PaymentMethod:  "BOLETO",
		IdempotencyKey: "idem-99",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got, err := getUC.Execute(context.Background(), created.Payment.PaymentID)
	if err != nil {
		t.Fatalf("unexpected error getting payment: %v", err)
	}
	b1, _ := json.Marshal(created.Payment)
	b2, _ := json.Marshal(got)
	if string(b1) != string(b2) {
		t.Fatalf("expected %s, got %s", b1, b2)
	}

	if _, err := getUC.Execute(context.Background(), "non-existent"); !errors.Is(err, repository.ErrPaymentNotFound) {
		t.Fatalf("expected ErrPaymentNotFound, got %v", err)
	}
}
