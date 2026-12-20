# Контракт конфига и `lifecycle` для воркеров и задач — план реализации

Статус: выполнен, выпуск `v0.3.0`.

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Выпустить `core` v0.3.0: умолчания конфига в коде, `config.Validate`, адаптеры `Worker`/`Task`, `Finisher` и путь успешного завершения `App.Run`, пресеты опций.

**Architecture:** Часть A меняет `config` (экспорт обхода, путь в ошибках), `buildinfo` и `logx` (теги только с именами, умолчание в конструкторе). Часть B добавляет в `lifecycle` один необязательный интерфейс, два адаптера поверх общего внутреннего типа и вторую очередь событий в `watcher`; `Run` получает правило «все `Finisher` сделаны».

**Tech Stack:** Go 1.26, `github.com/caarlos0/env/v11` v11.4.2, `log/slog`.

**Spec:** [docs/superpowers/specs/2026-12-19-config-contract-and-lifecycle-tasks-design.md](../specs/2026-12-19-config-contract-and-lifecycle-tasks-design.md)

## Global Constraints

- Новых внешних зависимостей нет. Публичный API — ровно список из раздела спецификации «Публичный API».
- Тексты ошибок и логов — не контракт; тесты проверяют их только в golden-примерах.
- Коммиты — Conventional Commits на английском; каждый коммит — только с согласия пользователя (до согласия изменения копятся в рабочей копии).
- После каждой задачи: `task lint test`. Перед выпуском ещё `task tidy-check vuln`.
- В отслеживаемых файлах нет абсолютных путей и названий из `CLAUDE.local.md`.

## Review Focus

1. Задача и `Failer` одновременно: отказ, отправленный до закрытия `Finished()`, должен победить — тест `TestFailureBeatsFinished` (задача 4).
2. Задача закончилась до `OnStarted`: хуки вызваны, остановка без зависания — `TestTaskDoneDuringStart` (задача 4).
3. `fn` вернула ошибку до `Stop`: ошибка в результате `Run` ровно один раз — `TestWorkerErrorReportedOnce` (задача 3).
4. Пустая переменная `LOG_FORMAT=""` (задана, но пуста) даёт json без предупреждения — `TestNewEmptyFormatNoWarning` (задача 2).
5. Сигнал после того, как часть задач сделана: `ErrUnfinished` называет только несделанные — `TestSignalNamesOnlyUnfinished` (задача 4).

---

### Task 1: `config.Validate` и путь в ошибках

**Files:**
- Modify: `config/config.go` (обход `validate`, `Load`)
- Test: `config/validate_test.go` (новый), `config/config_test.go` (golden Load)

**Interfaces:**
- Produces: `func Validate[T any](cfg *T) error`; внутренний `validate(v reflect.Value, path string, skipSelf bool, prefix func(path string) string) error` (форма — на усмотрение исполнителя).

- [x] **Step 1: тесты** в `config/validate_test.go` (пакет `config_test`):
  - `TestValidateNil`: `config.Validate[cfgT](nil)` → ошибка, `strings.Contains(err.Error(), "nil")`.
  - `TestValidateNotStruct`: `x := 1; config.Validate(&x)` → ошибка, не паника.
  - `TestValidateNestedNilPointerSkipped`: поле `*inner` равно nil → `nil`.
  - `TestValidateEmbeddedOnce`: счётчик вызовов `Validate` встроенного поля, внешняя структура со своим `Validate` → 1 вызов (перенести логику из существующих тестов `embedded_test.go`, но через `Validate`).
  - `TestValidateOrder`: журнал вызовов → вложенные раньше корня.
  - `TestValidatePath`: `type root struct{ Server struct{ Debug leaf } }`, `leaf.Validate` возвращает `errors.Join(errA, errB)` → `errors.Is(err, errA) && errors.Is(err, errB)`; текст содержит строку `Server.Debug: ` ровно дважды; ошибка корня без пути.
  - `TestValidateEmbeddedNotInPath`: ошибка из встроенного поля без своего `Validate` у внешней → текст не содержит имени встроенного типа с двоеточием.
  - Golden `TestValidateGolden`: точный текст для `Server.Debug` с одной ошибкой: `"Server.Debug: leaf: bad"`.
- [x] **Step 2:** `go test ./config/ -run Validate` → FAIL (нет `Validate`).
- [x] **Step 3: реализация.** `Validate` проверяет nil (`errors.New("config: nil config")`) и `Kind() != Struct` (`fmt.Errorf("config: %s is not a struct", t)`), иначе обход без префиксов. Путь: имя поля добавляется для неанонимных полей; анонимные — без сегмента; указатель прозрачен. Ошибка `Validate` структуры с непустым путём: если реализует `Unwrap() []error` — каждая обёртывается отдельно, иначе одна обёртка `fmt.Errorf("%s: %w", path, e)`. Внутренний тип ошибки с полем `path` допустим, если нужен для теста эквивалентности; наружу не экспортируется.
- [x] **Step 4: `Load`.** Тот же обход, функция префикса: накопленный `WithPrefix` + цепочка `envPrefix` по пути (как в `fieldCandidates`). Пометка ` (env PREFIX*)` ставится после пути, у корня — как `(env PREFIX*): `, только если префикс непуст. Golden в `config/config_test.go`: `WithPrefix("APP_")`, вложенная `Log` с `envPrefix:"LOG_"` и плохим значением → `"config: Log (env APP_LOG_*): ..."`.
- [x] **Step 5:** `go test ./config/` → PASS; существующие тесты `config` проходят без правки ожиданий, кроме текстов с путём.
- [x] **Step 6:** `task lint test`. Коммит (после согласия): `feat(config): export Validate and add field paths to errors`.

### Task 2: умолчания `buildinfo` и `logx` в коде

**Files:**
- Modify: `buildinfo/config.go`, `buildinfo/buildinfo.go`, `buildinfo/doc.go`; `logx/config.go`, `logx/logx.go`, `logx/doc.go`
- Test: `buildinfo/buildinfo_test.go`, `logx/logx_test.go`, `config/equivalence_test.go` (новый; пакет `config_test`, импортирует `buildinfo` и `logx` — допустимо в тестах, проверить `internal/archtest` и depguard)

**Interfaces:**
- Consumes: `config.Validate` (задача 1).
- Produces: `buildinfo.New` подставляет `"local"`; `logx.New` трактует `""` как json.

- [x] **Step 1: тесты.**
  - `buildinfo`: `TestValidateZeroEnvironment` — `Config{Name: "svc"}.Validate() == nil`; `TestValidateEmptyName` — ошибка содержит `Name`; `TestNewDefaultEnvironment` — `New(Config{Name:"svc"}).Environment == "local"`.
  - `logx`: `TestValidateFormat` — таблица `""`→nil, `json`→nil, `text`→nil, `xml`→ошибка; `TestNewEmptyFormatNoWarning` — `New(Config{}, info, WithWriter(buf))` пишет JSON и в `buf` нет `unknown LOG_FORMAT`; `TestNewUnknownFormatWarns` (существующий, если есть — оставить).
  - `TestLoadAndValidateEquivalent` в `config/equivalence_test.go`: структура `{Service buildinfo.Config; Log logx.Config `envPrefix:"APP_"`}`. Случай «пусто»: `Load` с `WithEnvironment({"SERVICE_NAME":"svc"})` и ручная `{Service:{Name:"svc"}}` → обе без ошибок, `buildinfo.New(...).Environment` равны `"local"`, `cfg.Log` равны (`reflect.DeepEqual`). Случай «ошибки»: `Load` с `APP_LOG_FORMAT=xml` и без `SERVICE_NAME` vs ручная `{Log:{Format:"xml"}}` → у обеих ошибок одинаковый набор путей (`""` и `"Log"`), сравнение через внутренний способ из задачи 1 или по префиксам строк после снятия `config: ` и пометки env.
- [x] **Step 2:** тесты падают (теги и `Validate` прежние).
- [x] **Step 3: реализация.** Теги — только имена (`env:"SERVICE_NAME"`, `env:"SERVICE_ENV"`, `env:"LOG_LEVEL"`, `env:"LOG_FORMAT"`, `env:"LOG_SOURCE"`). `buildinfo.Config.Validate`: только `errors.New("buildinfo: Name is required")`. `logx.Config.Validate`: `""` допустим; текст `logx: Format %q: want json or text`. `buildinfo.New`: константа `defaultEnvironment = "local"`. `doc.go` обоих пакетов: правило «нулевое значение — умолчание», таблица умолчаний, для `buildinfo` — действующее значение в `Info`.
- [x] **Step 4:** `go test ./...` → PASS; `Example_service` в `lifecycle` не меняет вывод.
- [x] **Step 5:** `task lint test`. Коммит: `feat!: move config defaults from env tags to constructors`.

### Task 3: `Finisher`, `Worker`, `Task`

**Files:**
- Modify: `lifecycle/component.go` (`Finisher`), `lifecycle/errors.go` (`ErrUnfinished`, `ErrWorkerReturned`)
- Create: `lifecycle/blocking.go` (адаптеры), `lifecycle/blocking_test.go`

**Interfaces:**
- Produces: `type Finisher interface{ Finished() <-chan struct{} }`; `func Worker(fn func(ctx context.Context) error) Component`; `func Task(fn func(ctx context.Context) error) Component`; `var ErrWorkerReturned`, `var ErrUnfinished` (тексты из спецификации). Возвращаемое значение `Worker` реализует `Failer`; `Task` — `Failer` и `Finisher`.

- [x] **Step 1: тесты** (`blocking_test.go`), напрямую через `Start`/`Stop`/`Failed`/`Finished` без `App`:
  - `TestWorkerNilBeforeStop` → из `Failed()` приходит `err`, `errors.Is(err, lifecycle.ErrWorkerReturned)`; затем `Stop` → `nil`.
  - `TestWorkerErrorBeforeStop`, `TestWorkerCanceledBeforeStop` (fn сама возвращает `context.Canceled`) → отказ с этой ошибкой.
  - `TestWorkerStopCanceled`: fn ждёт `<-ctx.Done()` и возвращает `ctx.Err()` → `Stop` == nil, в `Failed()` ничего.
  - `TestWorkerStopOtherError`: fn после отмены возвращает `errX` → `Stop` возвращает ошибку, `errors.Is(_, errX)`.
  - `TestWorkerPanic` → отказ, текст содержит `panicked`.
  - `TestWorkerStopDeadline`: fn игнорирует ctx → `Stop` с ctx 50ms возвращает `context.DeadlineExceeded` за < 1s.
  - `TestWorkerStartTwice` → второй `Start` — ошибка. `TestWorkerStopWithoutStart`, `TestWorkerStopTwice` → не паникуют, не зависают.
  - `TestWorkerContextValues`: значение из ctx `Start` видно в fn; отмена ctx `Start` после возврата `Start` не отменяет ctx fn.
  - `TestTaskDone`: fn → nil → `Finished()` закрыт, `Failed()` пуст, `Stop` → nil.
  - `TestTaskError` → отказ, `Finished()` не закрыт.
  - `TestAdaptersNilFnPanics`.
- [x] **Step 2:** FAIL (нет типов).
- [x] **Step 3: реализация.** Один внутренний тип `blocking{fn, task bool, mu, state, cancel, done chan struct{} /*fn вернулась*/, failed chan error /*cap 1*/, finished chan struct{}, stopping bool, result error}`. `Start`: под mu проверка повторного запуска (`errors.New("lifecycle: already started")`), `ctx, cancel := context.WithCancel(context.WithoutCancel(startCtx))`, горутина с `catchPanic`. По возврату fn: если `stopping` и `errors.Is(err, context.Canceled)` → результат nil; если `stopping` → результат err; иначе — `task && err == nil` → закрыть `finished`; `err == nil` у воркера → `ErrWorkerReturned`; ненулевую — неблокирующая отправка в `failed`; пометить «вернулась сама». `Stop`: под mu `stopping = true`; не запускался или вернулась сама → nil; иначе `cancel()` и `select` на `done` / `ctx.Done()` (→ `ctx.Err()`). Повторный `Stop` ждёт тот же `done`. `Worker` возвращает тип без метода `Finished` (обёртка-структура), `Task` — с ним, чтобы `Worker` не был `Finisher`.
- [x] **Step 4:** `go test -race ./lifecycle/ -run 'Worker|Task|Adapters'` → PASS.
- [x] **Step 5: тест на один отказ через `App`:** `TestWorkerErrorReportedOnce` — `App` с `Worker`, fn возвращает `errX` сразу после старта → `Run` возвращает ошибку, в которой `errX` встречается один раз (`strings.Count(err.Error(), errX.Error()) == 1`).
- [x] **Step 6:** `task lint test`. Коммит: `feat(lifecycle): add Worker and Task adapters for blocking functions`.

### Task 4: правило завершения в `App.Run`

**Files:**
- Modify: `lifecycle/watcher.go` (очередь `finished`), `lifecycle/lifecycle.go` (`Run`, `start`, `shutdown`, логи)
- Test: `lifecycle/finisher_test.go` (новый); фейк `finishing` в `lifecycle/fake_test.go` (fake + `done chan struct{}`, при желании + `Failer`)

**Interfaces:**
- Consumes: `Finisher`, `ErrUnfinished`, `Task` (задача 3).

- [x] **Step 1: тесты** (`finisher_test.go`; drain по умолчанию 10s, поэтому проверять длительность `< 1s` там, где drain не нужен):
  - `TestTaskAppReturnsNil`: `Task(func(ctx) error { return nil })` + `fake` → `Run(context.Background())` == nil за < 1s; журнал: `start infra`, `start job`, `stop job`, `stop infra`; хук `OnShutdown` вызван.
  - `TestTwoTasksWaitBoth`: две задачи, вторая ждёт канал → `Run` не возвращается, пока канал не закрыт.
  - `TestMixedAppStopsAfterTask`: `Task` + компонент без `Finisher` → `nil`; лог содержит `tasks finished` и имя задачи (через `journalHandler` из `shutdown_edge_test.go`).
  - `TestSignalWithUnfinishedTask`: задача ждёт ctx; `signalCtx` отменяет → `errors.Is(err, lifecycle.ErrUnfinished)`, текст содержит имя.
  - `TestSignalNamesOnlyUnfinished`: две задачи, одна сделана → в тексте только вторая.
  - `TestFailureWithUnfinishedTask`: `failing` шлёт отказ при незавершённой задаче → `errors.Is(err, errFail) && errors.Is(err, ErrUnfinished)`.
  - `TestFailureBeatsFinished`: фейк одновременно `Failer` и `Finisher`; отправляет отказ, затем закрывает `Finished` до того, как `App` их читает (до конца `Start`) → `Run` возвращает отказ.
  - `TestTaskDoneDuringStart`: задача сделана до старта следующего компонента → все `Start` выполнены, `OnStarted` вызван, затем остановка, `nil`.
  - `TestUnfinishedOnStartPaths`: таблица — отмена ctx во время запуска, ошибка `Start` следующего компонента, паника в `OnStarted` → каждый раз `errors.Is(err, ErrUnfinished)`; без `Finisher` отмена ctx во время запуска → `nil` (существующий `TestSignalDuringStart` остаётся).
  - `TestNoFinisherUnchanged`: существующие тесты пакета проходят без изменений.
- [x] **Step 2:** FAIL.
- [x] **Step 3: реализация.**
  - `watcher`: второй канал `finished chan string` ёмкостью n; `watch` для `Finisher` запускает горутину `select { <-ch: send name; <-done }`. Приоритет отказа: в точках выбора сначала неблокирующе читать `failures`, потом `finished`.
  - `Run`: `tasks` = имена зарегистрированных `Finisher` (проверка типа при `Run`); множество сделанных копится из `w.finished` (в `start`, в основном `select`, в `pending`). Основной `select`: `ctx.Done()`, `failures`, `finished` (если после добавления все сделаны — лог `lifecycle: shutting down` с `reason`=`tasks finished` и `tasks`, drain = 0). Если задачи сделаны уже к концу запуска — сразу остановка после `OnStarted`.
  - Один выход: `unfinished(tasks, done)` → если непусто, `errors.Join(result, fmt.Errorf("%w: %s", ErrUnfinished, strings.Join(names, ", ")))` и warn `lifecycle: tasks unfinished`. Применяется на всех путях возврата, кроме `ErrAlreadyRun`.
  - Лог на каждую задачу: info `lifecycle: component finished` с `component` и `duration` от её `Start` (время старта хранить в `component`).
- [x] **Step 4:** `go test -race -count=3 ./lifecycle/` → PASS.
- [x] **Step 5:** `task lint test`. Коммит: `feat(lifecycle): finish Run when all tasks are done`.

### Task 5: пресеты

**Files:** Modify `lifecycle/options.go`; Test `lifecycle/options_test.go`.

- [x] **Step 1: тесты** (внутренний пакет нужен для чтения `options`; если тесты внешние — проверять через поведение: drain виден по логу `lifecycle: draining`): `TestWorkerPresetNoDrain` — `New(WorkerPreset())`, сигнал → нет события `draining`; `TestPresetOverrideOrder` — `New(WorkerPreset(), WithDrainDelay(50ms))` → `draining` есть; `New(WithDrainDelay(50ms), WorkerPreset())` → нет; `TestServicePresetDefaults` — `New(ServicePreset())` ведёт себя как `New()` (drain 10s — проверять через внутренний тест `options_internal_test.go`, сравнивая структуру `options`).
- [x] **Step 2:** FAIL. **Step 3:** `ServicePreset()` выставляет три поля из констант `default*`; `WorkerPreset()` — то же с `drainDelay = 0`. Doc-комментарии по спецификации (первое предложение `WorkerPreset` — для воркеров и задач).
- [x] **Step 4:** `task lint test`. Коммит: `feat(lifecycle): add service and worker option presets`.

### Task 6: пример, документация, ADR, CHANGELOG

**Files:**
- Create: `lifecycle/example_task_test.go`, `docs/adr/0016-config-defaults-in-code.md`, `docs/adr/0017-lifecycle-workers-and-tasks.md`
- Modify: `lifecycle/doc.go`, `config/doc.go`, `README.md`, `CHANGELOG.md`

- [x] **Step 1:** `Example_task`: `main`-подобная функция `runJob(ctx) error` целиком: `config.Load` из `WithEnvironment`, `lifecycle.New(lifecycle.WorkerPreset(), lifecycle.WithLogger(discard))`, `app.Add("db", lifecycle.CloseFunc(...))`, `app.Add("job", lifecycle.Task(...))`, обработка `errors.Is(err, lifecycle.ErrUnfinished)` с отдельным сообщением; `// Output:` фиксирует печать результата задачи и `done`.
- [x] **Step 2:** `lifecycle/doc.go`: абзац про `Worker`/`Task`/`Finisher` и ловушку смешанного приложения; фраза «тексты сообщений, имена атрибутов и тексты ошибок — не контракт». `config/doc.go`: `Validate`, правило нулевого значения.
- [x] **Step 3:** ADR 0016 (правило конфига, значимый нуль с примерами, действующие значения, `config.Validate`, отвергнутые B и C, E1) и ADR 0017 (`Finisher`, адаптеры, правило завершения, отвергнутые опция режима и any, `ErrUnfinished` на всех путях, пресеты, код выхода вне `core`, модульный монолит — в шаблоне). Формат — как у ADR 0015.
- [x] **Step 4:** README: строка `lifecycle` в таблице пакетов (+ `Worker`, `Task`, `Finisher`, пресеты), раздел «Воркеры и задачи» с коротким примером и ссылкой на `Example_task`, таблица переменных (`SERVICE_NAME` — «обязательна (`Validate`)», колонка «по умолчанию» — значение, которое подставляет конструктор), строка `config` (+ `Validate`).
- [x] **Step 5:** CHANGELOG: раздел `0.3.0` (Added / Changed / «Что сделать руками» — текст из спецификации).
- [x] **Step 6:** `task lint test tidy-check vuln` → всё зелёное. Коммит: `docs: add ADR 0016 and 0017, changelog for 0.3.0`.

### Выпуск (только с согласия пользователя)

PR из `feat/config-contract-and-lifecycle-tasks` в `main`, зелёный CI, слияние, тег `v0.3.0` через workflow `release`, проверка `go list -m github.com/a1exv1/go-platform-core@v0.3.0`.
