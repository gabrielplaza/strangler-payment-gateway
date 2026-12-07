package service

import (
	"context"
	"errors"
	"time"
)

var ErrIdempotencyLockHeld = errors.New("idempotency key is currently being processed")

type IdempotencyState string

const (
	IdempotencyStateProcessing IdempotencyState = "PROCESSING"
	IdempotencyStateCompleted  IdempotencyState = "COMPLETED"
)

type IdempotencyRecord struct {
	State      IdempotencyState `json:"state"`
	StatusCode int              `json:"status_code,omitempty"`
	Body       []byte           `json:"body,omitempty"`
}

// IdempotencyStore garante que retentativas com a mesma Idempotency-Key não gerem cobranças duplicadas.
type IdempotencyStore interface {
	Acquire(ctx context.Context, key string, ttl time.Duration) (existing *IdempotencyRecord, acquired bool, err error)
	Complete(ctx context.Context, key string, statusCode int, body []byte, ttl time.Duration) error
	Release(ctx context.Context, key string) error
}
