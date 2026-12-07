package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/domain/entity"
	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/domain/repository"
	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/domain/service"
	"github.com/gabrielplaza/strangler-payment-gateway/payment-service/internal/usecase"
)

type Handler struct {
	authorizeUC *usecase.AuthorizePaymentUseCase
	getUC       *usecase.GetPaymentUseCase
	logger      *slog.Logger
}

func NewHandler(
	authorizeUC *usecase.AuthorizePaymentUseCase,
	getUC *usecase.GetPaymentUseCase,
	logger *slog.Logger,
) *Handler {
	return &Handler{
		authorizeUC: authorizeUC,
		getUC:       getUC,
		logger:      logger,
	}
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", h.health)
	mux.HandleFunc("POST /api/v1/payments/authorize", h.authorizePayment)
	mux.HandleFunc("GET /api/v1/payments/{id}", h.getPayment)

	return h.withMiddleware(mux)
}

type authorizeRequest struct {
	OrderID       string `json:"order_id"`
	CustomerID    string `json:"customer_id"`
	AmountCents   int64  `json:"amount_cents"`
	Currency      string `json:"currency"`
	PaymentMethod string `json:"payment_method"`
}

type errorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"service": "go-payment-service",
	})
}

func (h *Handler) authorizePayment(w http.ResponseWriter, r *http.Request) {
	idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idempotencyKey == "" {
		writeError(w, http.StatusBadRequest, "MISSING_IDEMPOTENCY_KEY", "Idempotency-Key header is required")
		return
	}

	var req authorizeRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "invalid request payload")
		return
	}

	out, err := h.authorizeUC.Execute(r.Context(), usecase.AuthorizePaymentInput{
		OrderID:        req.OrderID,
		CustomerID:     req.CustomerID,
		AmountCents:    req.AmountCents,
		Currency:       req.Currency,
		PaymentMethod:  req.PaymentMethod,
		IdempotencyKey: idempotencyKey,
	})
	if err != nil {
		h.handleUseCaseError(w, err)
		return
	}

	if out.FromIdempotencyCache {
		w.Header().Set("X-Idempotency-Replayed", "true")
	}
	writeJSON(w, out.StatusCode, out.Payment)
}

func (h *Handler) getPayment(w http.ResponseWriter, r *http.Request) {
	paymentID := r.PathValue("id")
	out, err := h.getUC.Execute(r.Context(), paymentID)
	if err != nil {
		h.handleUseCaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) handleUseCaseError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, entity.ErrInvalidOrderID),
		errors.Is(err, entity.ErrInvalidCustomerID),
		errors.Is(err, entity.ErrInvalidAmount),
		errors.Is(err, entity.ErrInvalidCurrency),
		errors.Is(err, entity.ErrInvalidPaymentMethod),
		errors.Is(err, entity.ErrInvalidIdempotencyKey):
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	case errors.Is(err, service.ErrIdempotencyLockHeld):
		writeError(w, http.StatusConflict, "IDEMPOTENCY_CONFLICT", err.Error())
	case errors.Is(err, repository.ErrPaymentNotFound):
		writeError(w, http.StatusNotFound, "PAYMENT_NOT_FOUND", err.Error())
	default:
		h.logger.Error("unexpected error handling request", slog.Any("error", err))
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
	}
}

func (h *Handler) withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Idempotency-Key")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)

		h.logger.Info("http request",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Duration("duration", time.Since(start)),
		)
	})
}

func writeJSON(w http.ResponseWriter, statusCode int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, statusCode int, code, message string) {
	writeJSON(w, statusCode, errorResponse{
		Code:    code,
		Message: message,
	})
}
