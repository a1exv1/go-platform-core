# 0011. Запрет gRPC-экспортёров OTLP в archtest и depguard

Статус: принято (по итогам разбора пакета с пользователем) · 2026-12-17

**Перенесено** в [go-platform-otelx](https://github.com/a1exv1/go-platform-otelx/blob/main/docs/adr/0003-archtest-grpc-exporters.md) как ADR 0003 вместе с пакетом `otelx` ([ADR 0014](0014-otelx-extracted-to-own-module.md)). Текст ниже — история `core` v0.1.0, в `core` решение больше не действует.

Уточняет [ADR 0002](0002-grpc-via-otlptracehttp.md).

## Контекст

ADR 0002 разрешает gRPC в графе `otelx` только транзитивно через `otlptracehttp`. Обе защиты пропускали `otlptracegrpc`:

- в `internal/archtest` список разрешённых импортёров gRPC содержал префикс `go.opentelemetry.io/otel/exporters/otlp/otlptrace/`, под который попадает и `otlptracegrpc`;
- depguard запрещал `google.golang.org/grpc` и `autoexport`, но не сами gRPC-экспортёры.

Проверено на копии репозитория с импортом `otlptracegrpc` в `otelx`: `archtest` — `ok`, `golangci-lint` — без замечаний depguard, в графе `otelx` 66 пакетов `google.golang.org/grpc`.

Отдельное наблюдение: при пустом импорте (`import _ "..."`) замечание depguard скрывалось замечанием revive `blank-imports` на той же строке (`uniq-by-line` golangci-lint). Проверка повторена с именованным импортом.

## Решения

1. В archtest префикс сужен до `go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp/`.
2. В depguard (правило `platform`) запрещены `otlptracegrpc`, `otlpmetricgrpc`, `otlploggrpc`. Соглашения платформы обновлены (core и template).
3. Если пакета `otelx` нет, `TestGRPCOnlyViaOTLPTrace` падает, а не пропускается: иначе переименование пакета молча отключило бы проверку.
4. `go list -deps` выполняется один раз на пакет тестов (`sync.OnceValues`).

## Проверено

На той же копии после изменений: `TestGRPCOnlyViaOTLPTrace` падает с `otlptracegrpc импортирует gRPC`, depguard — `import '.../otlptracegrpc' is not allowed from list 'platform'`. Со старым `.golangci.yml` — 0 замечаний. В репозитории `go test -race ./...` и `golangci-lint run ./...` чистые.
