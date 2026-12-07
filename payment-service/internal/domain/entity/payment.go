package entity

import (
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrInvalidOrderID        = errors.New("order_id is required")
	ErrInvalidCustomerID     = errors.New("customer_id is required")
	ErrInvalidAmount         = errors.New("amount_cents must be greater than zero")
	ErrInvalidCurrency       = errors.New("currency must be a 3-letter ISO code")
	ErrInvalidPaymentMethod  = errors.New("invalid payment method")
	ErrInvalidIdempotencyKey = errors.New("idempotency_key is required")
	ErrInvalidTransition     = errors.New("invalid payment status transition")
)

type PaymentStatus string

const (
	PaymentStatusPending    PaymentStatus = "PENDING"
	PaymentStatusAuthorized PaymentStatus = "AUTHORIZED"
	PaymentStatusDeclined   PaymentStatus = "DECLINED"
)

type PaymentMethod string

const (
	PaymentMethodCreditCard PaymentMethod = "CREDIT_CARD"
	PaymentMethodPix        PaymentMethod = "PIX"
	PaymentMethodBoleto     PaymentMethod = "BOLETO"
)

func (m PaymentMethod) IsValid() bool {
	switch m {
	case PaymentMethodCreditCard, PaymentMethodPix, PaymentMethodBoleto:
		return true
	default:
		return false
	}
}

// Money representa um valor monetário em centavos para evitar imprecisão de ponto flutuante.
type Money struct {
	AmountCents int64
	Currency    string
}

func NewMoney(amountCents int64, currency string) (Money, error) {
	if amountCents <= 0 {
		return Money{}, ErrInvalidAmount
	}
	cur := strings.ToUpper(strings.TrimSpace(currency))
	if len(cur) != 3 {
		return Money{}, ErrInvalidCurrency
	}
	return Money{
		AmountCents: amountCents,
		Currency:    cur,
	}, nil
}

// Payment é o Aggregate Root do domínio de autorização de pagamentos.
type Payment struct {
	ID             string
	OrderID        string
	CustomerID     string
	Money          Money
	Method         PaymentMethod
	Status         PaymentStatus
	DeclineReason  string
	IdempotencyKey string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func NewPayment(orderID, customerID string, money Money, method PaymentMethod, idempotencyKey string) (*Payment, error) {
	if strings.TrimSpace(orderID) == "" {
		return nil, ErrInvalidOrderID
	}
	if strings.TrimSpace(customerID) == "" {
		return nil, ErrInvalidCustomerID
	}
	if !method.IsValid() {
		return nil, ErrInvalidPaymentMethod
	}
	if strings.TrimSpace(idempotencyKey) == "" {
		return nil, ErrInvalidIdempotencyKey
	}

	now := time.Now().UTC()
	return &Payment{
		ID:             newUUIDv4(),
		OrderID:        strings.TrimSpace(orderID),
		CustomerID:     strings.TrimSpace(customerID),
		Money:          money,
		Method:         method,
		Status:         PaymentStatusPending,
		IdempotencyKey: strings.TrimSpace(idempotencyKey),
		CreatedAt:      now,
		UpdatedAt:      now,
	}, nil
}

func (p *Payment) Authorize() error {
	if p.Status != PaymentStatusPending {
		return fmt.Errorf("%w: cannot authorize payment in status %s", ErrInvalidTransition, p.Status)
	}
	p.Status = PaymentStatusAuthorized
	p.DeclineReason = ""
	p.UpdatedAt = time.Now().UTC()
	return nil
}

func (p *Payment) Decline(reason string) error {
	if p.Status != PaymentStatusPending {
		return fmt.Errorf("%w: cannot decline payment in status %s", ErrInvalidTransition, p.Status)
	}
	if strings.TrimSpace(reason) == "" {
		reason = "declined by gateway"
	}
	p.Status = PaymentStatusDeclined
	p.DeclineReason = strings.TrimSpace(reason)
	p.UpdatedAt = time.Now().UTC()
	return nil
}

func newUUIDv4() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
