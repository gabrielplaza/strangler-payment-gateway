package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	_ "github.com/go-sql-driver/mysql"
	goredis "github.com/redis/go-redis/v9"

	httpapi "github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/infra/http"
	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/infra/kafka"
	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/infra/mysql"
	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/infra/redis"
	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/usecase"
	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/worker"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	httpPort := getEnv("HTTP_PORT", "8081")
	mysqlDSN := getEnv("MYSQL_DSN", "app:app@tcp(localhost:3306)/payments_db?parseTime=true&loc=UTC")
	redisAddr := getEnv("REDIS_ADDR", "localhost:6379")
	kafkaBrokers := strings.Split(getEnv("KAFKA_BROKERS", "localhost:19092"), ",")
	kafkaTopic := getEnv("KAFKA_TOPIC", kafka.DefaultPaymentsTopic)
	pollInterval := getEnvDuration("OUTBOX_POLL_INTERVAL", 1*time.Second)
	batchSize := getEnvInt("OUTBOX_BATCH_SIZE", 20)
	maxAttempts := getEnvInt("OUTBOX_MAX_ATTEMPTS", 5)

	db, err := connectMySQL(ctx, mysqlDSN, logger)
	if err != nil {
		logger.Error("failed to connect to mysql", slog.Any("error", err))
		os.Exit(1)
	}
	defer db.Close()

	redisClient := goredis.NewClient(&goredis.Options{Addr: redisAddr})
	if err := connectRedis(ctx, redisClient, logger); err != nil {
		logger.Error("failed to connect to redis", slog.Any("error", err))
		os.Exit(1)
	}
	defer redisClient.Close()

	publisher := kafka.NewEventPublisher(kafkaBrokers, kafkaTopic)
	defer publisher.Close()

	paymentRepo := mysql.NewPaymentRepository(db)
	outboxRepo := mysql.NewOutboxRepository(db)
	idempotencyStore := redis.NewIdempotencyStore(redisClient)

	authorizeUC := usecase.NewAuthorizePaymentUseCase(paymentRepo, idempotencyStore)
	getUC := usecase.NewGetPaymentUseCase(paymentRepo)

	relay := worker.NewOutboxRelay(outboxRepo, publisher, logger, pollInterval, batchSize, maxAttempts)
	go relay.Start(ctx)

	handler := httpapi.NewHandler(authorizeUC, getUC, logger)
	server := &http.Server{
		Addr:              ":" + httpPort,
		Handler:           handler.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		logger.Info("payment-service HTTP server listening", slog.String("port", httpPort))
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server error", slog.Any("error", err))
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down payment-service gracefully")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("http server forced shutdown", slog.Any("error", err))
	}
}

func connectMySQL(ctx context.Context, dsn string, logger *slog.Logger) (*sql.DB, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(5 * time.Minute)

	var pingErr error
	for attempt := 1; attempt <= 15; attempt++ {
		pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		pingErr = db.PingContext(pingCtx)
		cancel()
		if pingErr == nil {
			return db, nil
		}
		logger.Warn("waiting for mysql", slog.Int("attempt", attempt), slog.Any("error", pingErr))
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return nil, pingErr
}

func connectRedis(ctx context.Context, client *goredis.Client, logger *slog.Logger) error {
	var pingErr error
	for attempt := 1; attempt <= 10; attempt++ {
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		pingErr = client.Ping(pingCtx).Err()
		cancel()
		if pingErr == nil {
			return nil
		}
		logger.Warn("waiting for redis", slog.Int("attempt", attempt), slog.Any("error", pingErr))
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(1 * time.Second):
		}
	}
	return pingErr
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			return parsed
		}
	}
	return fallback
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if parsed, err := time.ParseDuration(v); err == nil {
			return parsed
		}
	}
	return fallback
}
