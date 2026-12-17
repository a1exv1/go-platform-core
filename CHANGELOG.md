# Changelog

Формат — [Keep a Changelog](https://keepachangelog.com/ru/1.1.0/), версии — [SemVer](https://semver.org/lang/ru/).

## [Unreleased]

## [0.1.0] - 2026-12-17

Первый выпуск. Дата раздела должна совпадать с днём тега `v0.1.0`.

### Добавлено

- `lifecycle`:
  - `App` (`New`, `Add`, `Run`), `Component`, `Failer`, `ErrAlreadyRun`.
  - Опции `WithLogger`, `WithStartTimeout`, `WithDrainDelay`, `WithShutdownTimeout`, `OnStarted`, `OnShutdown`, `StopTimeout`.
  - Адаптеры `Func`, `Closer`, `CloseFunc`.
  - `NotifyContext` и `SignalError`. Второй сигнал завершает процесс с кодом 128+номер сигнала: 130 для SIGINT, 143 для SIGTERM.
  - Запуск идёт в порядке `Add` с откатом при ошибке, остановка — в обратном порядке после хуков `OnShutdown` и паузы drain, с общим бюджетом. Окно `Stop` — остаток бюджета, но не меньше 1s. При остановке из-за отказа компонента паузы drain нет.
  - Паника в `Start`, `Stop` (включая `Closer`/`CloseFunc`) и в хуках превращается в ошибку со стеком. Остальные компоненты останавливаются, телеметрия успевает сброситься.
  - Хуки должны возвращаться сразу.
  - После запуска всех компонентов пишется событие `lifecycle: started` с их числом и общей длительностью.
  - Неположительные таймауты в опциях вызывают панику, `WithLogger(nil)` означает `slog.Default()`.
  - ADR: [0004](docs/adr/0004-lifecycle-clarifications.md), [0009](docs/adr/0009-lifecycle-failure-shutdown-and-exit-code.md), [0012](docs/adr/0012-review-2026-12-17.md).
- `config`:
  - `Load[T]`, `WithPrefix`, `WithEnvironment`, `Validator`.
  - `Secret`: значение хранится за указателем, создаётся через `NewSecret`, читается из окружения через `UnmarshalText`, отдаётся через `Value`. При выводе в `fmt`, slog, JSON и текст показывается `***`.
  - Ошибки разбора называют переменную окружения.
  - `Validate` вызывается у всех вложенных структур. У встроенных — один раз, по семантике встраивания Go.
  - ADR [0006](docs/adr/0006-config-nested-validate-and-secret.md).
- `buildinfo`: `Config`, `Info`, `New`. Версия и коммит берутся из ldflags или из `debug.ReadBuildInfo`; если сборка из изменённой рабочей копии, к коммиту добавляется суффикс `-dirty`.
- `logx`:
  - `New`, `SetDefault`, `With`, опции `WithWriter`, `WithHandler`, `WithLevelVar`.
  - `trace_id`, `span_id` и атрибуты из ctx пишутся на верхнем уровне записи, даже после `WithGroup`.
  - Хендлеры из `WithHandler` (мост OTel Logs) получают атрибуты из `With` и группы, но не корреляцию и не `service`/`version`/`env`.
  - Без групп и корреляции обёртка не делает аллокаций.
  - ADR [0007](docs/adr/0007-logx-extra-handlers-and-level.md).
- `otelx`:
  - `Setup`, `Telemetry` (`Shutdown`, `MetricsHandler`, `TracerProvider`, `MeterProvider`), опции `WithLogger`, `WithSpanExporter`, `WithMetricExporter`, `ErrGRPCProtocol`.
  - OTLP работает только по `http/protobuf`. Протокол проверяется для каждого сигнала с экспортёром `otlp` по полям `Config` (`OTEL_EXPORTER_OTLP_PROTOCOL`, `..._TRACES_PROTOCOL`, `..._METRICS_PROTOCOL`).
  - Метрики Prometheus собираются в собственный registry, трансляция имён метрик и меток закреплена golden-тестом.
  - При `OTEL_TRACES_EXPORTER=none` корневые спаны не записываются, если `OTEL_TRACES_SAMPLER` не задан.
  - Трейсы и метрики закрываются параллельно.
  - Одинаковая ошибка экспорта пишется в лог один раз в минуту, число повторов — итоговой строкой по окончании минуты или при `Shutdown`.
  - `/metrics` при ошибке одного коллектора отдаёт остальные метрики (200), причину пишет в лог, счётчик — `promhttp_metric_handler_errors_total`.
  - Конфликт schema URL и частично собранный resource — предупреждение, а не ошибка запуска.
  - ADR: [0001](docs/adr/0001-dependency-versions.md), [0002](docs/adr/0002-grpc-via-otlptracehttp.md), [0010](docs/adr/0010-otelx-schema-conflict-and-error-log.md), [0011](docs/adr/0011-archtest-grpc-exporters.md).
- `health`:
  - `Health`, `Checker`, `CheckFunc`, `Report`, `CheckResult`, `ErrNotStarted`, `ErrShuttingDown`, опции `WithLogger`, `WithTimeout` (по умолчанию 800ms), `Optional`.
  - Хендлеры `/livez`, `/readyz`, `/startupz` с `?verbose`.
  - Одновременные пробы получают результат одного запуска проверки.
  - Состояние проверки и лог его смены определяются результатом запуска, а не дедлайном отдельного вызывающего.
  - ADR: [0003](docs/adr/0003-health-report-shape.md), [0008](docs/adr/0008-health-shared-runs-and-timeout.md).
- Инфраструктура:
  - Taskfile, golangci-lint v2, GitLab CI (Go 1.26 и 1.27). Задача release проверяет, что тег стоит на коммите из `main` и есть раздел в CHANGELOG.
  - Инструменты в `tools/go.mod`, Renovate ([ADR 0005](docs/adr/0005-dependency-updates.md)).
  - `internal/archtest` проверяет направление импортов и путь gRPC.

[Unreleased]: https://gitlab.com/platform-go/core/-/compare/v0.1.0...main
[0.1.0]: https://gitlab.com/platform-go/core/-/tags/v0.1.0
