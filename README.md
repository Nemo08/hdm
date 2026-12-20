# Historical Data Model (HDM)

HDM — local-first система для исследования исторических данных:
люди, события, места, время и взаимосвязи между ними.
Генеалогия — частный случай, не определяющий архитектуру.

Проект находится на стадии pre-alpha, этап Stage 0 — техническое прототипирование.

## Текущее состояние

Реализовано (DEV-001):

- каркас Go-модуля: `cmd/hdm`, `internal/domain`;
- Domain Core:
  - `internal/domain/identity` — внутренний идентификатор на основе UUIDv7 (RFC 9562);
  - `internal/domain/domainerrors` — минимальный механизм доменных ошибок;
- тесты идентификаторов и доменных ошибок,
  проверка независимости Domain Core от инфраструктуры.

Не реализовано: семантическая модель (CIDOC CRM), временная и пространственная
модели, Layer и Project, импорт GEDCOM, Application Layer и публичный API.

## Сборка и проверка

```bash
go build ./...
go test ./...
go vet ./...
golangci-lint run ./...
```

## Документация

- [docs/process/development-lifecycle.md](docs/process/development-lifecycle.md) — процесс разработки и управления документацией;
- [docs/process/quick-reference.md](docs/process/quick-reference.md) — краткая инструкция по процессу;
- [docs/open-questions.md](docs/open-questions.md) — реестр открытых вопросов;
- [docs/hdm-pre-adr-v0.10.md](docs/hdm-pre-adr-v0.10.md) — исторический архитектурный драфт;
- [docs/technical-design/dev-001-project-skeleton-domain-core.md](docs/technical-design/dev-001-project-skeleton-domain-core.md) — техническое задание текущей задачи;
- [AGENTS.md](AGENTS.md) — правила для AI Coding Agent.