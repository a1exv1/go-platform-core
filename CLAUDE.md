# CLAUDE.md — go-platform-core

`github.com/a1exv1/go-platform-core` — ядро платформы: lifecycle, config, buildinfo, logx, health. Технологий (транспорта, БД, SDK телеметрии) в нём нет ([ADR 0014](docs/adr/0014-otelx-extracted-to-own-module.md)). Это контракт для модулей технологий (`go-platform-otelx`, `go-platform-httpserver`, `go-platform-pg`) и для шаблона сервисов `go-platform-template`. Хостинг — публичный GitHub. Общение и документы — на русском.

## Обязательно к прочтению

1. [Соглашения платформы](https://github.com/a1exv1/go-platform-template/blob/main/docs/platform/conventions.md) — оригинал в репозитории `go-platform-template`, копий в библиотеках нет. Особенно разделы «Проверяй, а не верь» и «Архитектура библиотек».
2. [docs/superpowers/specs/2026-12-16-platform-core-design.md](docs/superpowers/specs/2026-12-16-platform-core-design.md) — утверждённый дизайн этой библиотеки. Отступления от него — в `docs/adr/` (вынос `otelx` — ADR 0014).

## Правила работы

- Сначала проверяй, потом пиши код. Версии, API и статус каждой зависимости сверяй с первоисточником на текущую дату, а не по памяти.
- Расхождения со спецификацией: мелкие исправляй сам и фиксируй в ADR, а те, что меняют контракт, обсуждай с пользователем до реализации.
- Публичный API `core` — это контракт для других репозиториев. Любое его изменение после `v0.1.0` записывается в CHANGELOG и согласуется с пользователем.
- Коммиты, пуши и теги делаются только с согласия пользователя. Теги ставит только workflow `release`.
- CI, общие задачи Taskfile и эталон golangci-lint живут в `github.com/a1exv1/go-platform-ci` ([ADR 0013](docs/adr/0013-shared-ci-go-platform-ci.md)). Здесь — только `.golangci.local.yml` и задачи, которых нет в общем Taskfile.

## Где что лежит

- Спецификации — `docs/superpowers/specs/`, планы — `docs/superpowers/plans/`, решения — `docs/adr/NNNN-<slug>.md`.
- Временные файлы лежат в `.scratch/` (не коммитится).
- Имена файлов — латиницей, в kebab-case.

## Личные настройки

Локальные пути, внешние образцы и прочее, что не должно попасть в репозиторий, лежат в `CLAUDE.local.md` (не коммитится).
