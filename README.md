# go-platform-core

Базовая библиотека для Go-микросервисов платформы `go-platform`. Даёт то, что нужно каждому сервису независимо от транспорта, хранилища и стека телеметрии: запуск и корректную остановку, конфигурацию из окружения, логирование с корреляцией по трейсам и health-пробы для Kubernetes. Фреймворка и DI-контейнера нет: сервис собирается в `main` вручную, порядок запуска и остановки виден в коде.

| Пакет | Назначение |
|---|---|
| `lifecycle` | `App`, `Component`, `Failer`, `Finisher`: запуск в порядке `Add`, остановка в обратном с паузой drain и бюджетом; адаптеры `Worker` и `Task` для блокирующих функций; пресеты `ServicePreset` и `WorkerPreset`; `NotifyContext` для сигналов |
| `config` | `Load[T]` из переменных окружения (caarlos0/env) с наборами значений поверх них (`WithValues`), `ReadDir` для каталога секретов, `Validate[T]` для конфига из любого загрузчика, `Validator`, `Secret` |
| `buildinfo` | имя, версия, коммит и среда сервиса |
| `logx` | `*slog.Logger` с `service`/`version`/`env`, `trace_id`/`span_id` и атрибутами из ctx |
| `health` | пробы `/livez`, `/readyz`, `/startupz` и программный API; канал `ShuttingDown` для транспортов с подпиской на статус (`Watch` в `grpc.health.v1`) |

Пакеты используются по отдельности. Направление импортов: `logx` → `buildinfo`, остальные пакеты `core` друг от друга не зависят (проверяется depguard и `internal/archtest`).

Это ядро без технологий: внешние зависимости — только `github.com/caarlos0/env/v11` и стабильный API `go.opentelemetry.io/otel/trace` (для `trace_id` в логах). Транспорта, драйверов БД, SDK телеметрии, Prometheus-клиента и gRPC в графе нет ни у пакетов, ни у модуля; это проверяет `internal/archtest` ([ADR 0014](docs/adr/0014-otelx-extracted-to-own-module.md)). Технологии подключаются отдельными модулями платформы:

| Модуль | Назначение |
|---|---|
| [go-platform-otelx](https://github.com/a1exv1/go-platform-otelx) | провайдеры трейсов и метрик OTel, Prometheus-хендлер; переменные `OTEL_*` |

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

type Config struct {
	Service buildinfo.Config
	Log     logx.Config
}

func run(ctx context.Context) error {
	cfg, err := config.Load[Config]()
	if err != nil {
		return err
	}
	info := buildinfo.New(cfg.Service)
	log := logx.New(cfg.Log, info)
	logx.SetDefault(log)

	hl := health.New(health.WithLogger(log))
	app := lifecycle.New(
		lifecycle.WithLogger(log),
		lifecycle.OnStarted(hl.MarkStarted),
		lifecycle.OnShutdown(hl.MarkShuttingDown), // хуки должны возвращаться сразу
	)
	// app.Add("debug", debugSrv)    // httpserver: пробы, pprof
	// app.Add("postgres", pool, lifecycle.StopTimeout(5*time.Second))
	// app.Add("http", srv)
	return app.Run(ctx)
}
```

Компилируемая версия — `Example_service` в [lifecycle/example_service_test.go](lifecycle/example_service_test.go). Сборка с телеметрией (`otelx.Setup` и сброс в `defer`) — в README и `Example_service` модуля [go-platform-otelx](https://github.com/a1exv1/go-platform-otelx).

## Воркеры и задачи

Блокирующая функция `Run(ctx) error` подключается адаптером: `lifecycle.Worker` — фоновый цикл (вернулась сама — отказ), `lifecycle.Task` — конечная работа. Когда все задачи сделаны, `App.Run` штатно останавливает остальные компоненты и возвращает `nil`; задача, прерванная сигналом или отказом, даёт `lifecycle.ErrUnfinished`.

```go
app := lifecycle.New(lifecycle.WorkerPreset(), lifecycle.WithLogger(log)) // без паузы drain
app.Add("postgres", lifecycle.Closer(db))
app.Add("report", lifecycle.Task(buildReport)) // func(ctx context.Context) error
err := app.Run(ctx) // nil — отчёт готов; errors.Is(err, lifecycle.ErrUnfinished) — прерван
```

`Task` — для приложений, чья цель — сама работа (cron, batch, миграция отдельным запуском). Сервис с одной `Task` остановится, когда она закончится, поэтому разовую работу при запуске сервиса делают в `Start` компонента или в хуке `OnStarted`. Компилируемая версия — `Example_task` в [lifecycle/example_task_test.go](lifecycle/example_task_test.go), решения — [ADR 0017](docs/adr/0017-lifecycle-workers-and-tasks.md).

## Конфиг

Конфиги пакетов — обычные структуры с методом `Validate`. Теги `env` содержат только имена переменных; нулевое значение поля означает значение по умолчанию, его подставляет конструктор (`buildinfo.New`, `logx.New`). Поэтому структура, заполненная своим загрузчиком (файл, флаги, тест) и проверенная `config.Validate(&cfg)`, получает те же умолчания и ошибки, что и через `config.Load`. Действующие значения читайте у построенного объекта (`buildinfo.Info.Environment`), а не в `Config`. Подробнее — [ADR 0016](docs/adr/0016-config-defaults-in-code.md).

В `Validate` поле называется своим Go-именем (`<pkg>: <Field> …`): тогда ошибка `Load` подсказывает переменную — `config: Service (env SERVICE_NAME): buildinfo: Name is required`. Подсказка — помощь человеку, а не контракт ([ADR 0020](docs/adr/0020-config-validate-error-env-hint.md)).

Секреты, которые приходят файлами (том секрета Kubernetes, CSI, агент хранилища), читаются в набор и накладываются поверх окружения: `values, err := config.ReadDir(dir)`, затем `config.Load[Config](config.WithValues(values))`. Имя файла — имя переменной. Ошибки разбора `Load` называют переменную, поле и тип, но не значение. Подробнее — [ADR 0018](docs/adr/0018-config-values-over-environment.md).

## Переменные окружения

Имена без префикса; префикс задаёт сервис через `envPrefix`. «По умолчанию» — значение, которое подставляет конструктор для пустого поля.

| Переменная | По умолчанию | Пакет |
|---|---|---|
| `SERVICE_NAME` | обязательна (проверяет `Validate`) | buildinfo |
| `SERVICE_ENV` | `local` | buildinfo |
| `LOG_LEVEL` | `info` | logx |
| `LOG_FORMAT` | `json` (`json` \| `text`) | logx |
| `LOG_SOURCE` | `false` | logx |

Переменные `OTEL_*` читает `go-platform-otelx`, их таблица — в его README.

## Требования к сервису и чарту

- **Версия в образе.** В Docker-сборке `.git` обычно исключён, поэтому Dockerfile передаёт `-ldflags "-X github.com/a1exv1/go-platform-core/buildinfo.version=... -X github.com/a1exv1/go-platform-core/buildinfo.commit=..."`.
- **Остановка.** `terminationGracePeriodSeconds` ≥ `DrainDelay` + `ShutdownTimeout` + сброс телеметрии (если подключена) + запас = 10 + 20 + 5 + 5 = **40s** для значений по умолчанию. `preStop` не нужен: пауза drain внутри приложения. Если общий бюджет `Stop` исчерпан, каждый следующий компонент всё равно получает до 1s: в худшем случае остановка длится на (N−1)s дольше `ShutdownTimeout` (N — число компонентов), запас должен это покрывать. При остановке из-за отказа компонента паузы drain нет.
- **Запуск.** `startupProbe.failureThreshold × periodSeconds` > `StartTimeout` (30s по умолчанию).
- **Таймауты проб.** `timeoutSeconds` пробы > самого длинного `health.WithTimeout` её проверок (по умолчанию 800ms, поэтому подходит `timeoutSeconds: 1` по умолчанию).
- **Readiness.** Только локальные условия; внешние зависимости — осознанно или как `health.Optional()`, иначе сбой общей БД выведет из балансировки все поды. Liveness не проверяет внешние зависимости.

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
