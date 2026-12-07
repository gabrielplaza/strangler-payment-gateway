package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/domain/entity"
	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/domain/repository"
	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/domain/service"
	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/usecase"
)

type memPaymentRepo struct {
	byID   map[string]*entity.Payment
	byIdem map[string]*entity.Payment
}

func newMemPaymentRepo() *memPaymentRepo {
	return &memPaymentRepo{
		byID:   make(map[string]*entity.Payment),
		byIdem: make(map[string]*entity.Payment),
	}
}

func (r *memPaymentRepo) SaveWithOutbox(_ context.Context, p *entity.Payment, _ *entity.OutboxEvent) error {
	r.byID[p.ID] = p
	r.byIdem[p.IdempotencyKey] = p
	return nil
}

func (r *memPaymentRepo) FindByID(_ context.Context, id string) (*entity.Payment, error) {
	p, ok := r.byID[id]
	if !ok {
		return nil, repository.ErrPaymentNotFound
	}
	return p, nil
}

func (r *memPaymentRepo) FindByIdempotencyKey(_ context.Context, key string) (*entity.Payment, error) {
	p, ok := r.byIdem[key]
	if !ok {
		return nil, repository.ErrPaymentNotFound
	}
	return p, nil
}

type memIdemStore struct {
	records map[string]*service.IdempotencyRecord
}

func newMemIdemStore() *memIdemStore {
	return &memIdemStore{records: make(map[string]*service.IdempotencyRecord)}
}

func (s *memIdemStore) Acquire(_ context.Context, key string, _ time.Duration) (*service.IdempotencyRecord, bool, error) {
	if existing, ok := s.records[key]; ok {
		return existing, false, nil
	}
	s.records[key] = &service.IdempotencyRecord{State: service.IdempotencyStateProcessing}
	return nil, true, nil
}

func (s *memIdemStore) Complete(_ context.Context, key string, statusCode int, body []byte, _ time.Duration) error {
	s.records[key] = &service.IdempotencyRecord{
		State:      service.IdempotencyStateCompleted,
		StatusCode: statusCode,
		Body:       body,
	}
	return nil
}

func (s *memIdemStore) Release(_ context.Context, key string) error {
	delete(s.records, key)
	return nil
}

func TestHTTPHandler_AuthorizeAndGetPayment(t *testing.T) {
	repo := newMemPaymentRepo()
	idem := newMemIdemStore()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	handler := NewHandler(
		usecase.NewAuthorizePaymentUseCase(repo, idem),
		usecase.NewGetPaymentUseCase(repo),
		logger,
	).Routes()

	// 1. Sem Idempotency-Key deve retornar 400
	reqNoKey := httptest.NewRequest(http.MethodPost, "/api/v1/payments/authorize", bytes.NewBufferString(`{}`))
	recNoKey := httptest.NewRecorder()
	handler.ServeHTTP(recNoKey, reqNoKey)
	if recNoKey.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", recNoKey.Code)
	}

	// 2. Requisição válida retorna 201
	payload := `{"order_id":"ord-1","customer_id":"cust-1","amount_cents":15990,"currency":"BRL","payment_method":"PIX"}`
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/payments/authorize", bytes.NewBufferString(payload))
	req1.Header.Set("Idempotency-Key", "idem-http-1")
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d body=%s", rec1.Code, rec1.Body.String())
	}

	var created usecase.PaymentOutput
	if err := json.Unmarshal(rec1.Body.Bytes(), &created); err != nil {
		t.Fatalf("invalid json response: %v", err)
	}

	// 3. Replay com mesma chave retorna 200 e header X-Idempotency-Replayed
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/payments/authorize", bytes.NewBufferString(payload))
	req2.Header.Set("Idempotency-Key", "idem-http-1")
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK || rec2.Header().Get("X-Idempotency-Replayed") != "true" {
		t.Fatalf("expected 200 idempotency replay, got code=%d header=%s", rec2.Code, rec2.Header().Get("X-Idempotency-Replayed"))
	}

	// 4. GET /api/v1/payments/{id} retorna 200
	reqGet := httptest.NewRequest(http.MethodGet, "/api/v1/payments/"+created.PaymentID, nil)
	recGet := httptest.NewRecorder()
	handler.ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusOK {
		t.Fatalf("expected 200 on get, got %d", recGet.Code)
	}

	// 5. GET inexistente retorna 404
	reqMissing := httptest.NewRequest(http.MethodGet, "/api/v1/payments/unknown", nil)
	recMissing := httptest.NewRecorder()
	handler.ServeHTTP(recMissing, reqMissing)
	if recMissing.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", recMissing.Code)
	}
}
