# Changelog

Формат — [Keep a Changelog](https://keepachangelog.com/ru/1.1.0/), версии — [SemVer](https://semver.org/lang/ru/).

## [Unreleased]

### Изменено

- **Несовместимо:** `config.Secret` хранит значение за указателем (`struct`, а не `string`), чтобы не утекать из неэкспортируемых полей через `fmt` и `slog.TextHandler`. Создание — `config.NewSecret("...")` вместо `config.Secret("...")`; сравнение — через `Value()`. [ADR 0006](docs/adr/0006-config-nested-validate-and-secret.md).
- `config.Load` вызывает `Validate` у всех вложенных структур, реализующих `Validator`, а не только у корневой. Корневой `Validate` сервиса больше не должен вызывать вложенные: иначе ошибка попадёт в результат дважды.
- Ошибка разбора `config.Load` называет только переменную с неверным значением, а не все переменные с тем же именем поля.
- `buildinfo`: коммит из `vcs.revision` при сборке из рабочей копии с изменениями получает суффикс `-dirty`.
- `logx`: хендлеры из `WithHandler` больше не получают `trace_id`, `span_id`, `service`, `version`, `env` атрибутами — мост OTel Logs берёт их из ctx и Resource. Атрибуты из `With` и группы они получают. [ADR 0007](docs/adr/0007-logx-extra-handlers-and-level.md).
- `logx.With`: атрибут с уже существующим ключом заменяет прежний, а не дублирует его.
- `logx.New` при неизвестном `LOG_FORMAT` пишет первой записью предупреждение.
- `logx`: без групп и корреляции в ctx обёртка не стоит аллокаций; атрибуты `logger.With(...)` сериализуются один раз.
- `health`: одновременные пробы получают результат одного запуска проверки вместо ошибки `previous run still in progress`; пока зависшая проверка не вернулась, проба ждёт свой таймаут и получает `context deadline exceeded`. [ADR 0008](docs/adr/0008-health-shared-runs-and-timeout.md).
- `health`: таймаут проверки по умолчанию — 800ms вместо 2s (меньше `timeoutSeconds` пробы Kubernetes по умолчанию).
- `health`: пустое имя проверки и имена `started`, `shutdown` вызывают панику при регистрации.
- `lifecycle`: при остановке из-за отказа компонента (`Failer`) нет паузы drain; хуки `OnShutdown` вызываются, как раньше. [ADR 0009](docs/adr/0009-lifecycle-failure-shutdown-and-exit-code.md).
- `lifecycle.NotifyContext`: второй сигнал завершает процесс с кодом 128+номер сигнала (130 для SIGINT, 143 для SIGTERM) вместо 1.
- `otelx.Setup`: конфликт schema URL resource (сервис поднял `go.opentelemetry.io/otel/sdk` с более новым semconv, чем у core) — предупреждение, а не ошибка запуска. [ADR 0010](docs/adr/0010-otelx-schema-conflict-and-error-log.md).
- `otelx`: одинаковая ошибка экспорта OTel пишется в лог не чаще раза в минуту, с полем `suppressed` — числом пропущенных повторов.

### Добавлено

- `config.NewSecret`, `(*config.Secret).UnmarshalText`.
- `logx.WithLevelVar` — смена уровня логирования на ходу.

## [0.1.0] - 2026-12-16

### Добавлено

- `lifecycle`: `App`, `Component`, `Failer`, адаптеры `Func`, `Closer`, `CloseFunc`, `NotifyContext` и `SignalError`. Уточнения семантики — [ADR 0004](docs/adr/0004-lifecycle-clarifications.md).
- `config`: `Load[T]`, `WithPrefix`, `WithEnvironment`, `Validator`, `Secret`. Ошибки разбора называют переменную окружения.
- `buildinfo`: `Config`, `Info`, `New`; версия и коммит из ldflags или `debug.ReadBuildInfo`.
- `logx`: `New`, `SetDefault`, `With`, опции `WithWriter`, `WithHandler`; trace-корреляция на верхнем уровне записи.
- `otelx`: `Setup`, `Telemetry` (`Shutdown`, `MetricsHandler`, `TracerProvider`, `MeterProvider`), `ErrGRPCProtocol`. Версии зависимостей — [ADR 0001](docs/adr/0001-dependency-versions.md), исключение по gRPC — [ADR 0002](docs/adr/0002-grpc-via-otlptracehttp.md).
- `health`: `Health`, `Checker`, `CheckFunc`, `Report`, `CheckResult`, хендлеры проб. Форма отчёта — [ADR 0003](docs/adr/0003-health-report-shape.md).
- Инфраструктура: Taskfile, golangci-lint v2, GitLab CI (Go 1.26 и 1.27), renovate, `internal/archtest`.

[Unreleased]: https://gitlab.com/platform-go/core/-/compare/v0.1.0...main
[0.1.0]: https://gitlab.com/platform-go/core/-/tags/v0.1.0
