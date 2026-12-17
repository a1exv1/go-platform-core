# platform-go/core — дизайн

Статус: утверждена · 2026-12-16 · ред. 3: поправки по итогам реализации v0.1.0

> **Источник правды для контракта — код `core` v0.1.0:** godoc, README и [ADR в репозитории core](https://gitlab.com/platform-go/core/-/tree/main/docs/adr). Этот документ — исходный дизайн. Отклонения, принятые при реализации, перечислены в разделе «Поправки по итогам реализации» в конце и внесены в текст там, где они меняют контракт для `httpserver` и `pg`.

Общие правила (стиль API, ошибки, тесты, CI) описаны в [Соглашениях platform-go](../../platform/conventions.md). Здесь они не повторяются, но обязательны.

## Зачем

`core` — базовая библиотека для Go-микросервисов из шаблона `platform-go/template`. Она закрывает то, что нужно каждому сервису независимо от транспорта и хранилища: запуск и корректную остановку, конфигурацию из окружения, логирование, телеметрию и health-пробы для Kubernetes.

Сейчас этот код каждый сервис пишет по-своему. Часто его выносят в набор мелких библиотек (логгер, трейсинг, сервер, загрузчик конфига) и вдобавок используют kratos только ради запуска приложения. `core` заменяет этот набор одной лёгкой библиотекой без фреймворка.

Остальные библиотеки платформы (`httpserver`, `pg`) реализуют интерфейсы `core`. Поэтому `core` делается первой, и её API — контракт для всех остальных.

## Цели

- Сервис собирается в `main`/`bootstrap` вручную, примерно в 30 строк. Порядок запуска и остановки задаётся явно и читается из кода.
- Graceful shutdown в Kubernetes правильный «из коробки»: readiness переключается в 503, пауза на распространение изменений endpoints, остановка компонентов в обратном порядке с бюджетом времени, сброс телеметрии.
- Конфигурация только из переменных окружения (12-factor), с валидацией при старте и без утечки секретов в логи.
- trace_id и span_id автоматически попадают в каждую запись лога, сделанную `*Context`-методом.
- Трейсы и метрики настраиваются стандартными переменными `OTEL_*`. Метрики можно отдать в формате Prometheus через `http.Handler`.

## Не цели

- HTTP- и Connect-серверы, middleware, debug-сервер — это `platform-go/httpserver`. `core` только отдаёт `http.Handler` для проб и метрик и программный API здоровья.
- Работа с БД — это `platform-go/pg`.
- Конфигурация из файлов, флагов, Consul или Vault.
- DI-контейнер, автоматическое связывание, рефлексия по структурам сервиса.
- Доменные ошибки и их перевод в транспортные коды.
- Отправка логов через OTLP по умолчанию. Логи пишутся в stdout и собираются агентом кластера.

## Анти-цели

Если получилось хоть что-то из этого, библиотека провалена, даже когда всё работает:
- Сервис не может обойтись без какого-то пакета `core`. Пакеты должны использоваться по отдельности.
- Порядок остановки скрыт, неочевиден или зависит от регистрации где-то в глубине.
- `core` тянет тяжёлые зависимости, в том числе транзитивно: `google.golang.org/grpc`, pgx, kratos, viper. Поэтому OTLP поддерживается только по `http/protobuf`, а `autoexport` не используется: он линкует gRPC-экспортёры. **Уточнение после реализации:** `otlptracehttp` сам транзитивно тянет gRPC-стабы из `proto/otlp`. Это принято как временное исключение только для `otelx`, см. ADR 0002 в репозитории `core`.
- Чтобы прочитать конфиг, нужно знать магию библиотеки, а не просто смотреть на теги структуры.

## Подходы, которые рассматривались

| Подход | Суть | Почему нет / да |
|---|---|---|
| Сначала каркас внутри эталонного сервиса, потом выносить | Код живёт в `template/internal/platform`, библиотеки выделяются после | Отклонён пользователем: библиотеки нужны раньше шаблона и делаются отдельными агентами |
| Мелкие репозитории (`lifecycle`, `config`, `log`, `otel`, `health`) | Набор мелких библиотек на каждую задачу | Пять тесно связанных репозиториев, согласовывать версии больно |
| Фреймворк (fx, kratos app) | Контейнер управляет запуском | Рефлексия, ошибки только во время выполнения, скрытый порядок |
| **Выбран: модуль `core` с независимыми пакетами** | Лёгкие зависимости в `core`, тяжёлые (`httpserver`, `pg`) в своих модулях | Одна версия для тесно связанных частей, пакеты используются по отдельности |

## Пакеты

```
core/
├── lifecycle/   # App, Component, порядок запуска и остановки, сигналы
├── config/      # Load[T], Secret, Validator
├── buildinfo/   # Version/Commit через ldflags, Info сервиса
├── logx/        # фабрика *slog.Logger, trace-корреляция, атрибуты из ctx
├── otelx/       # провайдеры traces/metrics, Prometheus-хендлер
└── health/      # проверки, программный API и хендлеры live/ready/startup
```

Зависимости пакетов:

| Пакет | Пакеты `core` | Внешние зависимости |
|---|---|---|
| `lifecycle` | — | stdlib |
| `health` | — | stdlib |
| `buildinfo` | — | stdlib |
| `config` | — | `caarlos0/env/v11` |
| `logx` | `buildinfo` | `go.opentelemetry.io/otel/trace` |
| `otelx` | `buildinfo` | OTel SDK, `otlptracehttp`, `otlpmetrichttp`, `exporters/prometheus`, `prometheus/client_golang` (registry, promhttp), `contrib/instrumentation/runtime` |

`lifecycle` не знает про `health`, они связываются хуками (см. «Связка и остановка в Kubernetes»).

### lifecycle

```go
// Component — всё, что запускается и останавливается вместе с сервисом.
type Component interface {
    // Start запускает компонент и возвращается, когда он готов к работе.
    // Долгую работу (Serve, цикл консьюмера) Start запускает в горутине.
    // Отмена ctx означает, что запуск прерван: вернуть ошибку.
    // ctx живёт только на время Start: для фоновой работы его не сохранять.
    Start(ctx context.Context) error
    // Stop корректно останавливает компонент и возвращается не позже дедлайна ctx,
    // даже если нижележащий ресурс не умеет ctx (тогда закрытие уходит в горутину).
    // Вызывается только для компонентов, у которых Start завершился успешно.
    Stop(ctx context.Context) error
}

// Failer — необязательный интерфейс: фоновая работа компонента может упасть
// после успешного Start (например, Serve вернул ошибку). Контракт — ниже.
type Failer interface {
    Failed() <-chan error
}

type App struct{ /* ... */ }

func New(opts ...Option) *App

// Add регистрирует компонент. Запуск идёт в порядке Add, остановка — в обратном.
// name используется в логах и ошибках.
func (a *App) Add(name string, c Component, opts ...AddOption)

// StopTimeout — персональный бюджет на Stop компонента (см. «Остановка»).
func StopTimeout(d time.Duration) AddOption

// Run запускает компоненты, ждёт сигнала или отказа, останавливает сервис.
func (a *App) Run(ctx context.Context) error

// Адаптеры.
func Func(start, stop func(ctx context.Context) error) Component // любая из функций может быть nil
func Closer(c io.Closer) Component                               // Stop: Close в горутине, возврат по ctx.Done
// Плюс вариант для func() error без ctx — имя на усмотрение исполнителя.

// NotifyContext отменяет ctx по первому SIGINT/SIGTERM; context.Cause(ctx)
// возвращает *SignalError{Signal os.Signal}. Второй сигнал немедленно
// завершает процесс (код 128+номер сигнала, запись в лог) — для двойного Ctrl+C локально.
// Реализуется на signal.Notify со своим циклом, а не обёрткой над
// signal.NotifyContext: тот после первого сигнала поглощает последующие.
// Вызывается только из main; App о сигналах не знает.
func NotifyContext(parent context.Context) (context.Context, context.CancelFunc)

type SignalError struct{ Signal os.Signal }
```

Опции `App`:

| Опция | По умолчанию | Смысл |
|---|---|---|
| `WithLogger(*slog.Logger)` | `slog.Default()` | логи событий запуска и остановки |
| `WithStartTimeout(d)` | 30s | общий лимит на запуск всех компонентов |
| `WithDrainDelay(d)` | 10s | пауза между началом остановки и `Stop` компонентов (см. «Связка и остановка в Kubernetes») |
| `WithShutdownTimeout(d)` | 20s | общий лимит на `Stop` всех компонентов, drain сюда не входит |
| `OnStarted(func())` | — | после успешного запуска всех компонентов; можно передавать несколько раз. **Хук не блокируется** |
| `OnShutdown(func())` | — | первым делом при начале остановки, до паузы drain; можно передавать несколько раз. **Хук не блокируется** |

Хуки вызываются синхронно и до начала бюджета `ShutdownTimeout`, поэтому обязаны вернуться сразу; длительная работа — в `Start`/`Stop`. Отсюда требование к `httpserver`: `Drain()` не блокируется ([ADR 0012 core](https://gitlab.com/platform-go/core/-/blob/main/docs/adr/0012-review-2026-12-17.md)). Неположительные таймауты в опциях вызывают панику в самой функции опции (ошибка программиста), `WithLogger(nil)` означает `slog.Default()`.

**Паника** в `Start`, `Stop`, адаптерах и хуках перехватывается и превращается в ошибку `panicked: <значение>` со стеком: паника в `Start` и `OnStarted` — ошибка запуска с откатом, в `Stop` и `OnShutdown` — попадает в итоговую ошибку, остановка продолжается.

Семантика `Run`:

1. **Запуск.**
   - Компоненты стартуют последовательно в порядке `Add`, под общим `StartTimeout`. Перед каждым `Start` `App` проверяет `ctx`.
   - Если `Start` вернул ошибку или пришёл отказ уже запущенного компонента, `App` откатывает запущенные компоненты: останавливает их в обратном порядке, без `OnShutdown` и без паузы drain. `Run` возвращает ошибку с именем компонента.
   - **Сигнал во время запуска — не ошибка.** Если запуск прерван отменой `ctx` (причина — `*SignalError`), откат выполняется так же, а `Run` возвращает `nil`. Иначе удаление пода при раскатке давало бы ложный `exit 1`.
2. **Ожидание.** `Run` ждёт первого из событий: отмена `ctx` или ошибка из `Failed()` любого компонента. Причина пишется в лог как событие: сигнал на уровне Info, отказ компонента на уровне Warn с именем компонента. Полную ошибку логирует один раз `main`.
3. **Остановка.**
   - Вызываются хуки `OnShutdown`.
   - Пауза `DrainDelay`. Прервать её может только второй сигнал, через `NotifyContext`, принудительным завершением процесса.
   - Компоненты останавливаются последовательно в обратном порядке. Контекст для `Stop` не наследует отмену от `ctx` из `Run`.
   - **Бюджет.** Общий бюджет — `ShutdownTimeout`. Дедлайн `Stop` компонента — меньшее из его `StopTimeout` (если задан) и окна `max(остаток общего бюджета, 1s)`: даже при почти исчерпанном бюджете каждый компонент получает не меньше 1s ([ADR 0012 core](https://gitlab.com/platform-go/core/-/blob/main/docs/adr/0012-review-2026-12-17.md)). Худший случай — `ShutdownTimeout` + до 1s на компонент.
   - Ошибки `Stop` не прерывают остановку остальных компонентов и собираются через `errors.Join`.
   - Если отказ компонента пришёл во время drain или `Stop`, он пишется в лог и добавляется в итоговую ошибку.
4. **Результат.** `nil`, если остановка произошла по сигналу и ошибок `Stop` не было. Иначе — `errors.Join` причины отказа и ошибок `Stop`.
5. **Контракт `Failer`.** Обязателен для `httpserver`, `pg` и любых других реализаций:
   - `Failed()` возвращает один и тот же канал на всё время жизни компонента. Канал буферизован (ёмкость 1). Компонент делает не более одной неблокирующей отправки ненулевой ошибки.
   - Компонент никогда не закрывает канал. Если `App` всё же прочитал `nil` из закрытого канала, он перестаёт следить за этим каналом и не считает это отказом.
   - После вызова `Stop` компонент в канал не пишет: `http.ErrServerClosed` — не отказ.
   - `App` следит за каналом с момента успешного `Start` компонента. Его внутренние горутины завершаются вместе с `Run`, а не по закрытию каналов, иначе утечка и зависание тестов под synctest.
   - Отказ после полного запуска обрабатывается как сигнал, но без паузы drain: `OnShutdown`, `Stop`. Сервис уже неисправен, и пауза только задержала бы перезапуск ([ADR 0009 core](https://gitlab.com/platform-go/core/-/blob/main/docs/adr/0009-lifecycle-failure-shutdown-and-exit-code.md)).
6. **Повторный вызов.** `Run` вызывается один раз, повторный вызов возвращает ошибку. `Add` после `Run` вызывает панику: это ошибка программиста.

Пример `main` (контракт удобства; итоговый вид шаблона может отличаться):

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
    if err != nil { return err }
    info := buildinfo.New(cfg.Service)
    log := logx.New(cfg.Log, info)
    logx.SetDefault(log)

    tel, err := otelx.Setup(ctx, cfg.OTel, info, otelx.WithLogger(log))
    if err != nil { return err }
    // Телеметрия — не компонент App: её сброс не делит бюджет с остальными
    // и выполняется даже при ошибке между Setup и Run.
    defer func() {
        sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
        defer cancel()
        err = errors.Join(err, tel.Shutdown(sctx))
    }()

    hl := health.New(health.WithLogger(log))
    app := lifecycle.New(
        lifecycle.WithLogger(log),
        lifecycle.OnStarted(hl.MarkStarted),
        lifecycle.OnShutdown(hl.MarkShuttingDown),
        // lifecycle.OnShutdown(srv.Drain) — httpserver: выключить keep-alive
    )
    // Порядок Add для шаблона: debug → postgres → http.
    // Debug-сервер (пробы, /metrics, pprof) останавливается последним из серверов.
    // app.Add("debug", debugSrv)                                   // httpserver
    // app.Add("postgres", pool, lifecycle.StopTimeout(5*time.Second)) // pg
    // app.Add("http", srv)                                         // httpserver
    return app.Run(ctx)
}
```

### config

```go
// Load читает переменные окружения в T (caarlos0/env v11, ParseAs),
// затем вызывает Validate() у всех вложенных структур, реализующих
// Validator, и у самой T (ADR 0006 core). Ошибки парсинга собираются
// целиком, а не по первой.
func Load[T any](opts ...Option) (T, error)

type Validator interface{ Validate() error }

// Secret — строка, которая не утекает: String(), GoString(), LogValue(),
// MarshalJSON/MarshalText возвращают "***". Значение — через Value().
// Значение хранится за указателем, поэтому и в неэкспортируемом поле
// fmt печатает адрес, а не секрет (ADR 0006 core). Из env читается через
// UnmarshalText, в коде создаётся через NewSecret.
type Secret struct{ /* *string */ }

func NewSecret(s string) Secret
```

- Опции `Load`: `WithPrefix(string)` и `WithEnvironment(map[string]string)` для тестов вместо `os.Environ`.
- `Load` вызывает `Validate` у вложенных структур автоматически (ADR 0006 core). Корневой `Validate` сервиса проверяет только связи между полями и не вызывает вложенные.
- `.env`-файлы не поддерживаются, локально — direnv (`.envrc`, не коммитится; в репозитории лежит `.env.example`).

### buildinfo

```go
// Задаются при сборке: -ldflags "-X gitlab.com/platform-go/core/buildinfo.version=... -X ...commit=..."
var version, commit = "", ""

type Config struct {
    Name        string `env:"SERVICE_NAME,required"`
    Environment string `env:"SERVICE_ENV" envDefault:"local"`
}

type Info struct{ Name, Version, Commit, Environment string }

func New(cfg Config) Info
```

Если `version` и `commit` не заданы, берутся из `debug.ReadBuildInfo()` (версия main-модуля, `vcs.revision`). Если и там пусто, ставятся `dev`/`unknown`. В Docker-сборке `.git` обычно исключён, поэтому шаблон **обязательно** передаёт ldflags в Dockerfile. Это требование к шаблону, его стоит отметить в godoc.

### logx

```go
type Config struct {
    Level  slog.Level `env:"LOG_LEVEL" envDefault:"info"`
    Format string     `env:"LOG_FORMAT" envDefault:"json"` // json | text
    Source bool       `env:"LOG_SOURCE" envDefault:"false"`
}

func New(cfg Config, info buildinfo.Info, opts ...Option) *slog.Logger
func SetDefault(l *slog.Logger)

// Атрибуты, сохранённые в ctx, добавляются к каждой записи *Context-методов.
func With(ctx context.Context, attrs ...slog.Attr) context.Context
```

- **Базовые атрибуты.** Каждая запись получает `service`, `version` и `env`. Если в ctx есть валидный span, добавляются `trace_id` и `span_id`.
- **Реализация.** Это обёртка над `slog.Handler`. Поля из ctx добавляются в `Handle`, обёртка корректно работает с `WithAttrs` и `WithGroup`.
- **Вывод.** По умолчанию `os.Stdout`. Для тестов есть `WithWriter(io.Writer)`.
- **Расширение.** Опция `WithHandler(slog.Handler)` добавляет дополнительный хендлер через `slog.NewMultiHandler`. Так позже можно подключить мост OTel Logs, не меняя `core`. Своего OTLP-экспорта логов в `core` нет (см. «Не цели»).

### otelx

```go
type Config struct {
    Disabled        bool   `env:"OTEL_SDK_DISABLED" envDefault:"false"`         // стандарт OTel
    TracesExporter  string `env:"OTEL_TRACES_EXPORTER" envDefault:"otlp"`        // otlp | none
    MetricsExporter string `env:"OTEL_METRICS_EXPORTER" envDefault:"prometheus"` // prometheus | otlp | none
    // Endpoint, заголовки, таймауты, sampler (OTEL_EXPORTER_OTLP_*, OTEL_TRACES_SAMPLER*)
    // читают сами otlptracehttp/otlpmetrichttp/SDK — в Config не дублируются.
}

type Telemetry struct{ /* ... */ }

func Setup(ctx context.Context, cfg Config, info buildinfo.Info, opts ...Option) (*Telemetry, error)

func (t *Telemetry) Shutdown(ctx context.Context) error // ForceFlush + Shutdown провайдеров
func (t *Telemetry) MetricsHandler() http.Handler      // prometheus: promhttp по своему registry; иначе 404
func (t *Telemetry) TracerProvider() trace.TracerProvider
func (t *Telemetry) MeterProvider() metric.MeterProvider
```

Опции: `WithLogger(*slog.Logger)` и тестовые подмены экспортёров. `Setup` регистрирует глобально провайдеры, propagator (W3C tracecontext + baggage) и `otel.SetErrorHandler`, который пишет ошибки экспорта в slog на уровне Warn. Без него ошибки уходят неструктурированным текстом в stderr.

**Экспортёры `otelx` выбирает сам, по `Config`. `autoexport` не используется:**

| Значение | Трейсы | Метрики |
|---|---|---|
| `otlp` | `otlptracehttp` | `otlpmetrichttp` (periodic reader) |
| `prometheus` | — | `exporters/prometheus` с `WithRegisterer(собственный registry)`; `MetricsHandler()` = `promhttp.HandlerFor(registry)` |
| `none` | `TracerProvider` без экспортёра: trace_id в логах продолжает работать | noop |

- **Протокол OTLP.** Если `OTEL_EXPORTER_OTLP_PROTOCOL` (или `..._TRACES_`/`..._METRICS_`-вариант) равен `grpc`, `Setup` возвращает ошибку с понятным текстом. Поддерживается только `http/protobuf` (см. «Анти-цели»).
- **Пространство имён `OTEL_*`.**
  - Это стандарт OTel, эти переменные никогда не префиксуют. Сервис встраивает `otelx.Config` без `envPrefix`, и это записано в godoc `Config`.
  - Намеренных отличий от стандартных значений по умолчанию одно: `OTEL_METRICS_EXPORTER=prometheus` (стандарт — `otlp`), потому что метрики снимает Prometheus с debug-порта.
  - Локально без коллектора задают `OTEL_TRACES_EXPORTER=none`: шаблон делает это в `.env.example` и задаче `task run`. Иначе экспорт будет сыпать ошибками.
- **Resource.**
  - Атрибуты `service.name`, `service.version`, `deployment.environment.name` берутся из `buildinfo.Info`. К ним добавляются детекторы host и process без `process.command_args`: в аргументах бывают секреты. Плюс `OTEL_RESOURCE_ATTRIBUTES`, через который чарт передаёт `k8s.pod.name` и `k8s.namespace.name`.
  - Источник правды для имени — `SERVICE_NAME`. Значения из `buildinfo` перекрывают `OTEL_SERVICE_NAME`/`OTEL_RESOURCE_ATTRIBUTES`. Если `OTEL_SERVICE_NAME` расходится с `SERVICE_NAME`, `Setup` пишет предупреждение.
  - Слияние с `resource.Default()` может упасть на конфликте schema URL. Нужно покрыть тестом и выбрать стратегию: собирать resource без `Default()` или с единым schema URL.
- **Метрики Prometheus.**
  - Runtime-метрики Go через `contrib/instrumentation/runtime`. В собственный registry добавляется `collectors.NewProcessCollector`, потому что OTel-метрики не дают `process_*`. Go-коллектор `client_golang` не добавляется: дублировал бы runtime-метрики.
  - Стратегия трансляции имён OTel → Prometheus (экранирование точек, суффиксы единиц и `_total`) фиксируется явно в коде и в тесте, чтобы обновление экспортёра не сломало дашборды. Пример: `platform.pg.pool.acquire.duration` → `platform_pg_pool_acquire_duration_seconds`.
- **Отключение.** При `OTEL_SDK_DISABLED=true` глобально ставятся noop-провайдеры, `Shutdown` ничего не делает, `MetricsHandler()` отдаёт 404.
- **Sampler.** По умолчанию `parentbased_always_on`, меняется стандартной `OTEL_TRACES_SAMPLER`.

### health

```go
type Checker interface {
    Name() string
    Check(ctx context.Context) error
}

func CheckFunc(name string, fn func(ctx context.Context) error) Checker

type Health struct{ /* ... */ }

func New(opts ...Option) *Health // WithLogger

func (h *Health) AddReadiness(c Checker, opts ...CheckOption)
func (h *Health) AddLiveness(c Checker, opts ...CheckOption)

// CheckOption
func WithTimeout(d time.Duration) CheckOption // по умолчанию 800ms (ADR 0008 core)
func Optional() CheckOption                   // видна в отчёте, но не влияет на итоговый статус

func (h *Health) MarkStarted()
func (h *Health) MarkShuttingDown()

// Программный API — для grpchealth в httpserver, для тестов, для других транспортов.
func (h *Health) Live(ctx context.Context) Report
func (h *Health) Ready(ctx context.Context) Report
func (h *Health) Started() bool

type Report struct {
    OK     bool
    Checks map[string]CheckResult // имя → результат (ADR 0003 core)
}

type CheckResult struct {
    Err      error // nil — проверка прошла
    Optional bool  // не влияет на Report.OK
}
// До MarkStarted и после MarkShuttingDown проверки не запускаются: Ready возвращает
// псевдопроверку "started" (ErrNotStarted) или "shutdown" (ErrShuttingDown).
// Пустое, повторное или зарезервированное ("started", "shutdown") имя проверки — паника.

// HTTP-обёртки над программным API.
func (h *Health) LiveHandler() http.Handler    // /livez
func (h *Health) ReadyHandler() http.Handler   // /readyz
func (h *Health) StartupHandler() http.Handler // /startupz
```

| Проба | 200 | 503 |
|---|---|---|
| live | все обязательные liveness-проверки прошли; по умолчанию проверок нет | упала обязательная liveness-проверка |
| startup | вызван `MarkStarted` | до `MarkStarted` |
| ready | запущен, не останавливается, все обязательные readiness-проверки прошли | до `MarkStarted` и после `MarkShuttingDown` (**проверки не запускаются**) или если упала обязательная проверка |

- **Каскадный отказ.** Godoc `AddReadiness` прямо предупреждает: проверка общей зависимости (БД, брокер) в readiness при её сбое разом выводит из балансировки все поды. По умолчанию в readiness должны быть только локальные условия. Внешние зависимости добавляются осознанно или как `Optional()`. Liveness никогда не проверяет внешние зависимости, это тоже записано в godoc `AddLiveness`.
- **Выполнение.** Проверки внутри одного запроса выполняются параллельно, у каждой свой таймаут.
- **Формат ответа** — как у kube-apiserver. Без параметров тело `ok`/`fail` (text/plain). С `?verbose` — построчно по проверкам. Ошибки показываются только с `?verbose`.
- **Логирование.** Ошибки проверок не логируются на каждый запрос, только смена состояния (ok ↔ fail) каждой проверки.

## Связка и остановка в Kubernetes

Почему нужна пауза. Удаление пода само помечает его endpoint как `ready=false` в EndpointSlice сразу после `deletionTimestamp`, независимо от `/readyz`. Но до kube-proxy, ingress-контроллеров и облачных балансировщиков это изменение доходит асинхронно, за секунды. Всё это время новые запросы ещё приходят в под. Пауза `DrainDelay` (10s по умолчанию) покрывает это распространение. Переключение `/readyz` в 503 через `OnShutdown(hl.MarkShuttingDown)` нужно для балансировщиков с собственными health-check и для наглядности, но основную работу делает пауза.

Выбранная модель: **пауза внутри приложения, без `preStop` в чарте.** `preStop.sleep` выполняется до SIGTERM, поэтому с паузой приложения он сложится: ожидание удвоится, а readiness во время него не переключится. Если позже понадобится `preStop`, `DrainDelay` нужно уменьшить на ту же величину. Решение фиксируется в ADR чарта.

Долгоживущие соединения. HTTP keep-alive, а также HTTP/2, на котором работают gRPC и Connect, продолжают слать запросы по уже открытым соединениям и во время паузы. Поэтому `httpserver` даёт метод `Drain()`, который вешается на `OnShutdown`: он выключает keep-alive (ответы идут с `Connection: close`, для HTTP/2 уходит GOAWAY), и клиенты переподключаются к другим подам.

Контракт с чартом: `terminationGracePeriodSeconds` ≥ `DrainDelay` + `ShutdownTimeout` + сброс телеметрии + запас = 10 + 20 + 5 + 5 = **40s** для значений по умолчанию. Если общий бюджет `Stop` исчерпан, каждый следующий компонент всё равно получает до 1s, поэтому в худшем случае остановка длится на (N−1)s дольше `ShutdownTimeout`, где N — число компонентов. Запас должен это покрывать. Тот же контракт в другую сторону: `startupProbe.failureThreshold × periodSeconds` > `StartTimeout`.

## Переменные окружения (без префикса)

| Переменная | По умолчанию | Пакет |
|---|---|---|
| `SERVICE_NAME` | обязательна | buildinfo |
| `SERVICE_ENV` | `local` | buildinfo |
| `LOG_LEVEL` | `info` | logx |
| `LOG_FORMAT` | `json` | logx |
| `LOG_SOURCE` | `false` | logx |
| `OTEL_SDK_DISABLED` | `false` | otelx |
| `OTEL_TRACES_EXPORTER` | `otlp` | otelx |
| `OTEL_METRICS_EXPORTER` | `prometheus` (стандарт OTel: `otlp`) | otelx |
| прочие стандартные `OTEL_*` | по спецификации OTel | экспортёры/SDK |

`OTEL_*` никогда не префиксуются. Тайминги `lifecycle` задаются опциями, а не через env. Шаблон сам решает, выносить ли их в конфиг.

## Тестирование

- **lifecycle.** Порядок запуска и остановки. Откат при ошибке `Start`. Сигнал во время запуска даёт `nil`. Отказ через `Failer` во время запуска, после запуска, во время drain. Закрытый канал. Персональные и общий бюджеты `Stop`, минимальное окно после исчерпания. `errors.Join`. Отсутствие утечки горутин после `Run`. Время проверяется через `testing/synctest`, без реальных sleep. `NotifyContext` проверяется отдельно: два сигнала в собственный процесс через `syscall.Kill`; выход по второму — в подпроцессе.
- **config.** Обязательные поля, значения по умолчанию, префикс, вызов `Validate`, все ошибки сразу, `Secret` не виден в `fmt`, `slog`, JSON.
- **logx.** trace_id и span_id при активном span, атрибуты из ctx, корректность с `WithGroup`/`WithAttrs`, базовые атрибуты, `WithHandler`.
- **otelx.** `OTEL_SDK_DISABLED=true` даёт noop. Prometheus-хендлер отдаёт runtime- и process-метрики. Трансляция имён — golden-тест. `Shutdown` сбрасывает span в тестовый экспортёр. Протокол `grpc` даёт ошибку. Слияние resource без конфликта schema URL. Ошибки экспорта уходят в slog.
- **health.** Таблица состояний проб. До старта и после остановки проверки не вызываются. `Optional` не влияет на статус. Параллельные таймауты. Логирование только смены состояния. Формат `?verbose`.
- **Пример.** `Example`-тест сборки приложения, как `main` выше, но без сигналов.

## Репозиторий и объём работы

- Репозиторий `gitlab.com/platform-go/core`, локально `~/GoProjects/platform-go/core`. Его создаёт пользователь. Туда кладутся копии этой спецификации и соглашений, план пишется там же, в `docs/superpowers/plans/`.
- Первый этап — инфраструктура репозитория: `go.mod`, `go.tool.mod`, `Taskfile.yml`, `.golangci.yml`, `.gitlab-ci.yml`, `renovate.json`, `CHANGELOG.md`, `README.md`, `CLAUDE.md`. Общая часть `.golangci.yml` и `.gitlab-ci.yml` из `core` становится эталоном для остальных библиотек (см. соглашения).
- Порядок пакетов: `buildinfo` → `config` → `logx` → `health` → `lifecycle` → `otelx` → пример сборки → релиз `v0.1.0`.

## Перенесено в спецификации других репозиториев

Ревью выявило требования, которые относятся не к `core`, но вытекают из её контрактов. Их нужно учесть в соответствующих спецификациях:

- **httpserver.**
  - connect-go **v2** (`connectrpc.com/connect/v2`, `grpchealth/v2`, `otelconnect ≥ v0.12`).
  - `Drain()` для `OnShutdown`.
  - Если `Shutdown(ctx)` упёрся в дедлайн, вызывается `Close()`.
  - Долгие стримы отменяются через `BaseContext` или `RegisterOnShutdown`.
  - grpchealth на `health.Ready`.
  - Debug-сервер — отдельный компонент, в `Add` идёт первым.
- **pg.**
  - Пул создаётся в `New`: фоновые горутины pgxpool допустимы, сетевого I/O нет. `Ping` делается в `Start`.
  - `Stop` вызывает `pool.Close()` в горутине и возвращается по `ctx.Done()`.
  - Readiness-проверка по умолчанию `Optional`.
  - libpq-переменные `PG*` не используются: конфиг строится явно из `pg.Config`.
- **charts.**
  - Общий *application* chart в OCI, внутри него library-основа. Сервис деплоит его со своим `deploy/values.yaml`.
  - Контракт чарта: порты и пути проб, PodMonitor на debug-порт, `terminationGracePeriodSeconds` по формуле выше, `startupProbe` > `StartTimeout`, `OTEL_RESOURCE_ATTRIBUTES` через downward API, `GOMEMLIMIT` ≈ 90% от `limits.memory`, без `preStop`.
- **new (генератор).**
  - Флаги `--api=openapi|proto|both`, `--rest-transcoding` (только для proto), `--postgres`.
  - CI-матрица: каждая комбинация генерируется и проходит build, vet, lint, go-arch-lint, test.
- **Проверка склейки.** Условие выпуска `httpserver` и `pg` v0.1 — `Example`-тест или `examples/`, где на `core` собран сервис HTTP + Connect + PG с полным циклом signal → drain → stop.

## Что остаётся исполнителю

- Внутреннее устройство пакетов, приватные типы, имена опций, не заданные выше.
- Точные версии зависимостей. Ориентиры на 2026-12: OTel Go v1.47.x, golangci-lint v2.16.x. Отклонения от этого документа описываются в ADR.
- Формулировки сообщений логов и ошибок.
- Логирование длительности `Start`/`Stop` каждого компонента (рекомендуется).

## Решения автора, а не пользователя

Пользователь их явно не обсуждал:
- Значения по умолчанию: `DrainDelay` 10s, `ShutdownTimeout` 20s, `StartTimeout` 30s, сброс телеметрии 5s, таймаут проверки 800ms (ADR 0008 core).
- Пауза drain внутри приложения, без `preStop`; `terminationGracePeriodSeconds` = 40s.
- Телеметрия сбрасывается через `defer` в `run()`, а не как компонент `App`.
- Только OTLP `http/protobuf`, без `autoexport` и gRPC в зависимостях.
- Метрики по умолчанию через Prometheus-хендлер, OTLP push опционален.
- Сигнал во время запуска даёт `nil`, второй сигнал — немедленный выход.
- Контракт `Failer`: канал не закрывается, одна отправка.
- Readiness по умолчанию только с локальными условиями, внешние проверки `Optional`.
- Пути проб `/livez`, `/readyz`, `/startupz`, формат ответа как у kube-apiserver.
- Нет поддержки `.env` и файлов конфигурации; godoc и документация на русском.

## Поправки по итогам реализации v0.1.0

Решения исполнителя `core`, согласованные с пользователем или принятые по ревью. Полный текст — в [ADR core](https://gitlab.com/platform-go/core/-/tree/main/docs/adr).

| ADR core | Что изменилось | Кого касается |
|---|---|---|
| 0002, 0011 | gRPC разрешён только транзитивно через `otlptracehttp` в `otelx`; depguard запрещает gRPC-экспортёры, `internal/archtest` проверяет граф зависимостей | все библиотеки: свой archtest на запрещённые зависимости |
| 0003 | `Report.Checks` — `map[string]CheckResult{Err, Optional}`; псевдопроверки `started`/`shutdown`; паника на пустое, повторное или зарезервированное имя | `httpserver` (grpchealth, `?verbose`) |
| 0004, 0009 | Отказ после запуска — остановка без паузы drain; второй сигнал — выход с кодом 128+n (130/143) | `httpserver`, `pg`, чарт |
| 0005 | Инструменты в `tools/go.mod`; Renovate в библиотеках не трогает `go.mod`; интеграционные тесты в файлах `*_integration_test.go`; `GOTOOLCHAIN=local` | все репозитории (уже в соглашениях) |
| 0006 | `Load` вызывает `Validate` вложенных структур сам; `Secret` — непрозрачная структура, `NewSecret`/`Value()` | `pg` (пароль), `httpserver` |
| 0007 | `logx.WithLevelVar` для смены уровня на ходу; дополнительные хендлеры без корреляции | шаблон |
| 0008 | Проверки health — общий запуск на всех вызывающих, состояние по запуску; таймаут по умолчанию 800ms; `timeoutSeconds` пробы больше самого длинного таймаута проверки | `pg` (свой checker), чарт |
| 0010 | Конфликт schema URL не фатален; ошибки OTel пишутся с ограничением частоты | — |
| 0012 | Паника → ошибка; хуки не блокируются (`httpserver.Drain()`); окно `Stop` ≥ 1s; валидация опций; протокол OTLP проверяется в `otelx.Config.Validate`; при `OTEL_TRACES_EXPORTER=none` — `ParentBased(NeverSample)` | все |

