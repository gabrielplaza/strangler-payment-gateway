FROM golang:1.24-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /payment-api ./cmd/api

FROM alpine:3.21

RUN apk --no-cache add ca-certificates wget

WORKDIR /app
COPY --from=builder /payment-api /app/payment-api

EXPOSE 8081

ENTRYPOINT ["/app/payment-api"]
