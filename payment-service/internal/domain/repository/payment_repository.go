package repository

import (
	"context"

	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/domain/entity"
)

// PaymentRepository define o contrato de persistência transacional do agregado Payment.
type PaymentRepository interface {
	// SaveWithOutbox persiste o pagamento e seu evento de outbox na mesma transação ACID.
	SaveWithOutbox(ctx context.Context, payment *entity.Payment, event *entity.OutboxEvent) error
	FindByID(ctx context.Context, id string) (*entity.Payment, error)
	FindByIdempotencyKey(ctx context.Context, key string) (*entity.Payment, error)
}

// OutboxRepository define as operações do relay worker sobre a tabela outbox_events.
type OutboxRepository interface {
	FetchPendingForUpdate(ctx context.Context, limit int) ([]*entity.OutboxEvent, error)
	UpdateStatus(ctx context.Context, event *entity.OutboxEvent) error
}
