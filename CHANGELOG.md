# Changelog

Формат — [Keep a Changelog](https://keepachangelog.com/ru/1.1.0/), версии — [SemVer](https://semver.org/lang/ru/).

## [Unreleased]

### Изменено

- Общий CI `go-platform-ci` поднят с `v0.6.0` до `v0.7.0`: общая задача `generate`, настраиваемый срок интеграционных тестов, `.go-arch-lint.yml` в эталоне `.gitignore`. Код модуля и `go.mod` это обновление не затрагивает.
- Общий CI `go-platform-ci` поднят с `v0.7.0` до `v0.8.1`: аннотации замечаний линтера даёт `lint-report`, скачивание инструментов печатает размер и итог, Renovate прибирает `go.sum` вложенных модулей (`gomodTidyAll`).

## [0.5.1] - 2026-12-20

### Исправлено

- Ошибка `Validate` из `config.Load` называет переменные окружения полей, упомянутых в ней Go-именем: `config: Service (env SERVICE_NAME): buildinfo: Name is required` (было `config: Service: buildinfo: Name is required`). Работает для любых вложенных структур, с префиксом и без, в том числе для конфигов `otelx`, `httpserver`, `pg` без их правки: `DB (env PG_DATABASE): pg: Database is required`. Подсказка — помощь человеку, а не контракт; если упомянутых полей нет или их больше трёх, метка прежняя (`Log (env APP_LOG_*)` или только путь). `config.Validate` не меняется. [ADR 0020](docs/adr/0020-config-validate-error-env-hint.md).

### Изменено

- Общий CI `go-platform-ci` поднят с `v0.5.0` до `v0.6.0`: линтер проверяет файлы с тегом `integration`, запрещён `http.DefaultServeMux`, `release-check` ждёт конца CI на коммите, итоговая задача `ci-ok` идёт на `ubuntu-slim`. Код модуля и `go.mod` это обновление не затрагивает.
- Проверка уязвимостей по расписанию — ежедневно (было еженедельно), как в соглашениях платформы.

### Что сделать руками

Ничего.

## [0.5.0] - 2026-12-19

### Добавлено

- `health.Health.ShuttingDown() <-chan struct{}`: канал закрывается при первом `MarkShuttingDown`. Транспорт с подпиской на статус (`Watch` в `grpc.health.v1`) узнаёт об остановке сразу, без опроса `Ready`, которая при каждом вызове заново запускает проверки. К моменту, когда канал виден закрытым, `Ready` уже отвечает «не готов». `MarkShuttingDown` по-прежнему идемпотентна. [ADR 0019](docs/adr/0019-health-shutting-down-signal.md).

### Изменено

- Общий CI `go-platform-ci` поднят с `v0.3.0` до `v0.5.0` (кеш на задачу, готовые бинарники инструментов и `platform-ci`). Код модуля и `go.mod` это обновление не затрагивает.
- `.gitignore` приведён к единому эталону платформы (раздел «Инструменты, линтер, CI» соглашений платформы).

### Что сделать руками

Ничего.

## [0.4.0] - 2026-12-19

### Добавлено

- `config.WithValues(map[string]string) Option`: набор «имя переменной → значение» поверх окружения процесса. Ключи — полные имена переменных с префиксами; более поздний набор перекрывает более ранний; пустое значение считается заданным. [ADR 0018](docs/adr/0018-config-values-over-environment.md).
- `config.ReadDir(dir) (map[string]string, error)`: чтение каталога файлов в набор для `WithValues` (том секрета Kubernetes, CSI, агент хранилища). Имя файла — имя переменной, в конце значения отбрасывается один перевод строки, файл больше 1 МиБ — ошибка.

### Изменено

- Тексты ошибок разбора `config.Load` больше не содержат значение переменной: `APP_TIMEOUT: parse error on field "Timeout" of type "time.Duration"`. Исходные ошибки `caarlos0/env` (`env.ParseError`, `env.LoadFileContentError`) в цепочку ошибки `Load` не входят.
- `config.WithEnvironment` задаёт нижний слой значений; наборы `WithValues` накладываются поверх неё. Без `WithValues` поведение прежнее.

### Что сделать руками

Ничего.

## [0.3.0] - 2026-12-18

### Добавлено

- `config.Validate[T any](cfg *T) error`: рекурсивная проверка конфига, заполненного любым загрузчиком, тем же обходом, что у `config.Load`. Ошибка вложенной структуры помечается её путём (`Server.Debug: ...`). [ADR 0016](docs/adr/0016-config-defaults-in-code.md).
- `lifecycle.Finisher`: необязательный интерфейс компонента с конечной работой. Если среди компонентов есть `Finisher`, `App.Run` штатно останавливает всё, когда все они сделаны, и возвращает `nil`. [ADR 0017](docs/adr/0017-lifecycle-workers-and-tasks.md).
- `lifecycle.Worker` и `lifecycle.Task`: адаптеры блокирующей функции `func(ctx) error` в `Component`.
- `lifecycle.ErrUnfinished` (задачи не сделаны к выходу `Run`) и `lifecycle.ErrWorkerReturned` (`Worker` вернул `nil` до `Stop`).
- `lifecycle.ServicePreset()` и `lifecycle.WorkerPreset()`: именованные наборы времён для сервиса и для воркера или задачи. Умолчания `New` не изменились.

### Изменено

- **Ломающее: умолчания конфигов — в коде, а не в тегах.** Из `buildinfo.Config` и `logx.Config` убраны `envDefault` и `,required`. Нулевое значение поля означает значение по умолчанию: пустую `Environment` заменяет `"local"` в `buildinfo.New`, пустой `Format` — json в `logx.New` (без предупреждения). `buildinfo.Config.Validate` требует только `Name` и называет поле: `buildinfo: Name is required`; `logx.Config.Validate` принимает пустой `Format`.
- `config.Load`: ошибки вложенных структур содержат путь поля и, если есть префикс переменных, пометку `(env APP_LOG_*)`.
- Тексты ошибок и сообщений в логе — не контракт; контракт — экспортированные сторожевые ошибки и ошибки, обёрнутые через `%w` (`errors.Is`, `errors.As`).

### Что сделать руками

Потребителям конфигов `core`:

1. **Действующие значения читайте у построенного объекта, а не в `Config`.** После `config.Load` без `SERVICE_ENV` поле `cfg.Service.Environment` теперь `""`, а не `"local"`; без `LOG_FORMAT` поле `cfg.Log.Format` — `""`, а не `"json"`. Код, который читает `cfg.Service.Environment`, перевести на `buildinfo.New(cfg.Service).Environment`.
2. **Проверки текста ошибок `buildinfo` и `logx` убрать:** достаточно `err != nil`. Ошибка о пустом имени сервиса теперь `Service: buildinfo: Name is required`, а не сообщение `env` о `SERVICE_NAME`.
3. **Конфиг, заполненный не через `config.Load`** (файл, флаги, тест), проверяйте `config.Validate(&cfg)`: без неё вложенные `Validate` не вызываются.
4. Теги `envDefault` и `required` в конфигах самого сервиса продолжают работать: правило касается библиотек.

## [0.2.1] - 2026-12-18

### Исправлено

- `health`: проба, пришедшая сразу после ответа предыдущей, могла получить результат уже завершённого запуска проверки без нового вызова. Из-за этого восстановление проверки и запись `health: check recovered` запаздывали на одну пробу. Теперь последовательная проба всегда начинает новый запуск; одновременные пробы по-прежнему делят один. [ADR 0015](docs/adr/0015-health-sequential-probe-new-run.md).

## [0.2.0] - 2026-12-18

Первая версия под путём `github.com/a1exv1/go-platform-core`. Ядро без технологий: пакет `otelx` вынесен в отдельный модуль ([ADR 0014](docs/adr/0014-otelx-extracted-to-own-module.md)).

### Удалено

- **Ломающее: пакет `otelx`.** Он перенесён без изменений API в модуль [go-platform-otelx](https://github.com/a1exv1/go-platform-otelx) (`v0.1.0`, путь импорта `github.com/a1exv1/go-platform-otelx`). Прямые требования `go.mod` ядра — только `github.com/caarlos0/env/v11` и `go.opentelemetry.io/otel/trace`: OTel SDK, экспортёры, Prometheus-клиент, gRPC и protobuf больше не становятся минимальными версиями для потребителей `core`.
- Пример полного сервиса с телеметрией (`lifecycle/example_app_test.go`) перенесён в `go-platform-otelx`. Вместо него — `Example_service` без телеметрии в `lifecycle/example_service_test.go`.
- Правило depguard `local-otelx`. ADR 0002, 0010 и 0011 перенесены в `go-platform-otelx` и остаются здесь как история.

### Изменено

- **Ломающее: путь модуля `gitlab.com/platform-go/core` → `github.com/a1exv1/go-platform-core`.** Репозиторий переехал на публичный GitHub. API пакетов не менялся. Старый путь больше не обновляется: `v0.1.0` остаётся последней версией под ним, первая версия под новым путём — `v0.2.0`.
- CI и задачи разработки — общие из [go-platform-ci](https://github.com/a1exv1/go-platform-ci) `v0.3.0`: `.github/workflows/ci.yml` и `release.yml` вызывают его reusable workflow, `Taskfile.yml` подключает его `taskfiles/go.yml`. `.gitlab-ci.yml`, `tools/go.mod` и закоммиченный `.golangci.yml` удалены: версии инструментов живут в go-platform-ci, `.golangci.yml` собирается из эталона и `.golangci.local.yml`. `renovate.json` — пресет `library`. [ADR 0013](docs/adr/0013-shared-ci-go-platform-ci.md).
- Выпуск — workflow `release` по кнопке: тег и GitHub Release создаются только после проверок.
- `internal/archtest` проверяет граф пакетов ядра вместе с тестами и граф модулей (`go list -m all`): нет gRPC, protobuf, OTel SDK, экспортёров, `contrib`, Prometheus-клиента и модулей платформы, а модули графа совпадают с разрешённым списком. Исключение для gRPC убрано. Если пакета ядра нет, тест падает.

### Добавлено

- `LICENSE` (MIT).

### Что сделать руками

Потребителям (сервисам, `httpserver`, `pg`, шаблону):

1. Заменить путь модуля во всех импортах и в `go.mod`:

   ```sh
   grep -rl 'gitlab.com/platform-go/core' --include='*.go' . | xargs sed -i.bak 's#gitlab.com/platform-go/core#github.com/a1exv1/go-platform-core#g'
   find . -name '*.go.bak' -delete
   go mod edit -droprequire=gitlab.com/platform-go/core
   go get github.com/a1exv1/go-platform-core@v0.2.0
   go mod tidy
   ```

2. Заменить путь в `-ldflags` сборки образа: `-X github.com/a1exv1/go-platform-core/buildinfo.version=…` и `.commit=…`. Со старым путём линкер молча ничего не подставит, и версия будет `(devel)`.
3. Заменить путь в конфигурации линтеров (depguard, `goimports.local-prefixes`) и в archtest, если он там упомянут.
4. Если `GOPRIVATE`/`GONOSUMDB` и `.netrc` были нужны только ради `gitlab.com/platform-go/*` — убрать: новый модуль публичный и идёт через `proxy.golang.org` и `sum.golang.org`.
5. Если сервис использует `otelx` — подключить новый модуль и заменить импорт:

   ```sh
   grep -rl 'github.com/a1exv1/go-platform-core/otelx' --include='*.go' . | xargs sed -i.bak 's#github.com/a1exv1/go-platform-core/otelx#github.com/a1exv1/go-platform-otelx#g'
   find . -name '*.go.bak' -delete
   go get github.com/a1exv1/go-platform-otelx@v0.1.0
   go mod tidy
   ```

   Имя пакета (`otelx`), API и переменные `OTEL_*` не изменились. Правила depguard, разрешавшие `.../go-platform-core/otelx`, заменить на `github.com/a1exv1/go-platform-otelx`.
6. Для Go старый и новый пути — разные модули. Если в графе сервиса остался кто-то со старым путём (например, `httpserver` или `pg` старой версии), пакеты `core` окажутся в сборке дважды, а типы из них будут несовместимы. Переводить нужно весь граф: сначала библиотеки, затем сервисы. Проверка: `go list -m all | grep gitlab.com/platform-go/core` ничего не выводит.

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

[Unreleased]: https://github.com/a1exv1/go-platform-core/compare/v0.5.1...HEAD
[0.5.1]: https://github.com/a1exv1/go-platform-core/compare/v0.5.0...v0.5.1
[0.5.0]: https://github.com/a1exv1/go-platform-core/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/a1exv1/go-platform-core/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/a1exv1/go-platform-core/compare/v0.2.1...v0.3.0
[0.2.1]: https://github.com/a1exv1/go-platform-core/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/a1exv1/go-platform-core/releases/tag/v0.2.0
[0.1.0]: https://gitlab.com/platform-go/core/-/tags/v0.1.0
