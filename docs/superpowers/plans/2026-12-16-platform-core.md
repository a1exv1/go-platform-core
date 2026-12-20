# platform-go/core — план реализации

Статус: выполнен, выпуск `v0.1.0`.

> **Для агентов-исполнителей:** ОБЯЗАТЕЛЬНЫЙ НАВЫК: superpowers:subagent-driven-development (рекомендуется) или superpowers:executing-plans. Шаги — чекбоксы (`- [ ]`).

**Цель:** выпустить `gitlab.com/platform-go/core` v0.1.0 с шестью независимыми пакетами: `buildinfo`, `config`, `logx`, `health`, `lifecycle`, `otelx`.

**Архитектура:** один Go-модуль, пакеты в корне, приватные хелперы в `internal/`. Направление импортов: `logx` → `buildinfo`, `otelx` → `buildinfo`, остальные пакеты `core` друг от друга не зависят. Направление проверяется depguard (прямые импорты) и тестом `internal/archtest` (транзитивные).

**Стек:** Go (`go 1.26`, CI на 1.26.12 и 1.27.5), `caarlos0/env/v11` v11.4.2, OTel Go v1.48.0, `exporters/prometheus` v0.70.0, `contrib/instrumentation/runtime` v0.73.0, `prometheus/client_golang` v1.25.0, `prometheus/otlptranslator` v1.0.0, golangci-lint v2.16.0, Task v3.55.0, gotestsum v1.13.0, govulncheck v1.11.0.

**Спецификация:** [docs/superpowers/specs/2026-12-16-platform-core-design.md](../specs/2026-12-16-platform-core-design.md). Обязательны также [соглашения](../../platform/conventions.md) и ADR [0001](../../adr/0001-dependency-versions.md)–[0004](../../adr/0004-lifecycle-clarifications.md): они уточняют спецификацию и имеют приоритет над ней.

## Глобальные ограничения

- Модуль `gitlab.com/platform-go/core`, `go 1.26`. Каталогов `cmd/` и `pkg/` нет.
- Внешние зависимости — только перечисленные в «Стеке». Прямой импорт `google.golang.org/grpc`, `autoexport`, `pkg/errors`, `go.uber.org/atomic`, `math/rand`, `automaxprocs`, DI-контейнеров, viper и логгеров, кроме slog, запрещён. gRPC допустим только транзитивно через `otlptracehttp` (ADR 0002).
- Глобальное состояние меняют только `otelx.Setup` и `logx.SetDefault`. `init()` не используется.
- Ошибки: sentinel-ошибки `ErrXxx`, оборачивание через `%w` с префиксом пакета (`"lifecycle: stop %q: %w"`). Ошибку либо возвращают, либо логируют, но не то и другое сразу.
- Логи в библиотеке пишутся только через внедрённый `*slog.Logger`, только `*Context`-методами или `LogAttrs(ctx, ...)` и только о событиях жизненного цикла.
- Паника — только при ошибке программиста: `nil` в обязательном аргументе, повторное имя, `Add` после `Run`.
- Godoc, README, CHANGELOG и `docs/` пишутся на русском, идентификаторы — на английском. У каждого пакета есть `doc.go` и хотя бы один `Example...`.
- Файлы: публичный API в `<пакет>.go`, опции в `options.go`, конфиг в `config.go`, ошибки в `errors.go`.
- Тесты табличные, с `t.Parallel()` (кроме тестов с `t.Setenv`), всегда с `-race`. Время проверяется через `testing/synctest`, `time.Sleep` запрещён. Ручные фейки, без генераторов моков.
- Покрытие пакетов с логикой — не меньше 80%.
- Значения по умолчанию из спецификации: `StartTimeout` 30s, `DrainDelay` 10s, `ShutdownTimeout` 20s, минимальное окно `Stop` 1s, таймаут проверки health 2s, `SERVICE_ENV=local`, `LOG_LEVEL=info`, `LOG_FORMAT=json`, `LOG_SOURCE=false`, `OTEL_SDK_DISABLED=false`, `OTEL_TRACES_EXPORTER=otlp`, `OTEL_METRICS_EXPORTER=prometheus`.
- Проверка после каждой задачи: `task lint test`.
- Коммиты делаются только с согласия пользователя (CLAUDE.md). Шаги «Коммит» означают: показать diff и попросить согласия.

## Фокус ревью

Пять случаев, которые спецификация подразумевает, но не называет. Тесты на них включены в задачи-владельцы:

1. **Health-проверка игнорирует ctx и висит.** Ожидается, что `Ready`/`Live` вернёт отчёт по таймауту проверки с ошибкой `context.DeadlineExceeded`, а не повесит пробу. Тест — в задаче 5.
2. **Health-проверка паникует.** Ожидается, что проверка будет помечена как упавшая (ошибка содержит `panic`), а процесс не упадёт. Тест — в задаче 5.
3. **`Stop` компонента не укладывается в дедлайн.** Ожидается, что `Run` всё равно вернётся вовремя, с ошибкой про этот компонент, а остальные компоненты получат `Stop` (ADR 0004 п. 3). Тест — в задаче 7.
4. **Повторное имя** в `App.Add` и в `AddReadiness`/`AddLiveness`. Ожидается паника, а не молчаливая подмена. Тесты — в задачах 5 и 7.
5. **Недопустимые значения перечислимых переменных** (`LOG_FORMAT=yaml`, `OTEL_TRACES_EXPORTER=jaeger`, `OTEL_METRICS_EXPORTER=console`, `LOG_LEVEL=loud`). Ожидается понятная ошибка `Load`/`Validate`/`Setup` с именем переменной, а не молчаливый откат на значение по умолчанию. Тесты — в задачах 3, 4 и 9.

---

## Структура файлов

```
go.mod  go.sum  go.tool.mod  go.tool.sum
Taskfile.yml  .golangci.yml  .gitlab-ci.yml  renovate.json
README.md  CHANGELOG.md  CLAUDE.md (есть)  .gitignore (есть)
internal/archtest/archtest_test.go     # направление импортов и путь gRPC
buildinfo/  doc.go buildinfo.go config.go buildinfo_test.go example_test.go
config/     doc.go config.go options.go secret.go errors.go config_test.go secret_test.go example_test.go
logx/       doc.go logx.go config.go options.go handler.go context.go handler_test.go logx_test.go example_test.go
health/     doc.go health.go options.go checker.go report.go http.go errors.go health_test.go http_test.go example_test.go
lifecycle/  doc.go lifecycle.go options.go component.go adapters.go signal.go errors.go
            adapters_test.go signal_test.go lifecycle_test.go failer_test.go example_test.go example_app_test.go
otelx/      doc.go otelx.go config.go options.go resource.go traces.go metrics.go errors.go
            otelx_test.go resource_test.go metrics_test.go testdata/prometheus-names.golden example_test.go
```

---

### Task 1: Инфраструктура репозитория

**Файлы:**
- Создать: `go.mod`, `go.tool.mod`, `Taskfile.yml`, `.golangci.yml`, `.gitlab-ci.yml`, `renovate.json`, `CHANGELOG.md`, `README.md` (каркас), `internal/archtest/archtest_test.go`.

**Интерфейсы:**
- Предоставляет: задачи Taskfile `lint`, `test`, `test-integration`, `cover`, `vuln`, `generate`, которыми проверяются все следующие задачи.

- [x] **Шаг 1: `go.mod` и `go.tool.mod`.** `go mod init gitlab.com/platform-go/core`, в `go.mod` указать `go 1.26`. Создать `go.tool.mod` с тем же `module`-путём и `go 1.26`, затем `go get -modfile=go.tool.mod -tool github.com/go-task/task/v3/cmd/task@v3.55.0 gotest.tools/gotestsum@v1.13.0 golang.org/x/vuln/cmd/govulncheck@v1.11.0`. Проверка: `go tool -modfile=go.tool.mod task --version` выводит `3.55.0`.

- [x] **Шаг 2: `Taskfile.yml`** (version 3). Задачи:
  - `lint`: `golangci-lint run ./...`;
  - `test`: `go tool -modfile=go.tool.mod gotestsum -- -race -count=1 ./...`;
  - `test-integration`: то же плюс `-tags integration`;
  - `cover`: `-race -coverprofile=coverage.out` и `go tool cover -func`;
  - `vuln`: `go tool -modfile=go.tool.mod govulncheck ./...`;
  - `generate`: `go generate ./...`.

- [x] **Шаг 3: `.golangci.yml`** с `version: "2"`. Общая часть:
  - `linters.default: standard` плюс `errorlint`, `wrapcheck`, `revive`, `gocritic`, `gosec`, `bodyclose`, `contextcheck`, `noctx`, `sloglint`, `depguard`;
  - `formatters`: `gofumpt` и `goimports` (`local-prefixes: gitlab.com/platform-go`);
  - общее правило depguard `deny`: `github.com/pkg/errors`, `go.uber.org/atomic`, `math/rand$`, `go.uber.org/automaxprocs`, `github.com/google/wire`, `go.uber.org/fx`, `go.uber.org/dig`, `github.com/samber/do`, `github.com/spf13/viper`, `google.golang.org/grpc`, `go.opentelemetry.io/contrib/exporters/autoexport`, `go.uber.org/zap`, `github.com/sirupsen/logrus`, `github.com/rs/zerolog`.

  Локальная часть с комментарием `# local` — правила для каждого пакета (`files: ["**/<pkg>/*.go", "!$test"]`, режим `lax`, разрешённые импорты помимо stdlib):
  - `lifecycle`, `health`, `buildinfo`: только stdlib;
  - `config`: `github.com/caarlos0/env/v11`;
  - `logx`: `gitlab.com/platform-go/core/buildinfo`, `go.opentelemetry.io/otel/trace`;
  - `otelx`: `gitlab.com/platform-go/core/buildinfo`, `go.opentelemetry.io`, `github.com/prometheus`.

  Проверка: `golangci-lint config verify` завершается с кодом 0.

- [x] **Шаг 4: `.gitlab-ci.yml`.** Стадии:
  - `lint`: образ `golangci/golangci-lint:v2.16.0`, `--output.code-climate.path=gl-code-quality-report.json`, артефакт `codequality`;
  - `test`: `parallel:matrix` с `GO: ["1.26.12", "1.27.5"]`, образ `golang:$GO`, gotestsum с `--junitfile`, покрытие конвертируется в Cobertura через `github.com/boumenot/gocover-cobertura` (инструмент разработки, закрепить в `go.tool.mod` последней версией и записать в ADR 0001). Задать `GOTOOLCHAIN=local`, чтобы матрица действительно гоняла обе версии;
  - `integration`: `services: [docker:dind]` и `task test-integration`;
  - `vuln`: `task vuln`;
  - `release`: только по тегу `v*`, проверяет, что в `CHANGELOG.md` есть `## [${CI_COMMIT_TAG#v}]`.

- [x] **Шаг 5: `renovate.json`.** Взять `config:recommended`, включить `gomod` и `postUpdateOptions: ["gomodTidy"]`. Сгруппировать `go.opentelemetry.io/**` в одну группу.

- [x] **Шаг 6: `CHANGELOG.md`** в формате Keep a Changelog с разделом `## [Unreleased]`. **`README.md`**: назначение, `go get gitlab.com/platform-go/core@latest`, ссылки на спецификацию, соглашения и ADR. Пример и таблица переменных окружения добавляются в задаче 11.

- [x] **Шаг 7: Написать `internal/archtest/archtest_test.go`** (package `archtest`). Тест вызывает `go list -deps -json gitlab.com/platform-go/core/...` через `exec.CommandContext(t.Context(), "go", ...)` и проверяет:
  - `TestImportDirection`: для каждого пакета `core` набор импортированных пакетов `gitlab.com/platform-go/core/...` (транзитивно, кроме себя и `internal/...`) — подмножество таблицы: `logx` → {`buildinfo`}, `otelx` → {`buildinfo`}, остальные → {}. Если пакета ещё нет, правило пропускается.
  - `TestNoGRPCOutsideOTelx`: у пакетов, кроме `otelx`, в `Deps` нет ничего с префиксом `google.golang.org/grpc`.
  - `TestGRPCOnlyViaOTLPTrace`: среди пакетов в `Deps` пакета `otelx` каждый, кто импортирует `google.golang.org/grpc*`, имеет префикс `google.golang.org/grpc`, `github.com/grpc-ecosystem/`, `google.golang.org/genproto/` или `go.opentelemetry.io/proto/otlp/`.

  Пока пакетов нет, тесты проходят: пустой набор правил не нарушен.

- [x] **Шаг 8: Проверка.** Запустить `task lint test`. Ожидается: lint без замечаний, тесты `archtest` PASS.

- [x] **Шаг 9: Коммит** (с согласия): `chore: инфраструктура репозитория`.

---

### Task 2: buildinfo

**Файлы:** `buildinfo/doc.go`, `buildinfo/buildinfo.go`, `buildinfo/config.go`, `buildinfo/buildinfo_test.go`, `buildinfo/example_test.go`.

**Интерфейсы:**
- Предоставляет:
  - `type Config struct { Name string \`env:"SERVICE_NAME,required"\`; Environment string \`env:"SERVICE_ENV" envDefault:"local"\` }`;
  - `func (c Config) Validate() error`;
  - `type Info struct { Name, Version, Commit, Environment string }`;
  - `func New(cfg Config) Info`;
  - неэкспортируемые `var version, commit string` для ldflags.

- [x] **Шаг 1: Тесты** `TestResolve`, табличный, для приватной `resolve(ldVersion, ldCommit string, bi *debug.BuildInfo, ok bool) (version, commit string)`:
  - ldflags заданы → берутся они, даже если есть BuildInfo;
  - ldflags пусты, `bi.Main.Version="v1.2.3"`, `bi.Settings` содержит `vcs.revision=abc` → `v1.2.3`, `abc`;
  - `bi.Main.Version="(devel)"` → `dev`;
  - `ok=false` → `dev`, `unknown`;
  - нет `vcs.revision` → `unknown`.

  `TestConfigValidate`: пустой `Name` → ошибка, содержащая `SERVICE_NAME`; пустой `Environment` → ошибка, содержащая `SERVICE_ENV`.

  `TestNew`: `New(Config{Name:"svc", Environment:"prod"})` → `Name=="svc"`, `Environment=="prod"`, `Version` и `Commit` не пустые.

- [x] **Шаг 2:** `go test ./buildinfo/` → FAIL (не компилируется).
- [x] **Шаг 3: Реализация.** `New` вызывает `resolve(version, commit, debug.ReadBuildInfo())`. В godoc пакета: пример `-ldflags "-X gitlab.com/platform-go/core/buildinfo.version=... -X gitlab.com/platform-go/core/buildinfo.commit=..."` и предупреждение, что в Docker без `.git` ldflags обязательны.
- [x] **Шаг 4: `Example` и проверка.** `ExampleNew` печатает `Name` и `Environment` с блоком `// Output:`. Запустить `task lint test` → PASS.
- [x] **Шаг 5: Коммит:** `feat(buildinfo): версия, коммит и Info сервиса`.

---

### Task 3: config

**Файлы:** `config/doc.go`, `config/config.go`, `config/options.go`, `config/secret.go`, `config/errors.go`, `config/config_test.go`, `config/secret_test.go`, `config/example_test.go`.

**Интерфейсы:**
- Предоставляет:
  - `func Load[T any](opts ...Option) (T, error)`;
  - `type Option func(*options)`, `func WithPrefix(prefix string) Option`, `func WithEnvironment(env map[string]string) Option`;
  - `type Validator interface{ Validate() error }`;
  - `type Secret string` с методами `Value() string`, `String() string`, `GoString() string`, `LogValue() slog.Value`, `MarshalJSON() ([]byte, error)`, `MarshalText() ([]byte, error)`.

- [x] **Шаг 1: Тесты `config_test.go`** (тестовая структура с вложенной `Nested` через `envPrefix:"DB_"`, полем `Secret` и `Validate` на значении):
  - `TestLoadDefaults`: пустое окружение, кроме обязательного → поля по умолчанию;
  - `TestLoadRequiredMissing`: ошибка содержит имя переменной;
  - `TestLoadAllErrorsAtOnce`: два обязательных отсутствуют, плюс `PORT=abc` → в ошибке все три имени;
  - `TestLoadPrefix`: `WithPrefix("APP_")` читает `APP_PORT`;
  - `TestLoadCallsValidate`: `Validate` возвращает ошибку → `Load` её возвращает (`errors.Is`) с префиксом `config:`; для `Validate` на указателе — тоже вызывается;
  - `TestLoadNoNestedValidate`: `Validate` вложенной структуры не вызывается;
  - `TestLoadInvalidLevel`: поле `slog.Level`, `LEVEL=loud` → ошибка, содержащая `LEVEL`.

- [x] **Шаг 2: Тесты `secret_test.go`** для `Secret("p@ss")`:
  - `fmt.Sprintf` с `%s`, `%v`, `%+v`, `%#v` на значении и в экспортируемом поле структуры не содержит `p@ss`;
  - JSON структуры с полем `Secret` → `"***"`;
  - вывод `slog` JSON-хендлера с атрибутом-секретом → `***`;
  - `Value()` возвращает `p@ss`.

- [x] **Шаг 3:** `go test ./config/` → FAIL.
- [x] **Шаг 4: Реализация.**
  - `Load` вызывает `env.ParseAsWithOptions[T](env.Options{Prefix, Environment})`. Если `WithEnvironment` не задан, `Environment` — nil (env берёт `os.Environ`).
  - Затем проверяется `Validator` и у `any(v)`, и у `any(&v)`.
  - Ошибки оборачиваются `fmt.Errorf("config: %w", err)`.
  - Godoc `Secret` предупреждает о неэкспортируемых полях (текст из спецификации). Godoc пакета говорит, что `.env` не поддерживается и локально используется direnv.
- [x] **Шаг 5: `ExampleLoad`** (с `WithEnvironment`) и `ExampleSecret`. Запустить `task lint test` → PASS.
- [x] **Шаг 6: Коммит:** `feat(config): Load, Secret, Validator`.

---

### Task 4: logx

**Файлы:** `logx/doc.go`, `logx/logx.go`, `logx/config.go`, `logx/options.go`, `logx/handler.go`, `logx/context.go`, `logx/handler_test.go`, `logx/logx_test.go`, `logx/example_test.go`.

**Интерфейсы:**
- Использует: `buildinfo.Info` (задача 2).
- Предоставляет:
  - `type Config struct { Level slog.Level \`env:"LOG_LEVEL" envDefault:"info"\`; Format string \`env:"LOG_FORMAT" envDefault:"json"\`; Source bool \`env:"LOG_SOURCE" envDefault:"false"\` }`;
  - `func (c Config) Validate() error`;
  - `func New(cfg Config, info buildinfo.Info, opts ...Option) *slog.Logger`;
  - `func SetDefault(l *slog.Logger)`;
  - `func With(ctx context.Context, attrs ...slog.Attr) context.Context`;
  - опции `WithWriter(io.Writer)` и `WithHandler(slog.Handler)`.

- [x] **Шаг 1: Тесты** (вывод JSON в `bytes.Buffer` через `WithWriter`, разбор `json.Unmarshal` в `map[string]any`):
  - `TestBaseAttrs`: есть `service`, `version`, `env` со значениями из `Info`;
  - `TestTraceCorrelation`: ctx с `trace.ContextWithSpanContext` (валидный `SpanContext` с заданными ID) → `trace_id` и `span_id` совпадают с `TraceID().String()` и `SpanID().String()`; без span ключей нет;
  - `TestContextAttrs`: `With(With(ctx, a), b)` → в записи оба атрибута;
  - `TestWithGroupKeepsCorrelationTopLevel`: `l.WithGroup("g").With("k", 1).InfoContext(ctx, "m", "x", 2)` → `trace_id` и атрибуты из ctx на верхнем уровне, а `g.k` и `g.x` внутри `g`;
  - `TestWithHandler`: дополнительный хендлер (`slog.NewJSONHandler` в другой буфер) получает ту же запись с `trace_id`;
  - `TestFormatText`: `Format:"text"` → строка в формате `key=value`;
  - `TestLevel`: `Level: slog.LevelWarn` → Info не пишется;
  - `TestConfigValidate`: `Format:"yaml"` → ошибка, содержащая `LOG_FORMAT`.

- [x] **Шаг 2:** `go test ./logx/` → FAIL.
- [x] **Шаг 3: Реализация `handler.go`.** Это `type handler struct { base slog.Handler; ops []op }`, где `op` — либо группа, либо набор атрибутов.
  - `WithAttrs` и `WithGroup` только добавляют `op` в копию и не передают их в `base`. Так атрибуты корреляции остаются на верхнем уровне.
  - `Handle(ctx, r)` собирает новую запись `slog.NewRecord(r.Time, r.Level, r.Message, r.PC)`: сначала верхнеуровневые атрибуты (из ctx, затем `trace_id`/`span_id`), затем атрибуты записи, вложенные в группы согласно `ops`. Группы строятся изнутри наружу: атрибуты записи кладутся в последнюю группу, перед ними идут атрибуты `op` этой группы и так далее. Пустые группы отбрасываются.
  - `Enabled` делегирует в `base`.
  - `base` = `slog.NewJSONHandler`/`slog.NewTextHandler(w, &slog.HandlerOptions{Level, AddSource})`, к нему сразу применяется `.WithAttrs(service, version, env)`. Если задан `WithHandler`, `base` = `slog.NewMultiHandler(основной, extra...)`, а базовые атрибуты применяются к мульти-хендлеру.
- [x] **Шаг 4:** `go test -race ./logx/` → PASS.
- [x] **Шаг 5: `ExampleNew` и `ExampleWith`** — без `// Output:`, потому что в записи есть время. Примеры только компилируются и показывают API. Запустить `task lint test` → PASS.
- [x] **Шаг 6: Коммит:** `feat(logx): логгер с trace-корреляцией и атрибутами из ctx`.

---

### Task 5: health

**Файлы:** `health/doc.go`, `health/health.go`, `health/options.go`, `health/checker.go`, `health/report.go`, `health/http.go`, `health/errors.go`, `health/health_test.go`, `health/http_test.go`, `health/example_test.go`.

**Интерфейсы:**
- Предоставляет (форма `Report` — ADR 0003):
  - `type Checker interface { Name() string; Check(ctx context.Context) error }`;
  - `func CheckFunc(name string, fn func(ctx context.Context) error) Checker`;
  - `type Health`, `func New(opts ...Option) *Health`, `func WithLogger(*slog.Logger) Option`;
  - `func (h *Health) AddReadiness(c Checker, opts ...CheckOption)`, `AddLiveness(...)`;
  - `func WithTimeout(d time.Duration) CheckOption` (по умолчанию 2s), `func Optional() CheckOption`;
  - `MarkStarted()`, `MarkShuttingDown()`, `Started() bool`;
  - `Live(ctx) Report`, `Ready(ctx) Report`;
  - `type Report struct { OK bool; Checks map[string]CheckResult }`, `type CheckResult struct { Err error; Optional bool }`;
  - `var ErrNotStarted, ErrShuttingDown`;
  - `LiveHandler()`, `ReadyHandler()`, `StartupHandler() http.Handler`.

- [x] **Шаг 1: Тесты `health_test.go`:**
  - `TestProbeStates`, таблица по спецификации: до `MarkStarted` — `Ready.OK=false` с `Checks["started"].Err` = `ErrNotStarted`, проверка не вызвана (счётчик вызовов 0); после `MarkStarted` с проходящими проверками → true; упала обязательная → false; упала `Optional` → true, `Checks[name].Optional==true`; после `MarkShuttingDown` → false с `ErrShuttingDown`, проверка не вызвана;
  - `Live` без проверок → `OK=true`, `Checks` не nil и пустая; упавшая обязательная liveness-проверка → `OK=false`, и `Live` не зависит от `MarkStarted`/`MarkShuttingDown`;
  - `TestChecksRunInParallel` (synctest): две проверки по 1.5s с таймаутом 2s → `Ready` вернулся через 1.5s, а не через 3s;
  - `TestCheckTimeout` (synctest, фокус ревью 1): проверка ждёт закрытия канала и игнорирует ctx, `WithTimeout(time.Second)` → `Ready` вернулся через 1s, `errors.Is(err, context.DeadlineExceeded)`; канал закрывается в конце теста;
  - `TestCheckPanic` (фокус ревью 2): проверка паникует → `Err` содержит `panic`, `OK=false`;
  - `TestDuplicateNamePanics` (фокус ревью 4): повторное имя в одной пробе → паника; одно и то же имя в readiness и liveness допустимо;
  - `TestLogsOnlyStateChanges`: лог в буфер, три падения подряд → одна запись Warn с именем проверки; затем успех → одна запись Info; затем успех → записей нет.

- [x] **Шаг 2: Тесты `http_test.go`** (`httptest`):
  - `/readyz` до старта → 503, тело `fail\n`;
  - после старта → 200, `ok\n`, `Content-Type: text/plain; charset=utf-8`;
  - `?verbose` → строки `[+]a ok`, `[-]b failed: boom`, `[-]c failed (optional): x`, отсортированы по имени, последняя строка `readyz check passed` или `readyz check failed`;
  - без `?verbose` текст ошибки не выводится;
  - `/startupz`: 503 до `MarkStarted`, 200 после;
  - `/livez`: 200 без проверок.

- [x] **Шаг 3:** `go test ./health/` → FAIL.
- [x] **Шаг 4: Реализация.**
  - Состояние хранится в `atomic.Bool` (started, shuttingDown), списки проверок — под `sync.RWMutex`.
  - Каждая проверка выполняется в своей горутине: `context.WithTimeout`, `recover` превращает панику в ошибку `health: check %q panicked: %v`. Ожидание — `select` на результате и `ctx.Done()`, чтобы проверка, игнорирующая ctx, не держала ответ. Канал результата буферизован (ёмкость 1), чтобы зависшая проверка не текла после возврата.
  - Последнее состояние проверки хранится в `map[string]bool` под mutex. При смене логируется `LogAttrs(ctx, Warn, "health: check failed", "probe", "check", "err")` или Info `"health: check recovered"`.
  - Godoc `AddReadiness` содержит предупреждение о каскадном отказе, godoc `AddLiveness` — запрет внешних зависимостей (тексты из спецификации).
  - Префикс строки `?verbose` — `livez`, `readyz` или `startupz`.
- [x] **Шаг 5:** `go test -race ./health/` → PASS.
- [x] **Шаг 6: `ExampleHealth`** (readiness + `MarkStarted` + вывод `Ready(ctx).OK`, с `// Output:`). Запустить `task lint test` → PASS.
- [x] **Шаг 7: Коммит:** `feat(health): пробы live/ready/startup и программный API`.

---

### Task 6: lifecycle — контракты, адаптеры, сигналы

**Файлы:** `lifecycle/doc.go`, `lifecycle/component.go`, `lifecycle/adapters.go`, `lifecycle/signal.go`, `lifecycle/errors.go`, `lifecycle/adapters_test.go`, `lifecycle/signal_test.go`.

**Интерфейсы:**
- Предоставляет:
  - `type Component interface { Start(ctx) error; Stop(ctx) error }` с godoc из спецификации, плюс ADR 0004 п. 4;
  - `type Failer interface { Failed() <-chan error }` с контрактом из спецификации (п. 5 «Семантики Run») в godoc;
  - `func Func(start, stop func(ctx context.Context) error) Component`;
  - `func Closer(c io.Closer) Component`;
  - `func CloseFunc(fn func() error) Component`;
  - `func NotifyContext(parent context.Context) (context.Context, context.CancelFunc)`;
  - `type SignalError struct{ Signal os.Signal }` с `Error() string` = `"lifecycle: received signal " + Signal.String()`.

- [x] **Шаг 1: Тесты `adapters_test.go`:**
  - `Func(nil, nil)`: `Start` и `Stop` возвращают nil;
  - `Func` пробрасывает ошибки;
  - `Closer` с быстрым `Close` → ошибка `Close` возвращается;
  - `Closer` с `Close`, блокирующимся до закрытия канала (synctest), и ctx с таймаутом 1s → `Stop` вернул `context.DeadlineExceeded` через 1s;
  - `CloseFunc` — то же.
- [x] **Шаг 2: Тесты `signal_test.go`** (без `t.Parallel`):
  - `TestNotifyContextFirstSignal`: `syscall.Kill(os.Getpid(), syscall.SIGTERM)` → `ctx.Done()` закрыт, `context.Cause(ctx)` — `*SignalError` с `Signal==syscall.SIGTERM` (`errors.As`);
  - `TestNotifyContextSecondSignalExits`: подпроцесс через `os.Args[0] -test.run=TestHelperSecondSignal` с переменной окружения-флагом. Хелпер вызывает `NotifyContext`, сам себе шлёт SIGINT дважды и блокируется. Родитель ожидает код выхода 1 и строку о втором сигнале в stderr;
  - `TestNotifyContextStop` (подпроцесс): хелпер вызывает `NotifyContext`, затем `stop()`, затем шлёт себе SIGTERM. Родитель ожидает завершение сигналом SIGTERM (`ExitError` с `WaitStatus.Signaled()`): подписка снята, сработала обработка по умолчанию.
- [x] **Шаг 3:** `go test ./lifecycle/` → FAIL.
- [x] **Шаг 4: Реализация.**
  - `NotifyContext`: `signal.Notify(ch, os.Interrupt, syscall.SIGTERM)` с буфером 2 и `context.WithCancelCause`. Горутина: первый сигнал → `cancel(&SignalError{sig})`; второй → `slog.Default().Error("lifecycle: second signal, exiting", "signal", sig)` и `os.Exit(1)`. `CancelFunc`: `signal.Stop(ch)`, завершение горутины, `cancel(context.Canceled)`.
  - Godoc: вызывать только из `main`.
  - `Closer`/`CloseFunc`: `Close` в горутине с буферизованным каналом результата и `select` с `ctx.Done()`.
- [x] **Шаг 5:** `go test -race ./lifecycle/` → PASS. **Шаг 6:** запустить `task lint`. **Шаг 7: Коммит:** `feat(lifecycle): Component, Failer, адаптеры, NotifyContext`.

---

### Task 7: lifecycle — App: запуск, откат, остановка, бюджеты

**Файлы:** `lifecycle/lifecycle.go`, `lifecycle/options.go`, `lifecycle/errors.go` (дополнить), `lifecycle/lifecycle_test.go`.

**Интерфейсы:**
- Использует: `Component`, `Failer` (задача 6).
- Предоставляет:
  - `type App`, `func New(opts ...Option) *App`;
  - `func (a *App) Add(name string, c Component, opts ...AddOption)`, `func StopTimeout(d time.Duration) AddOption`;
  - `func (a *App) Run(ctx context.Context) error`;
  - опции `WithLogger`, `WithStartTimeout`, `WithDrainDelay`, `WithShutdownTimeout`, `OnStarted(func())`, `OnShutdown(func())`;
  - `var ErrAlreadyRun = errors.New("lifecycle: Run called twice")`.

Тестовый фейк `fakeComponent` (в `lifecycle_test.go`): журнал событий (`[]string` под mutex, общий для компонентов), настраиваемые ошибки Start/Stop, задержки через `time.After` (под synctest это виртуальное время), опциональный `Failed()` с каналом ёмкости 1.

- [x] **Шаг 1: Тесты** (все через `synctest.Test`; ctx, который отменяется в нужный момент, эмулирует сигнал: `context.WithCancelCause` с `&SignalError{}`):
  - `TestStartStopOrder`: a, b, c → журнал `start a, start b, start c, stop c, stop b, stop a`; `OnStarted` вызван после `start c`; `Run` вернул nil;
  - `TestHooksOrderAndDrain`: `OnShutdown` вызывается сразу после отмены, `stop c` — ровно через `DrainDelay` (10s по умолчанию; проверить `time.Since`);
  - `TestRollbackOnStartError`: b возвращает ошибку → журнал `start a, start b, stop a`, `OnShutdown` не вызван, drain не было (время 0), ошибка содержит `"b"` и `errors.Is` исходной;
  - `TestSignalDuringStart`: b при старте отменяет ctx и возвращает `ctx.Err()` → откат, `Run` вернул nil (ADR 0004 п. 1);
  - `TestStartTimeout`: b ждёт `ctx.Done()` дольше `WithStartTimeout(5s)` → ошибка с `context.DeadlineExceeded`, откат a;
  - `TestStopErrorsJoined`: a и c возвращают ошибки при `Stop` → обе в итоговой ошибке (`errors.Is`), b остановлен;
  - `TestStopBudgets`: `ShutdownTimeout 20s`; a со `StopTimeout(3s)` получает дедлайн ровно 3s (фейк записывает `deadline − now`); компонент без персонального бюджета, если до него израсходовано 18s, получает 2s; после исчерпания бюджета следующий получает 1s;
  - `TestStopOverrun` (фокус ревью 3): c игнорирует ctx в `Stop` (блок до закрытия канала) со `StopTimeout(2s)` → `Run` возвращается, ошибка содержит `c` и `context.DeadlineExceeded`, a и b остановлены; канал закрывается после `Run`;
  - `TestStopCtxNotCanceledByRunCtx`: ctx `Stop` не отменён в момент вызова, хотя ctx `Run` отменён;
  - `TestRunTwice`: второй `Run` → `ErrAlreadyRun`;
  - `TestAddAfterRunPanics`, `TestAddDuplicateNamePanics` (фокус ревью 4), `TestAddNilPanics`.
- [x] **Шаг 2:** `go test ./lifecycle/ -run 'TestStart|TestHooks|TestRollback|TestSignal|TestStop|TestRun|TestAdd'` → FAIL.
- [x] **Шаг 3: Реализация `Run`** по «Семантике Run» из спецификации и ADR 0004.
  - Старт: `startCtx, cancel := context.WithTimeout(ctx, startTimeout)`; перед каждым `Start` проверяется `startCtx.Err()`. Отличие сигнала от таймаута: `ctx.Err() != nil` — штатная остановка, иначе ошибка.
  - Остановка: `stopCtx := context.WithoutCancel(ctx)`; общий дедлайн `begin + shutdownTimeout`. Для каждого компонента `d = min(StopTimeout, остаток)`; если `d < time.Second`, то `d = time.Second`. `Stop` вызывается в горутине с буферизованным результатом, а возврат идёт по результату или по дедлайну (ADR 0004 п. 3).
  - Ошибки: `fmt.Errorf("lifecycle: start %q: %w", ...)` и `"lifecycle: stop %q: %w"`, сборка через `errors.Join`.
  - Логи: `LogAttrs` с `component` и `duration` для каждого Start и Stop; причина остановки — Info для сигнала (`signal` из `*SignalError` через `context.Cause`), Warn для отказа.
- [x] **Шаг 4:** `go test -race ./lifecycle/` → PASS. **Шаг 5:** запустить `task lint test`. **Шаг 6: Коммит:** `feat(lifecycle): App — запуск, откат и остановка с бюджетом`.

---

### Task 8: lifecycle — отказы через Failer

**Файлы:** `lifecycle/lifecycle.go` (дополнить), `lifecycle/failer_test.go`, `lifecycle/example_test.go`.

**Интерфейсы:**
- Использует: `App` (задача 7), `Failer` (задача 6). Новых экспортов нет.

- [x] **Шаг 1: Тесты** (synctest):
  - `TestFailureAfterStart`: b после запуска шлёт ошибку → `OnShutdown`, drain, полный `Stop` всех; `Run` вернул ошибку с `"b"` (`errors.Is` исходной);
  - `TestFailureDuringStart`: a шлёт отказ, пока стартует c (c ждёт 1s) → откат без drain, ошибка с `"a"`;
  - `TestFailureDuringDrain`: сигнал, затем во время drain a шлёт отказ → остановка продолжается, отказ есть в итоговой ошибке, `Run` не nil;
  - `TestClosedFailedChannel`: компонент закрывает канал → это не отказ, `Run` ждёт сигнала и возвращает nil;
  - `TestNoGoroutineLeak`: после возврата `Run` `synctest.Test` завершается без зависания. Сам synctest упадёт, если горутины `App` остались заблокированы;
  - `TestFailedWatchedOnlyAfterStart`: отправка в канал до успешного `Start` не обрабатывается до конца `Start`.
- [x] **Шаг 2:** `go test ./lifecycle/ -run TestFailure|TestClosed|TestNoGoroutine|TestFailedWatched` → FAIL.
- [x] **Шаг 3: Реализация.** После успешного `Start` компонента-`Failer` запускается горутина. Она делает `select` на `Failed()`, `done` (закрывается при выходе из `Run`) и отправляет `failure{name, err}` в общий канал `App`. Если прочитан `nil` (`ok==false`), горутина завершается. Отправка в общий канал — `select` с `done`. Ожидание в фазе «работа»: `select` на `ctx.Done()` и общем канале. В фазах drain и stop общий канал вычитывается неблокирующе: в паузе drain через `select` с таймером, после каждого `Stop` — опрос. Перед возвратом `Run` закрывает `done` и ждёт `sync.WaitGroup` горутин-наблюдателей.
- [x] **Шаг 4:** `go test -race -count=5 ./lifecycle/` → PASS.
- [x] **Шаг 5: `ExampleApp`.** Два `Func`-компонента печатают старт и стоп, ctx отменяется из `OnStarted`, `WithDrainDelay(0)`, `// Output:` фиксирует порядок. Запустить `task lint test` → PASS.
- [x] **Шаг 6: Коммит:** `feat(lifecycle): обработка отказов компонентов через Failer`.

---

### Task 9: otelx — Setup, resource, трейсы, отключение

**Файлы:** `otelx/doc.go`, `otelx/otelx.go`, `otelx/config.go`, `otelx/options.go`, `otelx/resource.go`, `otelx/traces.go`, `otelx/errors.go`, `otelx/otelx_test.go`, `otelx/resource_test.go`.

**Интерфейсы:**
- Использует: `buildinfo.Info` (задача 2).
- Предоставляет:
  - `type Config struct { Disabled bool \`env:"OTEL_SDK_DISABLED" envDefault:"false"\`; TracesExporter string \`env:"OTEL_TRACES_EXPORTER" envDefault:"otlp"\`; MetricsExporter string \`env:"OTEL_METRICS_EXPORTER" envDefault:"prometheus"\` }` с godoc «не префиксовать»;
  - `func (c Config) Validate() error`;
  - `func Setup(ctx context.Context, cfg Config, info buildinfo.Info, opts ...Option) (*Telemetry, error)`;
  - `(*Telemetry).Shutdown(ctx) error`, `MetricsHandler() http.Handler`, `TracerProvider() trace.TracerProvider`, `MeterProvider() metric.MeterProvider`;
  - опции `WithLogger(*slog.Logger)`, `WithSpanExporter(sdktrace.SpanExporter)`, `WithMetricExporter(sdkmetric.Exporter)` (тестовые подмены для `otlp`);
  - `var ErrGRPCProtocol`.

Тесты меняют глобальное состояние OTel и env, поэтому идут без `t.Parallel()`. Глобальные провайдеры восстанавливаются в `t.Cleanup`.

- [x] **Шаг 1: Тесты `otelx_test.go`:**
  - `TestConfigValidate` (фокус ревью 5): `TracesExporter:"jaeger"` → ошибка с `OTEL_TRACES_EXPORTER`; `MetricsExporter:"console"` → ошибка с `OTEL_METRICS_EXPORTER`;
  - `TestGRPCProtocolRejected`: для каждой из `OTEL_EXPORTER_OTLP_PROTOCOL`, `OTEL_EXPORTER_OTLP_TRACES_PROTOCOL`, `OTEL_EXPORTER_OTLP_METRICS_PROTOCOL` = `grpc` → `errors.Is(err, ErrGRPCProtocol)`, в тексте есть `http/protobuf`;
  - `TestDisabled`: `Disabled:true` → `otel.GetTracerProvider()` — noop (span не записывается: `!span.SpanContext().IsValid()`), `MetricsHandler` отвечает 404, `Shutdown` возвращает nil;
  - `TestShutdownFlushesSpans`: `WithSpanExporter(tracetest.NewInMemoryExporter())`, span создан и завершён → после `Shutdown` в экспортёре один span;
  - `TestTracesNone`: `TracesExporter:"none"` → span имеет валидный `SpanContext` (trace_id в логах работает);
  - `TestPropagator`: `otel.GetTextMapPropagator().Fields()` содержит `traceparent` и `baggage`;
  - `TestExportErrorsToSlog`: `otel.Handle(errors.New("x"))` → в логе запись Warn с `x`;
  - `TestPartialSetupCleanup` (внутренний тест пакета): через неэкспортируемое поле `options.newMeterProvider` шаг метрик возвращает ошибку → `Setup` вернул её, а созданный `TracerProvider` остановлен (span-экспортёр из `WithSpanExporter` получил `Shutdown`).
- [x] **Шаг 2: Тесты `resource_test.go`:**
  - `TestResourceAttrs`: есть `service.name`, `service.version`, `deployment.environment.name` из `Info`, `host.name`, `process.pid`; **нет** `process.command_args`;
  - `TestResourceOverridesEnv`: `OTEL_SERVICE_NAME=other` и `OTEL_RESOURCE_ATTRIBUTES=service.name=x,k8s.pod.name=p` → `service.name` из `Info`, `k8s.pod.name=p`, в логе предупреждение о расхождении;
  - `TestResourceNoSchemaConflict`: сборка без ошибки, `SchemaURL()==semconv.SchemaURL`.
- [x] **Шаг 3:** `go test ./otelx/` → FAIL.
- [x] **Шаг 4: Реализация.**
  - Порядок в `Setup`: `cfg.Validate`, проверка протокола (`os.Getenv` трёх переменных), resource, `otel.SetErrorHandler`, propagator `propagation.NewCompositeTextMapPropagator(TraceContext{}, Baggage{})`, трейсы, метрики (задача 10). При ошибке закрывается всё созданное.
  - Resource: `resource.New(ctx, WithSchemaURL(semconv.SchemaURL), WithTelemetrySDK(), WithHost(), <process-детекторы без args из ADR 0001>, WithFromEnv(), WithAttributes(semconv.ServiceName, ServiceVersion, DeploymentEnvironmentName))`. Последняя опция перекрывает env — тест это подтверждает. semconv — `go.opentelemetry.io/otel/semconv/v1.45.0`.
  - Трейсы: `otlp` → `otlptracehttp.New(ctx)` (или подмена) + `sdktrace.WithBatcher`; `none` → провайдер без экспортёра. Sampler не задаётся: SDK сам читает `OTEL_TRACES_SAMPLER`, по умолчанию `parentbased_always_on`.
  - `Disabled`: `otel.SetTracerProvider(tracenoop.NewTracerProvider())` и `SetMeterProvider(metricnoop.NewMeterProvider())`.
- [x] **Шаг 5:** `go test -race ./otelx/` → PASS. **Шаг 6:** запустить `task lint test` (включая `archtest`: gRPC только через `otlptracehttp`). **Шаг 7: Коммит:** `feat(otelx): Setup, resource, трейсы`.

---

### Task 10: otelx — метрики и Prometheus

**Файлы:** `otelx/metrics.go`, `otelx/metrics_test.go`, `otelx/testdata/prometheus-names.golden`, `otelx/example_test.go`.

**Интерфейсы:**
- Использует: `Setup`, `Telemetry`, `WithMetricExporter` (задача 9). Новых экспортов нет.

- [x] **Шаг 1: Тесты:**
  - `TestPrometheusHandler`: при `MetricsExporter:"prometheus"` GET на `MetricsHandler()` → 200, тело содержит runtime-метрику OTel `go.goroutine.count` в виде `go_goroutine_count`, `process_cpu_seconds_total` и `target_info`. Если экспортёр переводит имя иначе, зафиксировать фактическое имя в тесте и ADR;
  - `TestPrometheusNameTranslationGolden`: на `MeterProvider()` создаются гистограмма `platform.pg.pool.acquire.duration` (unit `s`), счётчик `platform.test.requests` (unit `{request}`) и up-down-счётчик `platform.test.active` (unit `1`), всё записывается. Затем из вывода хендлера извлекаются строки `# TYPE` для `platform_*` и сравниваются с `testdata/prometheus-names.golden` (флаг `-update` перезаписывает). Golden содержит `platform_pg_pool_acquire_duration_seconds histogram`;
  - `TestOTLPMetrics`: `MetricsExporter:"otlp"` + `WithMetricExporter(fake)` → после записи и `Shutdown` фейк получил данные; `MetricsHandler` отвечает 404;
  - `TestMetricsNone`: noop, 404;
  - `TestNoGoCollectorDuplication`: в выводе нет `go_memstats_` (Go-коллектор `client_golang` не добавлен).
- [x] **Шаг 2:** `go test ./otelx/ -run 'TestPrometheus|TestOTLPMetrics|TestMetricsNone|TestNoGo'` → FAIL.
- [x] **Шаг 3: Реализация.**
  - `prometheus`: `reg := prometheus.NewRegistry()`; `reg.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))`; `otelprom.New(otelprom.WithRegisterer(reg), otelprom.WithTranslationStrategy(otlptranslator.UnderscoreEscapingWithSuffixes))`; `MetricsHandler` = `promhttp.HandlerFor(reg, promhttp.HandlerOpts{})`.
  - `otlp`: `otlpmetrichttp.New(ctx)` (или подмена) + `sdkmetric.NewPeriodicReader`.
  - `none`: noop, `MetricsHandler` = `http.NotFoundHandler()`.
  - Для `prometheus` и `otlp`: `runtime.Start(runtime.WithMeterProvider(mp))`.
  - `Shutdown` = `errors.Join(tp.ForceFlush, tp.Shutdown, mp.ForceFlush, mp.Shutdown)` с префиксом `otelx:`.
- [x] **Шаг 4:** `go test -race ./otelx/` → PASS.
- [x] **Шаг 5: `ExampleSetup`** (`OTEL_TRACES_EXPORTER=none` через `Config`, вывод кода ответа `MetricsHandler`). Запустить `task lint test` → PASS.
- [x] **Шаг 6: Коммит:** `feat(otelx): метрики, Prometheus-хендлер, golden трансляции имён`.

---

### Task 11: Пример сборки, документация, финальная проверка

**Файлы:** `lifecycle/example_app_test.go`, `README.md`, `CHANGELOG.md`, `docs/adr/` (новые решения, если появились).

**Интерфейсы:**
- Использует: публичные API задач 2–10. Именно здесь проверяется, что они склеиваются.

- [x] **Шаг 1: `Example_service`** в `lifecycle/example_app_test.go` (package `lifecycle_test`). Повторяет `run()` из спецификации:
  - `config.Load` с `WithEnvironment(SERVICE_NAME=demo, OTEL_TRACES_EXPORTER=none)`, `buildinfo.New`, `logx.New` с `WithWriter(io.Discard)`, `otelx.Setup`, `defer tel.Shutdown`, `health.New`;
  - `lifecycle.New` с `OnStarted(hl.MarkStarted)`, `OnShutdown(hl.MarkShuttingDown)`, `WithDrainDelay(0)`;
  - `Add` двух `Func`-компонентов;
  - отмена ctx из `OnStarted` после печати `hl.Ready(ctx).OK`.

  `// Output:` показывает `ready: true`, порядок stop и `run: <nil>`.
- [x] **Шаг 2:** `go test -run Example_service ./lifecycle/` → PASS.
- [x] **Шаг 3: `README.md`.** Минимальный пример (сокращённый `run()`), таблица переменных окружения из спецификации, контракт с чартом (`terminationGracePeriodSeconds` ≥ 40s, `startupProbe` > `StartTimeout`), требование ldflags в Dockerfile, исключение по gRPC (ссылка на ADR 0002), направление импортов пакетов.
- [x] **Шаг 4: `CHANGELOG.md`.** Раздел `## [0.1.0] - <дата>` с пакетами и ссылками на ADR.
- [x] **Шаг 5: Полный прогон.** Запустить `task lint test test-integration cover vuln`. Ожидается: lint чистый; тесты PASS с `-race`; покрытие ≥ 80% у `lifecycle`, `health`, `config`, `logx`, `otelx`; govulncheck `No vulnerabilities found`. Затем прогнать тесты на N-1: `GOTOOLCHAIN=go1.26.12 go test -race ./...` → PASS.
- [x] **Шаг 6: Ревью diff всей ветки:** гонки, утечки горутин, необработанные ошибки, соответствие соглашениям (superpowers:requesting-code-review).
- [x] **Шаг 7: Коммит и тег `v0.1.0`** — только после явного согласия пользователя. Напомнить пользователю про правку соглашений в `template` (ADR 0002).
