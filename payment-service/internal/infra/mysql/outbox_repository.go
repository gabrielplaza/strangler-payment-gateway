package mysql

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/domain/entity"
)

type OutboxRepository struct {
	db *sql.DB
}

func NewOutboxRepository(db *sql.DB) *OutboxRepository {
	return &OutboxRepository{db: db}
}

func (r *OutboxRepository) FetchPendingForUpdate(ctx context.Context, limit int) ([]*entity.OutboxEvent, error) {
	if limit <= 0 {
		limit = 20
	}

	const query = `
		SELECT id, aggregate_type, aggregate_id, event_type, payload,
		       status, attempts, last_error, created_at, published_at
		FROM outbox_events
		WHERE status = ?
		ORDER BY created_at ASC
		LIMIT ?`

	rows, err := r.db.QueryContext(ctx, query, string(entity.OutboxStatusPending), limit)
	if err != nil {
		return nil, fmt.Errorf("fetch pending outbox events: %w", err)
	}
	defer rows.Close()

	var events []*entity.OutboxEvent
	for rows.Next() {
		var (
			ev          entity.OutboxEvent
			payload     []byte
			status      string
			lastError   sql.NullString
			publishedAt sql.NullTime
		)
		if err := rows.Scan(
			&ev.ID,
			&ev.AggregateType,
			&ev.AggregateID,
			&ev.EventType,
			&payload,
			&status,
			&ev.Attempts,
			&lastError,
			&ev.CreatedAt,
			&publishedAt,
		); err != nil {
			return nil, fmt.Errorf("scan outbox event: %w", err)
		}

		ev.Payload = payload
		ev.Status = entity.OutboxStatus(status)
		if lastError.Valid {
			ev.LastError = lastError.String
		}
		if publishedAt.Valid {
			t := publishedAt.Time
			ev.PublishedAt = &t
		}
		events = append(events, &ev)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate outbox rows: %w", err)
	}
	return events, nil
}

func (r *OutboxRepository) UpdateStatus(ctx context.Context, event *entity.OutboxEvent) error {
	const query = `
		UPDATE outbox_events
		SET status = ?, attempts = ?, last_error = ?, published_at = ?
		WHERE id = ?`

	var lastError sql.NullString
	if event.LastError != "" {
		lastError = sql.NullString{String: event.LastError, Valid: true}
	}

	_, err := r.db.ExecContext(
		ctx,
		query,
		string(event.Status),
		event.Attempts,
		lastError,
		event.PublishedAt,
		event.ID,
	)
	if err != nil {
		return fmt.Errorf("update outbox status: %w", err)
	}
	return nil
}
