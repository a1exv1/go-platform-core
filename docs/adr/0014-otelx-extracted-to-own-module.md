# 0014. `otelx` вынесен в модуль go-platform-otelx, ядро без технологий

Статус: принято · 2026-12-18

Основание: ADR 0006 репозитория `go-platform-template` («Границы модулей: ядро без технологий, каждая технология — в своём модуле»). Отступление от [спецификации](../superpowers/specs/2026-12-16-platform-core-design.md): в ней `otelx` — шестой пакет `core`.

## Контекст

На `core` v0.1.0 11 из 12 прямых требований `go.mod` были нужны только `otelx`: 34 внешних модуля, включая gRPC и protobuf. Через MVS они становились минимальными версиями для любого потребителя `core`, даже если он импортировал только `lifecycle`. Пример полного сервиса в тестах `lifecycle` импортировал `otelx`, поэтому эти модули попадали и в `go.sum` потребителя.

## Решения

1. **Пакет `otelx` перенесён в модуль `github.com/a1exv1/go-platform-otelx`** (пакет в корне модуля) без изменений API. Туда же перенесены его тесты, `testdata`, раздел README про `OTEL_*`, пример полного сервиса из `lifecycle/example_app_test.go` и ADR [0002](0002-grpc-via-otlptracehttp.md), [0010](0010-otelx-schema-conflict-and-error-log.md), [0011](0011-archtest-grpc-exporters.md) (полным текстом, там это ADR 0001–0003). В `core` эти ADR остаются с пометкой о переносе: на них ссылается раздел `[0.1.0]` CHANGELOG. ADR [0001](0001-dependency-versions.md) и [0012](0012-review-2026-12-17.md) касаются и других пакетов, поэтому не делятся и остаются в `core`.
2. **В `core` остаётся компилируемый пример сервиса без телеметрии** — `Example_service` в `lifecycle/example_service_test.go` (`config`, `buildinfo`, `logx`, `health`, `lifecycle`). Тесты ядра не импортируют модули технологий.
3. **Прямые требования `core`** — только `github.com/caarlos0/env/v11` и `go.opentelemetry.io/otel/trace`. Косвенные — `github.com/cespare/xxhash/v2` и `go.opentelemetry.io/otel`. `go.sum` — 16 строк вместо 93.
4. **`internal/archtest`** проверяет:
   - что есть все пять пакетов ядра и нет новых (новый пакет требует явного решения о направлении импортов);
   - направление импортов: `logx` → `buildinfo`, остальные пакеты ядра друг от друга не зависят;
   - граф пакетов, включая тестовые (`go list -deps -test`): нет gRPC, protobuf, genproto, grpc-gateway, OTel SDK (`go.opentelemetry.io/otel/sdk*`), экспортёров, `contrib`, `proto/otlp`, `github.com/prometheus/*` и других модулей платформы. Исключение для gRPC убрано;
   - граф модулей (`go list -m all`): те же запреты плюс точный список разрешённых модулей. Новый модуль в графе роняет тест.
5. **Правило depguard `local-otelx`** удалено из `.golangci.local.yml`.

## Граф модулей `core` после выноса

`go list -m all` (2026-12-18, go1.27.5):

```
github.com/a1exv1/go-platform-core
github.com/caarlos0/env/v11 v11.4.2
github.com/cespare/xxhash/v2 v2.3.0
github.com/go-logr/logr v1.4.4
github.com/go-logr/stdr v1.2.2
github.com/google/go-cmp v0.7.0
github.com/stretchr/testify v1.12.1
go.opentelemetry.io/auto/sdk v1.2.2
go.opentelemetry.io/otel v1.48.0
go.opentelemetry.io/otel/log v1.48.0
go.opentelemetry.io/otel/metric v1.48.0
go.opentelemetry.io/otel/trace v1.48.0
go.yaml.in/yaml/v3 v3.0.6
```

Решение по каждому модулю:

| Модуль | Откуда | Решение |
|---|---|---|
| `caarlos0/env/v11` | прямое требование (`config`) | разрешён |
| `otel/trace` | прямое требование (`logx`, `trace_id`) | разрешён |
| `otel` | требование `otel/trace`, пакеты `attribute`, `codes`, `semconv` в графе `logx` | разрешён |
| `cespare/xxhash/v2` | требование `otel` | разрешён |
| `otel/metric`, `otel/log` | требования из `go.mod` `otel` и `otel/trace`; стабильный API, не SDK | разрешены, в граф пакетов не входят |
| `go.opentelemetry.io/auto/sdk` | требование `otel/trace` (автоинструментирование eBPF); не путать с `go.opentelemetry.io/otel/sdk` | разрешён, в граф пакетов не входит |
| `go-logr/logr`, `go-logr/stdr` | требования `otel` | разрешены, в граф пакетов не входят |
| `google/go-cmp`, `stretchr/testify`, `go.yaml.in/yaml/v3` | тестовые требования из `go.mod` зависимостей | разрешены, в граф пакетов не входят |

Тяжёлого через `otel/trace` не приходит: это мелкие API-модули OTel и тестовые утилиты из чужих `go.mod`. Довода против импорта `otel/trace` в `logx` замер не дал.

## Замер на потребителе

Повтор эксперимента из исследования направления платформы (`go-platform-template`, `docs/research/2026-12-18-platform-direction/notes/module-boundaries.md`): временные модули с `replace` на локальный `core`, `go mod tidy`, go1.27.5. Модули удалены после замера.

| Потребитель импортирует | `go.mod` (косвенные) | `go.sum`, строк (модулей) | `go list -m all` | Модулей в бинаре | gRPC v1.83.0 потребителя |
|---|---|---|---|---|---|
| только `lifecycle`, `core` v0.1.0 | 0 | 74 (37) | 39 | 2 | поднят до v1.85.0 |
| только `lifecycle`, после выноса | 0 | 8 (4) | 6 | 2 (свой и `core`) | остаётся v1.83.0 |

- `go.sum` содержит только модули самого `core`: `caarlos0/env`, `xxhash`, `otel`, `otel/trace`. Они нужны, потому что `go mod tidy` загружает и тесты импортируемых пакетов, а пример в тестах `lifecycle` использует `config` и `logx`. Чужих модулей нет.
- `go list -m all`: потребитель, `core` и четыре модуля из `go.mod` `core`. Это граница, ниже которой без деления ядра по пакетам не опуститься; ожидание задания «только потребитель и `core`» достижимо только для ядра без внешних зависимостей, а ADR 0006 шаблона оставляет `env` и `otel/trace`.
- Потребитель с собственным требованием `google.golang.org/grpc v1.83.0`: после `go mod tidy` выбранная версия — v1.83.0, требование не переписано.

Для опубликованной версии в `go.sum` добавятся две строки самого `core`.

## Проверено

- `task lint test tidy-check vuln`: 0 замечаний, все пакеты `ok`, `No vulnerabilities found`.
- Отрицательная проверка: тест в `lifecycle` с импортом `google.golang.org/grpc` роняет `TestNoForbiddenPackages` (`lifecycle_test [...lifecycle.test] транзитивно зависит от google.golang.org/grpc`) и `TestModuleGraph` (`в графе модулей core есть запрещённый google.golang.org/grpc`). Изменение откатано.

## Последствия

- Потребитель ядра не получает версий OTel SDK, Prometheus, gRPC и protobuf. Смена стека телеметрии и обновления OTel SDK не требуют выпуска ядра.
- Сервис с телеметрией подключает два модуля: `core` и `otelx`. Для шаблона граф не меняется.
- Ломающее изменение `v0.2.0`: импорт `github.com/a1exv1/go-platform-core/otelx` → `github.com/a1exv1/go-platform-otelx`.
