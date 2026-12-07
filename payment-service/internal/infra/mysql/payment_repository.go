package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	mysqldriver "github.com/go-sql-driver/mysql"

	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/domain/entity"
	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/domain/repository"
)

const mysqlErrDuplicateEntry = 1062

type PaymentRepository struct {
	db *sql.DB
}

func NewPaymentRepository(db *sql.DB) *PaymentRepository {
	return &PaymentRepository{db: db}
}

func (r *PaymentRepository) SaveWithOutbox(ctx context.Context, payment *entity.Payment, event *entity.OutboxEvent) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	const insertPaymentQuery = `
		INSERT INTO payments (
			id, order_id, customer_id, amount_cents, currency,
			payment_method, status, decline_reason, idempotency_key,
			created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	var declineReason sql.NullString
	if payment.DeclineReason != "" {
		declineReason = sql.NullString{String: payment.DeclineReason, Valid: true}
	}

	_, err = tx.ExecContext(
		ctx,
		insertPaymentQuery,
		payment.ID,
		payment.OrderID,
		payment.CustomerID,
		payment.Money.AmountCents,
		payment.Money.Currency,
		string(payment.Method),
		string(payment.Status),
		declineReason,
		payment.IdempotencyKey,
		payment.CreatedAt,
		payment.UpdatedAt,
	)
	if err != nil {
		var mysqlErr *mysqldriver.MySQLError
		if errors.As(err, &mysqlErr) && mysqlErr.Number == mysqlErrDuplicateEntry {
			return repository.ErrDuplicateIdempotencyKey
		}
		return fmt.Errorf("insert payment: %w", err)
	}

	const insertOutboxQuery = `
		INSERT INTO outbox_events (
			id, aggregate_type, aggregate_id, event_type, payload,
			status, attempts, last_error, created_at, published_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	var lastError sql.NullString
	if event.LastError != "" {
		lastError = sql.NullString{String: event.LastError, Valid: true}
	}

	_, err = tx.ExecContext(
		ctx,
		insertOutboxQuery,
		event.ID,
		event.AggregateType,
		event.AggregateID,
		event.EventType,
		string(event.Payload),
		string(event.Status),
		event.Attempts,
		lastError,
		event.CreatedAt,
		event.PublishedAt,
	)
	if err != nil {
		return fmt.Errorf("insert outbox event: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func (r *PaymentRepository) FindByID(ctx context.Context, id string) (*entity.Payment, error) {
	const query = `
		SELECT id, order_id, customer_id, amount_cents, currency,
		       payment_method, status, decline_reason, idempotency_key,
		       created_at, updated_at
		FROM payments
		WHERE id = ?
		LIMIT 1`
	return r.scanSingle(ctx, query, id)
}

func (r *PaymentRepository) FindByIdempotencyKey(ctx context.Context, key string) (*entity.Payment, error) {
	const query = `
		SELECT id, order_id, customer_id, amount_cents, currency,
		       payment_method, status, decline_reason, idempotency_key,
		       created_at, updated_at
		FROM payments
		WHERE idempotency_key = ?
		LIMIT 1`
	return r.scanSingle(ctx, query, key)
}

func (r *PaymentRepository) scanSingle(ctx context.Context, query, arg string) (*entity.Payment, error) {
	var (
		p             entity.Payment
		method        string
		status        string
		declineReason sql.NullString
	)

	err := r.db.QueryRowContext(ctx, query, arg).Scan(
		&p.ID,
		&p.OrderID,
		&p.CustomerID,
		&p.Money.AmountCents,
		&p.Money.Currency,
		&method,
		&status,
		&declineReason,
		&p.IdempotencyKey,
		&p.CreatedAt,
		&p.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, repository.ErrPaymentNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("query payment: %w", err)
	}

	p.Method = entity.PaymentMethod(method)
	p.Status = entity.PaymentStatus(status)
	if declineReason.Valid {
		p.DeclineReason = declineReason.String
	}
	return &p, nil
}
