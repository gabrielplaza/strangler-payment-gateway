package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/domain/repository"
	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/infra/kafka"
)

type OutboxRelay struct {
	outboxRepo   repository.OutboxRepository
	publisher    kafka.Publisher
	logger       *slog.Logger
	pollInterval time.Duration
	batchSize    int
	maxAttempts  int
}

func NewOutboxRelay(
	outboxRepo repository.OutboxRepository,
	publisher kafka.Publisher,
	logger *slog.Logger,
	pollInterval time.Duration,
	batchSize int,
	maxAttempts int,
) *OutboxRelay {
	if pollInterval <= 0 {
		pollInterval = 1 * time.Second
	}
	if batchSize <= 0 {
		batchSize = 20
	}
	if maxAttempts <= 0 {
		maxAttempts = 5
	}
	return &OutboxRelay{
		outboxRepo:   outboxRepo,
		publisher:    publisher,
		logger:       logger,
		pollInterval: pollInterval,
		batchSize:    batchSize,
		maxAttempts:  maxAttempts,
	}
}

func (r *OutboxRelay) Start(ctx context.Context) {
	ticker := time.NewTicker(r.pollInterval)
	defer ticker.Stop()

	r.logger.Info("outbox relay worker started",
		slog.Duration("poll_interval", r.pollInterval),
		slog.Int("batch_size", r.batchSize),
	)

	for {
		select {
		case <-ctx.Done():
			r.logger.Info("outbox relay worker stopping")
			return
		case <-ticker.C:
			r.ProcessOnce(ctx)
		}
	}
}

func (r *OutboxRelay) ProcessOnce(ctx context.Context) {
	events, err := r.outboxRepo.FetchPendingForUpdate(ctx, r.batchSize)
	if err != nil {
		if ctx.Err() == nil {
			r.logger.Error("failed to fetch pending outbox events", slog.Any("error", err))
		}
		return
	}

	for _, ev := range events {
		if err := r.publisher.Publish(ctx, ev); err != nil {
			ev.MarkFailed(err, r.maxAttempts)
			r.logger.Warn("failed to publish outbox event",
				slog.String("event_id", ev.ID),
				slog.String("event_type", ev.EventType),
				slog.Int("attempts", ev.Attempts),
				slog.Any("error", err),
			)
		} else {
			ev.MarkPublished()
			r.logger.Info("outbox event published",
				slog.String("event_id", ev.ID),
				slog.String("event_type", ev.EventType),
				slog.String("aggregate_id", ev.AggregateID),
			)
		}

		if updateErr := r.outboxRepo.UpdateStatus(ctx, ev); updateErr != nil {
			r.logger.Error("failed to update outbox event status",
				slog.String("event_id", ev.ID),
				slog.Any("error", updateErr),
			)
		}
	}
}
