# Strangler Fig & Payment Gateway

Projeto de referência demonstrando a migração gradual de um monólito legado (**PHP 8.3**) para um microsserviço em **Go (Golang)** usando o padrão **Strangler Fig**, **Clean Architecture**, **DDD**, **Transactional Outbox**, **Idempotência com Redis** e um painel interativo em **Vue 3 + TypeScript**.

---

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

### Como cada peça funciona

1. **API Gateway (`infra/nginx/nginx.conf`) — Porta `8080`**
   - Ponto único de entrada. Roteia `/` para o frontend Vue 3, `/api/v1/orders` para o monólito legado PHP e `/api/v1/payments` para o novo microsserviço em Go.
2. **Monólito Legado (`legacy-php/index.php`) — Porta `8082`**
   - Simula o sistema antigo em PHP 8.3 que continua responsável pelo cadastro e listagem de pedidos (`GET/POST /api/v1/orders`).
3. **Microsserviço de Pagamentos (`payment-service/`) — Porta `8081`**
   - **`internal/domain`**: Entidades (`Payment`, `OutboxEvent`), Value Object (`Money`), regras de transição de estado (`PENDING` → `AUTHORIZED` / `DECLINED`) e interfaces de repositório/idempotência — sem dependência de frameworks.
   - **`internal/usecase`**: Casos de uso (`AuthorizePaymentUseCase` e `GetPaymentUseCase`) que orquestram a trava de idempotência no Redis, a política antifraude e a gravação atômica do pagamento + evento de outbox.
   - **`internal/infra/mysql`**: Repositórios MySQL garantindo que `payments` e `outbox_events` sejam gravados na **mesma transação ACID**.
   - **`internal/infra/redis`**: `IdempotencyStore` usando `SETNX` para evitar cobranças duplicadas em retentativas com a mesma `Idempotency-Key`.
   - **`internal/worker` + `internal/infra/kafka`**: `OutboxRelay` rodando em background (goroutine) que lê eventos `PENDING` no MySQL e publica no tópico `payments.events` do Redpanda/Kafka.
   - **`internal/infra/http` + `cmd/api/main.go`**: API REST (`net/http`), logs estruturados (`log/slog`) e *graceful shutdown*.
4. **Frontend (`frontend-vue/`)**
   - Painel em **Vue 3 + TypeScript + Vite** que consome exclusivamente o API Gateway (`:8080`) para demonstrar criação de pedidos no legado, autorização de pagamentos no Go, simulação de antifraude e replay de idempotência.

---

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

---

## Decisões Arquiteturais e Contratos

- **ADR-001:** [Uso do padrão Transactional Outbox](docs/adr/ADR-001-transactional-outbox.md)
- **REST (OpenAPI 3.0):** [docs/api/openapi.yaml](docs/api/openapi.yaml)
- **Eventos (AsyncAPI 2.6):** [docs/api/asyncapi.yaml](docs/api/asyncapi.yaml)

---

## Tutorial: Como rodar e testar tudo passo a passo

### 1. Executar os testes unitários em Go

Os testes cobrem o domínio (`entity`), os casos de uso (`usecase`), o worker (`worker`) e os handlers HTTP (`infra/http`) usando dublês em memória:

```bash
cd payment-service
go test -v ./...
```

### 2. Subir toda a infraestrutura com Docker Compose

Na raiz do repositório:

```bash
docker compose up -d --build
```

Verifique se todos os containers estão ativos (`healthy` / `running`):

```bash
docker compose ps
```

Para acompanhar os logs do serviço Go e do **Outbox Relay Worker** em tempo real:

```bash
docker compose logs -f payment-service
```

### 3. Validar os Health Checks

```bash
curl -i http://localhost:8080/health   # API Gateway (Nginx)
curl -i http://localhost:8081/health   # Go Payment Service
curl -i http://localhost:8082/health   # Monólito Legado PHP
```

### 4. Testar o fluxo completo pelo Painel Vue 3

Acesse **`http://localhost:8080`** no navegador e acompanhe a seção **Tráfego no API Gateway (Strangler Fig Log)**:

1. **Criar Pedido no Legado (PHP):** clique em **Criar Pedido no Legado** → a requisição vai para `POST /api/v1/orders` (`HTTP 201`) e preenche o formulário de pagamento.
2. **Autorizar Pagamento (Go):** clique em **Autorizar / Reenviar com mesma chave** → vai para `POST /api/v1/payments/authorize` (`HTTP 201`, status `AUTHORIZED`).
3. **Provar Idempotência (Redis):** sem gerar nova chave, clique novamente no mesmo botão → retorna **`HTTP 200`** com o mesmo `payment_id` e a tag `X-Idempotency-Replayed: true (Redis)`.
4. **Simular Antifraude (`DECLINED`):** clique em **Simular Antifraude (Decline)** (`cust-blocked`) e envie → retorna status `DECLINED`.

### 5. Testar via `curl` (opcional)

```bash
# Erro 400 esperado quando falta o header Idempotency-Key
curl -i -X POST http://localhost:8080/api/v1/payments/authorize \
  -H "Content-Type: application/json" \
  -d '{"order_id":"ord-1","customer_id":"cust-1","amount_cents":1000,"currency":"BRL","payment_method":"PIX"}'

# Consultar um pagamento existente pelo ID
curl -i http://localhost:8080/api/v1/payments/<PAYMENT_ID>
```

### 6. Inspecionar os dados no MySQL, Redis e Kafka (Redpanda)

**MySQL (`payments` + `outbox_events`):**
```bash
docker exec -it payment-mysql mysql -uapp -papp payments_db -e "
SELECT id, order_id, customer_id, amount_cents, status, idempotency_key FROM payments;
SELECT id, event_type, aggregate_id, status, attempts, published_at FROM outbox_events;
"
```

**Redis (chaves de idempotência em cache):**
```bash
docker exec -it payment-redis redis-cli KEYS "idempotency:*"
```

**Kafka / Redpanda (eventos publicados pelo Outbox Worker):**
```bash
docker exec -it payment-kafka rpk topic consume payments.events --num 5
```
