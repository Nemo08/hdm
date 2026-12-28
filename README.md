# Historical Data Model (HDM)

HDM — local-first система для исследования исторических данных, времени, пространства и взаимосвязей между ними. Проект находится на ранней стадии разработки (pre-alpha); основной язык backend — Go, основной язык документации — русский.

## Доменное ядро: LAYER v1

Пакет `internal/domain/layer` реализует автономный локальный слой формата `format_version = 1`:

- `Decode(io.Reader) (*Layer, error)` и `Encode(io.Writer, *Layer) error` обеспечивают lossless JSON round-trip: сохраняются неизвестные поля на любом уровне, неизвестные строковые значения и исходный порядок всех массивов.
- `(*Layer).Validate() ValidationResult` возвращает трёхзначный результат: `Valid` (`IsValid() == true`), `Invalid` (есть `Errors`) или `Warning` (есть `Warnings`, `IsValid() == false`). Ошибки проверяются через `errors.Is` / `errors.As` и `domainerrors`.
- При `format_version > 1` слой помечается `ReadOnly = true`, а `Encode` отказывается от перезаписи (`ErrReadOnly`).

### Ограничения формата v1

- Слой автономен: межслойные ссылки по ID запрещены; `from`, `to`, `object_id` и рекурсивно все `Citation.source_id` указывают только на существующие объекты этого слоя.
- Не используются CIDOC CRM, OWL, RDF, GeoSPARQL, FRBR, числовые вероятности (0..100%), RRULE, абстрактные интерфейсы/DI «на будущее» и лишние слои обёрток.
- Идентификаторы — валидные UUIDv7, уникальные внутри слоя.
- Время задаётся строковыми границами `Bound.at` (`^-?\d{4,9}(-\d{2})?(-\d{2})?$`, год не 0) с календарями `G` и `J`; для неизвестного календаря календарная проверка дней и хронологическое сравнение отключены.
- Геометрия соответствует профилю RFC 7946 (`[lon, lat]`), пустые массивы и вырожденные геометрии запрещены.
- Граф проверяет направления, самоссылки и `directed`; циклы `part_of` на пересекающихся периодах дают `Invalid`, несопоставимые даты и открытые границы — `Warning`.

## Структура

- `internal/domain/layer/` — доменное ядро формата LAYER v1 (`layer.go`, `codec.go`, `validate.go`, `temporal.go`, `geo.go`, `graph.go`, `layer_test.go`).
- `internal/domain/identity/` — проверка UUIDv7.
- `internal/domain/domainerrors/` — доменные коды ошибок.
- `docs/hdm-pre-adr-v0.10.md` — архивный драфт; не источник требований для текущей реализации.

## Проверки

```sh
gofmt -l .
go test ./...
go vet ./...
golangci-lint run ./...
```

Подробные правила работы с репозиторием приведены в [AGENTS.md](AGENTS.md) и [CODING_STYLE.md](CODING_STYLE.md).
