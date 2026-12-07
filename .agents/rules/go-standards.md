# Padrões do Projeto — Strangler Fig Payment Gateway

- **Arquitetura:** Seguir estritamente Clean Architecture + DDD (`internal/domain` sem dependências de frameworks externos, `internal/usecase` orquestrando regras de aplicação, `internal/infra` com adaptadores MySQL, Redis, Kafka e HTTP).
- **Confiabilidade:** Persistir pagamentos e eventos `outbox_events` na mesma transação ACID; proteger endpoints mutáveis com `Idempotency-Key` no Redis.
- **Qualidade e Testes:** Sempre executar `/usr/local/go/bin/go test ./...` (ou `go test ./...`) no diretório `payment-service` após alterações em código Go.
- **Git & Commits:** Usar **Conventional Commits** (`feat:`, `fix:`, `docs:`, `chore:`, `refactor:`, `test:`) com commits atômicos e focados por responsabilidade.
