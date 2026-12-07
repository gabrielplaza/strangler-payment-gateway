# Strangler Fig & Payment Gateway

Projeto de referência demonstrando a migração gradual de um monólito legado (PHP) para microsserviços em Go usando o padrão **Strangler Fig**, **Clean Architecture**, **DDD**, **Transactional Outbox**, **Idempotência com Redis** e um painel interativo em **Vue 3 + TypeScript**.

## Arquitetura (Strangler Fig)

```mermaid
flowchart LR
    Client[Frontend Vue 3 / Cliente] --> GW[API Gateway / Nginx :8080]

    GW -- "/" --> Vue[Vue 3 + TypeScript]
    GW -- "/api/v1/orders (legado)" --> PHP[Legacy PHP Monolith]
    GW -- "/api/v1/payments (novo)" --> GO[Go Payment Service]

    GO -- "1. Verifica/Trava Idempotency-Key" --> Redis[(Redis)]
    GO -- "2. Transação ACID (payments + outbox)" --> MySQL[(MySQL 8)]
    Worker[Go Outbox Relay Worker] -- "3. Polling Outbox" --> MySQL
    Worker -- "4. Publica Evento" --> Kafka[(Kafka / Redpanda)]
    Kafka --> Fraud[Antifraude / Consumidores]
```

## Estrutura do Projeto

```text
strangler-payment-gateway/
├── docs/
│   ├── adr/
│   │   └── ADR-001-transactional-outbox.md
│   └── api/
│       ├── openapi.yaml
│       └── asyncapi.yaml
├── frontend-vue/
│   ├── src/
│   │   ├── App.vue
│   │   ├── main.ts
│   │   └── style.css
│   └── Dockerfile
├── infra/
│   └── nginx/
│       └── nginx.conf
├── legacy-php/
│   └── index.php
├── payment-service/
│   ├── cmd/api/
│   │   └── main.go
│   ├── migrations/
│   │   └── 001_init.sql
│   ├── internal/
│   │   ├── domain/
│   │   ├── usecase/
│   │   ├── worker/
│   │   └── infra/
│   │       ├── http/
│   │       ├── kafka/
│   │       ├── mysql/
│   │       └── redis/
│   └── Dockerfile
└── docker-compose.yml
```

## Decisões Arquiteturais

- [ADR-001: Uso do padrão Transactional Outbox](docs/adr/ADR-001-transactional-outbox.md)

## Contratos

- **REST (OpenAPI 3.0):** [docs/api/openapi.yaml](docs/api/openapi.yaml)
- **Eventos (AsyncAPI 2.6):** [docs/api/asyncapi.yaml](docs/api/asyncapi.yaml)

## Como subir a stack completa

```bash
docker compose up -d --build
```

Acesse via API Gateway (`http://localhost:8080`):
- **`/`** → Painel interativo em **Vue 3 + TypeScript** para testar o Strangler Fig e reenvio de `Idempotency-Key`.
- **`GET / POST /api/v1/orders`** → Roteado para o monólito legado **PHP 8.3**.
- **`POST /api/v1/payments/authorize`** e **`GET /api/v1/payments/{id}`** → Roteado para o novo microsserviço em **Go**.

## Testes locais

```bash
cd payment-service && go test -v ./...
```
