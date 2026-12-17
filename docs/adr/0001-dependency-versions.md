# 0001. Проверенные версии зависимостей и инструментов

Статус: принято · 2026-12-16

## Контекст

Соглашения требуют сверять версии с первоисточником, а не брать их из спецификации. В спецификации `core` указаны ориентиры: OTel Go v1.47.x и golangci-lint v2.16.x.

## Что проверено 2026-12-16

Источники: Go module proxy (`go list -m -versions`), GitHub releases, `https://go.dev/dl/?mode=json`, `go doc` по скачанным модулям. Сборка-проверка выполнена с `go 1.26` в `go.mod`.

| Зависимость | Версия | Дата релиза | Примечание |
|---|---|---|---|
| Go | 1.27.5 (текущая), 1.26.12 (N-1) | — | директива `go 1.26` |
| `go.opentelemetry.io/otel`, `sdk`, `sdk/metric`, `otlptracehttp`, `otlpmetrichttp` | **v1.48.0** | 2026-12-03 | новее ориентира v1.47.x, ломающих изменений для нашего API нет; сборка прошла |
| `go.opentelemetry.io/otel/exporters/prometheus` | v0.70.0 | 2026-12-03 | |
| `go.opentelemetry.io/contrib/instrumentation/runtime` | v0.73.0 | 2026-12-05 | `Start(WithMeterProvider(...))` |
| `go.opentelemetry.io/otel/semconv` | v1.45.0 | в составе otel v1.48.0 | та же версия, что использует `sdk/resource` |
| `github.com/prometheus/client_golang` | v1.25.0 | 2026-10-08 | `prometheus.NewRegistry`, `collectors.NewProcessCollector`, `promhttp.HandlerFor` |
| `github.com/prometheus/otlptranslator` | v1.0.0 | — | новая **прямая** зависимость, см. ниже |
| `github.com/caarlos0/env/v11` | v11.4.2 | 2026-11-02 | v12 не существует; `ParseAsWithOptions`, `Options{Prefix, Environment}` |
| `golang.org/x/net` (транзитивная) | **v0.64.0** | — | поднята явно: в v0.63.0 уязвимость GO-2026-7051 (IDNA, net/http), достижимая из `otelx` |
| golangci-lint | v2.16.0 | 2026-12-09 | последний релиз |
| `github.com/go-task/task/v3` | v3.55.0 | — | в `go.tool.mod` |
| `gotest.tools/gotestsum` | v1.13.0 | — | в `go.tool.mod` |
| `golang.org/x/vuln` (govulncheck) | v1.11.0 | — | в `go.tool.mod` |

## Решения

- **OTel v1.48.0 вместо v1.47.x.** Это последний стабильный релиз, совместимый с `go 1.26`.
- **`slog.NewMultiHandler` есть в Go 1.26**: сборка с `go 1.26` проходит, так что `logx.WithHandler` реализуется на stdlib.
- **Трансляция имён Prometheus задаётся явно**: `prometheus.WithTranslationStrategy(otlptranslator.UnderscoreEscapingWithSuffixes)`. Это значение по умолчанию экспортёра, но спецификация требует зафиксировать его в коде. Тип опции лежит в `github.com/prometheus/otlptranslator`, поэтому модуль становится прямой зависимостью `otelx`. Он уже приходит транзитивно через экспортёр, нового кода в бинаре нет.
- **Process-детектор без аргументов командной строки.** `resource.WithProcess()` включает `process.command_args` (это предупреждение есть в godoc), поэтому детекторы перечисляются по одному: `WithProcessPID`, `WithProcessExecutableName`, `WithProcessExecutablePath`, `WithProcessOwner`, `WithProcessRuntimeName`, `WithProcessRuntimeVersion`, `WithProcessRuntimeDescription`.
- **Resource собирается без `resource.Default()`**, через `resource.New` с `WithSchemaURL(semconv.SchemaURL)` из semconv v1.45.0. Это та же версия, что внутри `sdk/resource`, поэтому конфликта schema URL нет.
- **gofumpt и goimports** не закрепляются в `go.tool.mod`: они встроены в golangci-lint v2 как форматтеры.
- Расхождение с анти-целью «без gRPC» описано отдельно в [ADR 0002](0002-grpc-via-otlptracehttp.md).
