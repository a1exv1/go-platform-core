# go-platform-core

Базовая библиотека для Go-микросервисов платформы `go-platform`. Даёт то, что нужно каждому сервису независимо от транспорта и хранилища: запуск и корректную остановку, конфигурацию из окружения, логирование, телеметрию и health-пробы для Kubernetes. Фреймворка и DI-контейнера нет: сервис собирается в `main` вручную, порядок запуска и остановки виден в коде.

| Пакет | Назначение |
|---|---|
| `lifecycle` | `App`, `Component`, `Failer`: запуск в порядке `Add`, остановка в обратном с паузой drain и бюджетом; `NotifyContext` для сигналов |
| `config` | `Load[T]` из переменных окружения (caarlos0/env), `Validator`, `Secret` |
| `buildinfo` | имя, версия, коммит и среда сервиса |
| `logx` | `*slog.Logger` с `service`/`version`/`env`, `trace_id`/`span_id` и атрибутами из ctx |
| `otelx` | провайдеры трейсов и метрик OTel, Prometheus-хендлер |
| `health` | пробы `/livez`, `/readyz`, `/startupz` и программный API |

Пакеты используются по отдельности. Направление импортов: `logx` → `buildinfo`, `otelx` → `buildinfo`, остальные пакеты `core` друг от друга не зависят (проверяется depguard и `internal/archtest`).

## Установка

```sh
go get github.com/a1exv1/go-platform-core@latest
```

Требуется Go 1.26 или новее.

## Пример

```go
func main() {
	ctx, stop := lifecycle.NotifyContext(context.Background())
	defer stop()
	if err := run(ctx); err != nil {
		slog.Error("service stopped with error", "err", err) // единственное место логирования итоговой ошибки
		os.Exit(1)
	}
}

func run(ctx context.Context) (err error) {
	cfg, err := config.Load[Config]()
	if err != nil {
		return err
	}
	info := buildinfo.New(cfg.Service)
	log := logx.New(cfg.Log, info)
	logx.SetDefault(log)

	tel, err := otelx.Setup(ctx, cfg.OTel, info, otelx.WithLogger(log))
	if err != nil {
		return err
	}
	defer func() {
		sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		err = errors.Join(err, tel.Shutdown(sctx))
	}()

	hl := health.New(health.WithLogger(log))
	app := lifecycle.New(
		lifecycle.WithLogger(log),
		lifecycle.OnStarted(hl.MarkStarted),
		lifecycle.OnShutdown(hl.MarkShuttingDown), // хуки должны возвращаться сразу
	)
	// app.Add("debug", debugSrv)    // httpserver: пробы, /metrics (tel.MetricsHandler()), pprof
	// app.Add("postgres", pool, lifecycle.StopTimeout(5*time.Second))
	// app.Add("http", srv)
	return app.Run(ctx)
}
```

Компилируемая версия — `Example_service` в [lifecycle/example_app_test.go](lifecycle/example_app_test.go).

## Переменные окружения

Имена без префикса; префикс задаёт сервис через `envPrefix`, кроме `OTEL_*`.

| Переменная | По умолчанию | Пакет |
|---|---|---|
| `SERVICE_NAME` | обязательна | buildinfo |
| `SERVICE_ENV` | `local` | buildinfo |
| `LOG_LEVEL` | `info` | logx |
| `LOG_FORMAT` | `json` (`json` \| `text`) | logx |
| `LOG_SOURCE` | `false` | logx |
| `OTEL_SDK_DISABLED` | `false` | otelx |
| `OTEL_TRACES_EXPORTER` | `otlp` (`otlp` \| `none`) | otelx |
| `OTEL_METRICS_EXPORTER` | `prometheus` (`prometheus` \| `otlp` \| `none`; стандарт OTel — `otlp`) | otelx |
| прочие стандартные `OTEL_*` | по спецификации OTel | экспортёры и SDK |

`OTEL_*` никогда не префиксуются. OTLP поддерживается только по `http/protobuf`. Если у сигнала с экспортёром `otlp` итоговый протокол другой (`OTEL_EXPORTER_OTLP_TRACES_PROTOCOL`/`..._METRICS_PROTOCOL`, а при пустом — `OTEL_EXPORTER_OTLP_PROTOCOL`), `otelx.Config.Validate` возвращает ошибку уже при `config.Load`. При `OTEL_TRACES_EXPORTER=none` спаны по умолчанию не записываются, `trace_id` в логах остаётся. Локально без коллектора задавайте `OTEL_TRACES_EXPORTER=none`.

## Требования к сервису и чарту

- **Версия в образе.** В Docker-сборке `.git` обычно исключён, поэтому Dockerfile передаёт `-ldflags "-X github.com/a1exv1/go-platform-core/buildinfo.version=... -X github.com/a1exv1/go-platform-core/buildinfo.commit=..."`.
- **Остановка.** `terminationGracePeriodSeconds` ≥ `DrainDelay` + `ShutdownTimeout` + сброс телеметрии + запас = 10 + 20 + 5 + 5 = **40s** для значений по умолчанию. `preStop` не нужен: пауза drain внутри приложения. Если общий бюджет `Stop` исчерпан, каждый следующий компонент всё равно получает до 1s: в худшем случае остановка длится на (N−1)s дольше `ShutdownTimeout` (N — число компонентов), запас должен это покрывать. При остановке из-за отказа компонента паузы drain нет.
- **Запуск.** `startupProbe.failureThreshold × periodSeconds` > `StartTimeout` (30s по умолчанию).
- **Таймауты проб.** `timeoutSeconds` пробы > самого длинного `health.WithTimeout` её проверок (по умолчанию 800ms, поэтому подходит `timeoutSeconds: 1` по умолчанию).
- **Readiness.** Только локальные условия; внешние зависимости — осознанно или как `health.Optional()`, иначе сбой общей БД выведет из балансировки все поды. Liveness не проверяет внешние зависимости.

## Зависимость от gRPC

`go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp` v1 транзитивно линкует `google.golang.org/grpc`. Это временное исключение из правил платформы ([ADR 0002](docs/adr/0002-grpc-via-otlptracehttp.md)): остальные пакеты `core` от gRPC свободны, а `internal/archtest` не даёт gRPC появиться другим путём.

## Разработка

Нужен [Task](https://taskfile.dev) v3.55.0 или новее (без установки: `go run github.com/go-task/task/v3/cmd/task@v3.55.0 <задача>`).

```sh
task lint test   # после каждого изменения
task cover vuln  # перед релизом (cover читает .ci-out/coverage.out от test)
task --list      # все задачи
```

Общие задачи, версии инструментов и эталон конфига golangci-lint живут в [go-platform-ci](https://github.com/a1exv1/go-platform-ci): `Taskfile.yml` подключает его `taskfiles/go.yml` по тегу, CI вызывает его reusable workflow той же версии. При первом запуске Task спросит, доверять ли удалённому Taskfile; затем он берётся из кеша `.task/` (`task --offline` — без сети). `.golangci.yml` собирается задачей `lint-config` из эталона и [.golangci.local.yml](.golangci.local.yml) (правила направления импортов `core`) и не коммитится. Решение — [ADR 0013](docs/adr/0013-shared-ci-go-platform-ci.md).

Renovate (пресет `library` из go-platform-ci) обновляет версию go-platform-ci, а в `go.mod` открывает только PR `[SECURITY]` для уязвимых прямых зависимостей. Остальные зависимости библиотеки поднимаются вручную (`task deps-outdated`, затем `go get <модуль>@<версия>` и `task tidy`), потому что каждая версия в `go.mod` становится минимальной для всех сервисов. Подробности — [ADR 0005](docs/adr/0005-dependency-updates.md).

## Выпуск

Раздел `## [X.Y.Z] - <дата UTC>` и ссылки внизу `CHANGELOG.md` попадают в `main` через PR; когда CI на этом коммите зелёный, выпуск запускается кнопкой: Actions → `release` → Run workflow на `main` с `version: vX.Y.Z`. Тег и GitHub Release создаёт только этот workflow.

## Документы

- [Спецификация](docs/superpowers/specs/2026-12-16-platform-core-design.md)
- [Соглашения платформы](https://github.com/a1exv1/go-platform-template/blob/main/docs/platform/conventions.md) (репозиторий `go-platform-template`)
- [Решения (ADR)](docs/adr/)
- [CHANGELOG](CHANGELOG.md)
