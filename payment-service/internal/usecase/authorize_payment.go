package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/domain/entity"
	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/domain/repository"
	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/domain/service"
)

const (
	defaultMaxAuthorizedAmountCents int64 = 10_000_000 // R$ 100.000,00
	defaultIdempotencyLockTTL             = 30 * time.Second
	defaultIdempotencyResultTTL           = 24 * time.Hour
)

type AuthorizePaymentInput struct {
	OrderID        string
	CustomerID     string
	AmountCents    int64
	Currency       string
	PaymentMethod  string
	IdempotencyKey string
}

type PaymentOutput struct {
	PaymentID     string    `json:"payment_id"`
	OrderID       string    `json:"order_id"`
	CustomerID    string    `json:"customer_id"`
	Status        string    `json:"status"`
	DeclineReason string    `json:"decline_reason,omitempty"`
	AmountCents   int64     `json:"amount_cents"`
	Currency      string    `json:"currency"`
	PaymentMethod string    `json:"payment_method"`
	CreatedAt     time.Time `json:"created_at"`
}

type AuthorizePaymentOutput struct {
	Payment              PaymentOutput
	FromIdempotencyCache bool
	StatusCode           int
}

type AuthorizePaymentUseCase struct {
	paymentRepo      repository.PaymentRepository
	idempotencyStore service.IdempotencyStore
	lockTTL          time.Duration
	resultTTL        time.Duration
}

func NewAuthorizePaymentUseCase(
	paymentRepo repository.PaymentRepository,
	idempotencyStore service.IdempotencyStore,
) *AuthorizePaymentUseCase {
	return &AuthorizePaymentUseCase{
		paymentRepo:      paymentRepo,
		idempotencyStore: idempotencyStore,
		lockTTL:          defaultIdempotencyLockTTL,
		resultTTL:        defaultIdempotencyResultTTL,
	}
}

func (uc *AuthorizePaymentUseCase) Execute(ctx context.Context, input AuthorizePaymentInput) (*AuthorizePaymentOutput, error) {
	money, err := entity.NewMoney(input.AmountCents, input.Currency)
	if err != nil {
		return nil, err
	}

	payment, err := entity.NewPayment(
		input.OrderID,
		input.CustomerID,
		money,
		entity.PaymentMethod(input.PaymentMethod),
		input.IdempotencyKey,
	)
	if err != nil {
		return nil, err
	}

	existing, acquired, err := uc.idempotencyStore.Acquire(ctx, payment.IdempotencyKey, uc.lockTTL)
	if err != nil {
		return nil, err
	}
	if !acquired {
		return uc.handleExistingIdempotency(ctx, payment.IdempotencyKey, existing)
	}

	completed := false
	defer func() {
		if !completed {
			_ = uc.idempotencyStore.Release(context.Background(), payment.IdempotencyKey)
		}
	}()

	if err := applyAuthorizationPolicy(payment); err != nil {
		return nil, err
	}

	outboxEvent, err := entity.NewPaymentOutboxEvent(payment)
	if err != nil {
		return nil, err
	}

	if err := uc.paymentRepo.SaveWithOutbox(ctx, payment, outboxEvent); err != nil {
		if errors.Is(err, repository.ErrDuplicateIdempotencyKey) {
			persisted, findErr := uc.paymentRepo.FindByIdempotencyKey(ctx, payment.IdempotencyKey)
			if findErr == nil {
				out := mapPaymentOutput(persisted)
				return &AuthorizePaymentOutput{
					Payment:              out,
					FromIdempotencyCache: true,
					StatusCode:           http.StatusOK,
				}, nil
			}
		}
		return nil, err
	}

	out := mapPaymentOutput(payment)
	if body, marshalErr := json.Marshal(out); marshalErr == nil {
		if completeErr := uc.idempotencyStore.Complete(ctx, payment.IdempotencyKey, http.StatusOK, body, uc.resultTTL); completeErr == nil {
			completed = true
		}
	}

	return &AuthorizePaymentOutput{
		Payment:              out,
		FromIdempotencyCache: false,
		StatusCode:           http.StatusCreated,
	}, nil
}

func (uc *AuthorizePaymentUseCase) handleExistingIdempotency(
	ctx context.Context,
	key string,
	existing *service.IdempotencyRecord,
) (*AuthorizePaymentOutput, error) {
	if existing != nil && existing.State == service.IdempotencyStateCompleted && len(existing.Body) > 0 {
		var cached PaymentOutput
		if err := json.Unmarshal(existing.Body, &cached); err == nil {
			statusCode := existing.StatusCode
			if statusCode == 0 {
				statusCode = http.StatusOK
			}
			return &AuthorizePaymentOutput{
				Payment:              cached,
				FromIdempotencyCache: true,
				StatusCode:           statusCode,
			}, nil
		}
	}

	// Fallback: se o registro completou no banco mas o cache expirou/estava inconsistente
	if persisted, err := uc.paymentRepo.FindByIdempotencyKey(ctx, key); err == nil && persisted != nil {
		return &AuthorizePaymentOutput{
			Payment:              mapPaymentOutput(persisted),
			FromIdempotencyCache: true,
			StatusCode:           http.StatusOK,
		}, nil
	}

	return nil, service.ErrIdempotencyLockHeld
}

func applyAuthorizationPolicy(payment *entity.Payment) error {
	if payment.CustomerID == "cust-blocked" {
		return payment.Decline("customer blocked by antifraud policy")
	}
	if payment.Money.AmountCents > defaultMaxAuthorizedAmountCents {
		return payment.Decline("amount exceeds single-transaction antifraud limit")
	}
	return payment.Authorize()
}

func mapPaymentOutput(p *entity.Payment) PaymentOutput {
	return PaymentOutput{
		PaymentID:     p.ID,
		OrderID:       p.OrderID,
		CustomerID:    p.CustomerID,
		Status:        string(p.Status),
		DeclineReason: p.DeclineReason,
		AmountCents:   p.Money.AmountCents,
		Currency:      p.Money.Currency,
		PaymentMethod: string(p.Method),
		CreatedAt:     p.CreatedAt,
	}
}
