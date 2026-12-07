# ADR-001: Transactional Outbox para Publicação de Eventos de Pagamento

- **Status:** Aceita
- **Data:** 2026-12-07
- **Contexto:** Durante a extração do fluxo crítico de autorização de pagamento do monólito PHP para o microsserviço em Go, precisamos persistir o estado do pagamento no MySQL e notificar sistemas downstream (Antifraude, ERP/Pedidos) via Kafka.

## Problema

Publicar diretamente no Kafka dentro ou logo após uma transação no MySQL cria o problema de **dual-write** (escrita dupla não atômica):

1. Se o commit no MySQL ocorrer e a publicação no Kafka falhar (queda de rede ou broker indisponível), o pagamento fica aprovado no banco sem notificar os consumidores.
2. Se publicarmos no Kafka antes do commit e o banco fizer rollback, consumidores processam um pagamento inexistente.
3. Transações distribuídas (2PC/XA) entre MySQL e Kafka não são suportadas nativamente e degradam latência e disponibilidade.

## Decisão

Adotar o padrão **Transactional Outbox**:

1. Na mesma transação ACID no MySQL que grava o registro em `payments`, o caso de uso grava o evento correspondente na tabela `outbox_events` (`PENDING`).
2. Um worker dedicado em Go (utilizando goroutines e `SELECT ... FOR UPDATE SKIP LOCKED`) lê lotes pendentes da tabela `outbox_events`, publica no tópico Kafka `payments.events` com o `payment_id` como partition key e marca o registro como `PUBLISHED`.
3. A entrega garantida é **at-least-once**. Consumidores devem ser idempotentes usando o `event_id`.

## Consequências

- **Positivas:**
  - Consistência garantida entre estado persistido e eventos emitidos sem 2PC.
  - Resiliência a indisponibilidades temporárias do broker Kafka.
  - Rastreabilidade auditável dos eventos gerados por cada transação.
- **Negativas / Trade-offs:**
  - Introduz **consistência eventual** (latência de milissegundos/segundos do relay worker entre o commit e a entrega no Kafka).
  - Requer política de retenção/limpeza periódica da tabela `outbox_events` e índice adequado em `(status, created_at)`.
