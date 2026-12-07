package usecase

import (
	"context"
	"strings"

	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/domain/repository"
)

type GetPaymentUseCase struct {
	paymentRepo repository.PaymentRepository
}

func NewGetPaymentUseCase(paymentRepo repository.PaymentRepository) *GetPaymentUseCase {
	return &GetPaymentUseCase{paymentRepo: paymentRepo}
}

func (uc *GetPaymentUseCase) Execute(ctx context.Context, paymentID string) (*PaymentOutput, error) {
	if strings.TrimSpace(paymentID) == "" {
		return nil, repository.ErrPaymentNotFound
	}
	payment, err := uc.paymentRepo.FindByID(ctx, strings.TrimSpace(paymentID))
	if err != nil {
		return nil, err
	}
	out := mapPaymentOutput(payment)
	return &out, nil
}
