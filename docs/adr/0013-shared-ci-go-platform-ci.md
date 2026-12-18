# 0013. Переезд на GitHub и общий CI go-platform-ci

Статус: принято (по спецификации go-platform-ci, согласованной с пользователем) · 2026-12-18

Заменяет в [ADR 0005](0005-dependency-updates.md) решение 1 (`tools/go.mod`), решение 2 в части сверки версии образа golangci-lint, решение 6 в части GitLab (`rules:exists`, ежедневное расписание) и раздел «Что сделать вне репозитория». Остальное в ADR 0005 действует: политика Renovate для `go.mod` библиотеки (решение 3), комментарии `# renovate:` (решение 4), строка `go` (решение 5), `go.work` (решение 7).

## Контекст

1. Платформа переехала на публичный GitHub: репозитории `github.com/a1exv1/go-platform-<repo>`, один модуль на репозиторий. Приватные модули, `GOPRIVATE` и `.netrc` больше не нужны.
2. CI, конфиг golangci-lint, Renovate и задачи Taskfile каждая библиотека держала у себя копией. Версии инструментов в `tools/go.mod` обновлялись в каждом репозитории отдельно и расходились бы.
3. Появился репозиторий `github.com/a1exv1/go-platform-ci`: reusable workflows GitHub Actions, общий Taskfile `taskfiles/go.yml`, CLI `platform-ci` со встроенным эталоном golangci-lint (слои `hygiene` и `golden-path`) и пресеты Renovate. Всё версионируется тегами `vX.Y.Z`, потребитель закрепляет полную версию.

## Решения

1. **Путь модуля — `github.com/a1exv1/go-platform-core`.** Это ломающее изменение для потребителей, поэтому версия `v0.2.0`. `v0.1.0` остаётся последней версией под `gitlab.com/platform-go/core`. Под новым путём тег `v0.1.0` не ставится: в нём `go.mod` объявляет старый путь, и `go get` его всё равно отверг бы.
2. **CI — тонкие вызовы go-platform-ci.** `.github/workflows/ci.yml` вызывает `go-library.yml@v0.3.0` (проверки на PR и push в `main`, еженедельно по расписанию — только `vuln`) и задачу `ci-ok` — единственную обязательную проверку для защиты `main`. `release.yml` вызывает `release.yml@v0.3.0`: тег и GitHub Release создаются по кнопке только после проверок CHANGELOG, тегов, модуля в `proxy.golang.org` и зелёного CI на коммите. `.gitlab-ci.yml` удалён.
3. **Команды — в общем Taskfile.** `Taskfile.yml` подключает `https://github.com/a1exv1/go-platform-ci.git//taskfiles/go.yml?ref=v0.3.0` с `flatten: true`; CI вызывает те же задачи, поэтому локальный запуск равен CI. Отчёты задач (JUnit, покрытие, SARIF, сводки) пишутся в `.ci-out/` — локально и в CI одинаково; каталог не коммитится. Версия `?ref=` должна совпадать с версией workflow — это проверяет задача `version-check` в CI, а Renovate поднимает обе одним PR. Локально остаётся только `generate` (в общем Taskfile есть `generate-check`, но не сама генерация).
4. **Инструменты — `go run <пакет>@<версия>` в общем Taskfile** вместо `tools/go.mod`. `tools/go.mod` и `tools/go.sum` удалены, задача `tools-update` больше не нужна. Версии gotestsum, govulncheck, golangci-lint и CLI `platform-ci` (его версия — `?ref=` include) обновляет Renovate в go-platform-ci. Изоляция зависимостей инструментов от `go.mod` библиотеки (контекст ADR 0005, пункты 2–3) сохраняется: `go run pkg@version` не трогает `go.mod`. gocover-cobertura не нужен: `task test` сам пишет Cobertura в `.ci-out/coverage.xml`.
5. **golangci-lint.** Версия задаётся в общем Taskfile, бинарник ставится официальным скриптом в `.bin/`. Сверка «тег образа = версия в Taskfile» больше не нужна: CI вызывает тот же `task lint`. `.golangci.yml` собирает задача `lint-config` (`platform-ci`, без сети) из встроенного эталона той же версии go-platform-ci и `.golangci.local.yml` и не коммитится. В `.golangci.local.yml` — только правила depguard `local-*` о направлении импортов `core` (бывший блок `# local`). `core` — модуль платформы, поэтому правила эталона (`hygiene`, `golden-*`) отключать нельзя; нарушений нет. `goimports.local-prefixes` — `github.com/a1exv1/go-platform`.
6. **Интеграционные тесты.** Задача CI `integration` запускается, если в репозитории есть `*_integration_test.go` (задача `has-integration`), вместо `rules:exists` GitLab. В `core` таких файлов нет.
7. **Renovate** — пресет `github>a1exv1/go-platform-ci//renovate/library#v0.3.0`. Политика для `go.mod` та же, что в ADR 0005 (решение 3): плановые обновления выключены, `[SECURITY]` включены.
8. **Лицензия** — MIT.

## Последствия

- Потребители меняют путь импорта, `-ldflags` и конфиги линтеров (CHANGELOG, «Что сделать руками»).
- Обновление CI, инструментов и эталона линтера — один PR Renovate с новой версией go-platform-ci.
- Первый локальный запуск `task` спрашивает, доверять ли удалённому Taskfile; затем он берётся из кеша `.task/` (`--offline` — без сети). После первой установки (`.bin/platform-ci`, `.bin/golangci-lint`) `task --offline lint` работает без сети: эталон встроен в CLI.
- Соглашения платформы — в репозитории `go-platform-template`. Копия `docs/platform/conventions.md` устарела (разделы о GitLab, `tools/go.mod` и `.golangci.yml`); при расхождении прав этот ADR.

## Проверено

На копии репозитория с этими изменениями и удалённым include go-platform-ci `v0.3.0`: `task lint` — 0 замечаний, `task test` — все пакеты `ok`, `.ci-out/` содержит отчёты по контракту go-platform-ci. Локальные правила `local-*` работают (запрещённый импорт `config` из `otelx` даёт замечание depguard).
