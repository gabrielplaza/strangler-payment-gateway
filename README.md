# Strangler Fig & Payment Gateway

Projeto de referência demonstrando a migração gradual de um monólito legado (PHP) para microsserviços em Go usando o padrão **Strangler Fig**, **Clean Architecture**, **DDD**, **Transactional Outbox** e **Idempotência com Redis**.

## Arquitetura (Strangler Fig)

```mermaid
flowchart LR
    Client[Cliente / Checkout] --> GW[API Gateway / Nginx]

    GW -- "/api/v1/orders (legado)" --> PHP[Legacy PHP Monolith]
    GW -- "/api/v1/payments (novo)" --> GO[Go Payment Service]

    GO -- "1. Verifica/Trava Idempotency-Key" --> Redis[(Redis)]
    GO -- "2. Transação ACID (payments + outbox)" --> MySQL[(MySQL 8)]
    Worker[Go Outbox Relay Worker] -- "3. Polling / Skip Locked" --> MySQL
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
├── infra/
│   └── nginx/
│       └── nginx.conf
├── legacy-php/
│   └── index.php
├── payment-service/
│   ├── migrations/
│   │   └── 001_init.sql
│   └── internal/
│       └── domain/
│           ├── entity/
│           ├── repository/
│           └── service/
└── docker-compose.yml
```

## Decisões Arquiteturais

- [ADR-001: Uso do padrão Transactional Outbox](docs/adr/ADR-001-transactional-outbox.md)

## Contratos

- **REST (OpenAPI 3.0):** [docs/api/openapi.yaml](docs/api/openapi.yaml)
- **Eventos (AsyncAPI 2.6):** [docs/api/asyncapi.yaml](docs/api/asyncapi.yaml)

## Como subir a infraestrutura local

```bash
docker compose up -d
```

Rotas no Gateway (`http://localhost:8080`):
- `GET /api/v1/orders` -> Roteado para o monólito legado PHP.
- `POST /api/v1/payments/authorize` -> Roteado para o novo microsserviço em Go (quando ativo na porta `8081`).
