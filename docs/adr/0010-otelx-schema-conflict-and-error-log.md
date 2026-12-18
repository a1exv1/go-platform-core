# 0010. otelx: конфликт schema URL не фатален, дедупликация ошибок экспорта

Статус: принято (по итогам разбора пакета с пользователем) · 2026-12-17

**Перенесено** в [go-platform-otelx](https://github.com/a1exv1/go-platform-otelx/blob/main/docs/adr/0002-schema-conflict-and-error-log.md) как ADR 0002 вместе с пакетом `otelx` ([ADR 0014](0014-otelx-extracted-to-own-module.md)). Текст ниже — история `core` v0.1.0, в `core` решение больше не действует.

## Контекст

1. **Конфликт schema URL.** `newResource` ставит схему `semconv/v1.45.0`, которую импортирует core. Встроенные детекторы SDK (хост, процесс, SDK) ставят схему semconv, с которым собран `go.opentelemetry.io/otel/sdk`. Если сервис поднимет SDK до версии с более новым semconv, MVS соберёт с ней и core. Тогда `resource.New` возвращает `ErrSchemaURLConflict`. Эксперимент на SDK v1.48.0 с детектором со схемой 1.46.0: `conflicting Schema URL`, `errors.Is(err, ErrPartialResource) == false`, resource не nil, атрибуты на месте, schema URL пуст. Прежний код считал это фатальной ошибкой: сервис не запускался после обычного обновления зависимости.
2. **Повтор ошибок экспорта.** Обработчик ошибок OTel писал Warn на каждую ошибку. Пока коллектор недоступен, BatchSpanProcessor сообщает об ошибке на каждой отправке (раз в 5s), периодический reader метрик — раз в 60s. Вывод по исходникам SDK, на живом коллекторе не проверялся.
3. `Shutdown` вызывал `ForceFlush` перед `Shutdown` провайдеров, хотя `Shutdown` сам отправляет накопленное.

## Решения

1. `ErrSchemaURLConflict` обрабатывается как `ErrPartialResource`: Warn с текстом ошибки, сервис стартует. Цена — пустой schema URL у resource в этом состоянии.
2. Обработчик ошибок `errorLogger`: ошибка с тем же текстом пишется не чаще раза в минуту; следующая запись содержит `suppressed` — сколько повторов пропущено. Давние ошибки без пропусков удаляются из памяти, чтобы ошибки с меняющимся текстом не копились.
   *Заменено ADR 0012:* окно в минуту от первой ошибки, итоговая строка с `suppressed` по закрытии окна или при `Shutdown`, запись удаляется вместе с окном.
3. `Shutdown` вызывает только `Shutdown` провайдеров.

## Проверено

Тесты написаны до реализации и падали по ожидаемой причине: `TestSchemaConflictIsNotFatal` (детектор со схемой 9.99.0, ошибка `conflicting Schema URL`), `TestExportErrorsDeduplicated` (14 строк вместо 3, на виртуальном времени `synctest`). `TestShutdownFlushesSpans` проходит без `ForceFlush`.
