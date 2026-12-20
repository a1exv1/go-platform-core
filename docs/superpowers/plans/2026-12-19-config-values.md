# `config`: набор значений поверх окружения и чтение каталога — план реализации

Статус: выполнен, выпуск `v0.4.0`.

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Выпустить `core` v0.4.0: опция `config.WithValues` и функция `config.ReadDir`.

**Architecture:** `options` получает список слоёв `values`. `Load` собирает итоговый набор (`resolve`) один раз: нижний слой — `WithEnvironment` или окружение процесса, сверху наборы `WithValues` по порядку. Набор уходит в `env.Options.Environment` и в поиск виновной переменной (`guilty`/`lookup`). Без `WithValues` путь прежний. `ReadDir` — отдельная функция в `config/dir.go`, только стандартная библиотека.

**Tech Stack:** Go 1.26, `github.com/caarlos0/env/v11` v11.4.2.

**Решение:** [ADR 0018](../../adr/0018-config-values-over-environment.md).

## Global Constraints

- Зависимостей не добавлять; `go.mod`, `go.sum` не меняются.
- Поведение `Load` без опций и `Validate` не меняется; `equivalence_test.go`, `embedded_test.go` проходят без правок.
- `lifecycle`, `health`, `logx`, `buildinfo` не трогать.
- После каждой задачи `task lint test`; перед выпуском ещё `task tidy-check vuln`.
- В отслеживаемых файлах нет абсолютных путей и названий из `CLAUDE.local.md`.

## Review Focus

1. Ошибка разбора значения из набора называет переменную из итогового набора, а не из окружения процесса (`TestWithValuesParseErrorNamesVar`).
2. Карта вызывающего не меняется после `Load` и после изменения её вызывающим между опцией и `Load` (`TestWithValuesCallerMapUntouched`).
3. Том Kubernetes: `..data`, каталог с отметкой времени и ссылки (`TestReadDirKubernetesVolume`).

---

### Task 1: `WithValues`

**Files:** `config/options.go`, `config/config.go`, `config/errors.go`; тесты `config/values_test.go`.

- [x] Тесты (красные): перекрытие окружения (`t.Setenv`); порядок нескольких `WithValues`; `WithEnvironment` + `WithValues` в любом порядке опций; `WithPrefix` и вложенный `envPrefix`; пустое значение проходит `required`; карта вызывающего не изменилась; ошибка разбора называет переменную из набора, `Secret` в ошибке нет; `Validate` вложенных на значениях набора.
- [x] Реализация: `options.values []map[string]string` (копия при вызове опции); `resolve(o) map[string]string` — `nil`, если слоёв нет и `environment == nil`; иначе нижний слой (копия `environment` или `os.Environ()`) плюс слои. `Load` передаёт результат в `env.Options.Environment` и в `withVarNames`; `lookup` смотрит в тот же набор.
- [x] Документация `WithEnvironment` (нижний слой) и `WithValues`.
- [x] `task lint test`.

### Task 1b: значение не попадает в ошибку `Load`

Решение согласовано после ADR 0018 в статусе «предложено» (п. 3 ADR).

**Files:** `config/errors.go`; тесты `config/mask_test.go`.

- [x] Тесты (красные): значение не встречается в `Error()`, `%+v`, `%#v` и в цепочке для `int`, `time.Duration`, `url.URL`, `map`, `slice`, пользовательского `UnmarshalText`, опции `file`; из окружения и из `WithValues` одинаково; golden-текст; ошибки `required`/`notEmpty` прежние.
- [x] Реализация: `env.ParseError` → `errors.New("<переменная>: parse error on field ... of type ...")`; `env.LoadFileContentError` → текст без имени файла, обёртка `fs.ErrNotExist`/`fs.ErrPermission`. Исходные ошибки `env` в цепочку не входят.
- [x] `task lint test`.

### Task 2: `ReadDir`

**Files:** `config/dir.go`; тесты `config/dir_test.go`.

- [x] Тесты (красные): обычные файлы; раскладка тома Kubernetes; один перевод строки (`\n`, `\r\n`) отбрасывается, из двух остаётся один; файл больше 1 МиБ — ошибка с именем; нет каталога — ошибка; пустой каталог — пустой набор; подкаталог и ссылка на каталог пропущены; битая ссылка — ошибка; содержимое не попадает в ошибку.
- [x] Реализация: `os.ReadDir`; пропуск имён на `.`; `os.Stat` по пути (следует по ссылке); не обычный файл — пропуск; размер больше лимита — ошибка; чтение через `io.LimitReader(limit+1)`.
- [x] `task lint test`.

### Task 3: документация и выпуск

- [x] `config/doc.go`: слои значений, чтение каталога, уточнение про файлы.
- [x] `ExampleReadDir` в `config/example_test.go`: `ReadDir` + `WithValues` + `Load` с `config.Secret`.
- [x] ADR 0018 — статус «принято», решение по значению в `ParseError`.
- [x] `CHANGELOG.md` `0.4.0`, `README.md` (строка про `config`).
- [x] `task lint test tidy-check vuln`; `git diff --exit-code go.mod go.sum`.
