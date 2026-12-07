package redis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/domain/service"
)

const keyPrefix = "idempotency:"

type IdempotencyStore struct {
	client *goredis.Client
}

func NewIdempotencyStore(client *goredis.Client) *IdempotencyStore {
	return &IdempotencyStore{client: client}
}

func (s *IdempotencyStore) Acquire(ctx context.Context, key string, ttl time.Duration) (*service.IdempotencyRecord, bool, error) {
	redisKey := keyPrefix + key
	processingPayload, err := json.Marshal(service.IdempotencyRecord{
		State: service.IdempotencyStateProcessing,
	})
	if err != nil {
		return nil, false, fmt.Errorf("marshal processing record: %w", err)
	}

	acquired, err := s.client.SetNX(ctx, redisKey, processingPayload, ttl).Result()
	if err != nil {
		return nil, false, fmt.Errorf("redis setnx: %w", err)
	}
	if acquired {
		return nil, true, nil
	}

	raw, err := s.client.Get(ctx, redisKey).Bytes()
	if errors.Is(err, goredis.Nil) {
		// Chave expirou entre o SetNX e o Get; sinaliza lock para retentativa limpa
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("redis get existing idempotency: %w", err)
	}

	var record service.IdempotencyRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		return nil, false, fmt.Errorf("unmarshal idempotency record: %w", err)
	}
	return &record, false, nil
}

func (s *IdempotencyStore) Complete(ctx context.Context, key string, statusCode int, body []byte, ttl time.Duration) error {
	payload, err := json.Marshal(service.IdempotencyRecord{
		State:      service.IdempotencyStateCompleted,
		StatusCode: statusCode,
		Body:       body,
	})
	if err != nil {
		return fmt.Errorf("marshal completed record: %w", err)
	}

	if err := s.client.Set(ctx, keyPrefix+key, payload, ttl).Err(); err != nil {
		return fmt.Errorf("redis set completed: %w", err)
	}
	return nil
}

func (s *IdempotencyStore) Release(ctx context.Context, key string) error {
	if err := s.client.Del(ctx, keyPrefix+key).Err(); err != nil {
		return fmt.Errorf("redis del idempotency: %w", err)
	}
	return nil
}
