# 0003. Форма health.Report и состояния вне проверок

Статус: принято пользователем · 2026-12-16

## Контекст

В спецификации `Report.Checks` описан как `map[string]error` с комментарием «Optional-проверки помечены». Но `map[string]error` не может пометить проверку как необязательную. Программный API используют grpchealth в `httpserver`, тесты и формат `?verbose`, и им нужно знать, какая проверка необязательна.

## Решение

```go
type Report struct {
    OK     bool
    Checks map[string]CheckResult // имя → результат
}

type CheckResult struct {
    Err      error // nil — проверка прошла
    Optional bool  // не влияет на Report.OK
}
```

Уточнения исполнителя:
- **Состояния до старта и при остановке.** Если readiness запрошена до `MarkStarted` или после `MarkShuttingDown`, проверки не запускаются. `Ready` возвращает `OK: false` и одну псевдопроверку: `"started": {Err: ErrNotStarted}` или `"shutdown": {Err: ErrShuttingDown}`. Причину видно и в программном API, и в `?verbose`.
- **Пустые проверки.** У `Checks` при отсутствии проверок пустая, а не `nil`, map.
- **Повторное имя.** `AddReadiness` или `AddLiveness` с уже зарегистрированным в этой пробе именем вызывают панику: это ошибка программиста, иначе одна проверка молча перекрыла бы другую в map.
