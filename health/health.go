package health

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"
)

const (
	probeLive    = "livez"
	probeReady   = "readyz"
	probeStartup = "startupz"

	// Имена псевдопроверок Ready вне рабочего состояния. Зарезервированы.
	checkStarted  = "started"
	checkShutdown = "shutdown"
)

// Health хранит проверки и состояние запуска сервиса.
type Health struct {
	log          *slog.Logger
	started      atomic.Bool
	shuttingDown atomic.Bool

	mu    sync.RWMutex
	ready []entry
	live  []entry

	stateMu sync.Mutex
	failing map[string]bool // probe/name → проверка сейчас падает
}

type entry struct {
	checker  Checker
	timeout  time.Duration
	optional bool
	// flight — текущий запуск проверки. Общий для копий entry.
	flight *flight
}

// flight объединяет одновременные пробы: пока проверка выполняется, новые
// вызовы ждут её результат, а не запускают её повторно.
type flight struct {
	mu  sync.Mutex
	cur *call
}

// call — один запуск проверки. err читается только после закрытия done.
type call struct {
	done chan struct{}
	err  error
}

// New создаёт Health.
func New(opts ...Option) *Health {
	h := &Health{log: slog.Default(), failing: map[string]bool{}}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

// AddReadiness добавляет проверку готовности.
//
// Внимание: проверка общей зависимости (БД, брокер) в readiness при её сбое
// разом выводит из балансировки все поды сервиса. По умолчанию в readiness
// должны быть только локальные условия; внешние зависимости добавляйте
// осознанно или как [Optional].
//
// Повторное имя в readiness — паника (ошибка программиста).
func (h *Health) AddReadiness(c Checker, opts ...CheckOption) {
	h.add(&h.ready, probeReady, c, opts)
}

// AddLiveness добавляет проверку живости.
//
// Liveness никогда не проверяет внешние зависимости: их сбой перезапустит
// здоровые поды. Сюда относятся только внутренние условия процесса
// (например, зависший цикл обработки).
//
// Повторное имя в liveness — паника (ошибка программиста).
func (h *Health) AddLiveness(c Checker, opts ...CheckOption) {
	h.add(&h.live, probeLive, c, opts)
}

func (h *Health) add(list *[]entry, probe string, c Checker, opts []CheckOption) {
	if c == nil {
		panic("health: nil Checker")
	}
	switch c.Name() {
	case "":
		panic("health: empty check name")
	case checkStarted, checkShutdown:
		panic(fmt.Sprintf("health: check name %q is reserved", c.Name()))
	}
	e := entry{checker: c, timeout: defaultCheckTimeout, flight: new(flight)}
	for _, opt := range opts {
		opt(&e)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, existing := range *list {
		if existing.checker.Name() == c.Name() {
			panic(fmt.Sprintf("health: duplicate %s check %q", probe, c.Name()))
		}
	}
	*list = append(*list, e)
}

// MarkStarted отмечает, что сервис запущен.
func (h *Health) MarkStarted() { h.started.Store(true) }

// MarkShuttingDown отмечает начало остановки: readiness сразу становится 503.
func (h *Health) MarkShuttingDown() { h.shuttingDown.Store(true) }

// Started сообщает, вызван ли MarkStarted.
func (h *Health) Started() bool { return h.started.Load() }

// Live выполняет liveness-проверки.
func (h *Health) Live(ctx context.Context) Report {
	return h.run(ctx, probeLive, h.snapshot(&h.live))
}

// Ready выполняет readiness-проверки. До MarkStarted и после MarkShuttingDown
// проверки не запускаются.
func (h *Health) Ready(ctx context.Context) Report {
	switch {
	case h.shuttingDown.Load():
		return Report{Checks: map[string]CheckResult{checkShutdown: {Err: ErrShuttingDown}}}
	case !h.started.Load():
		return Report{Checks: map[string]CheckResult{checkStarted: {Err: ErrNotStarted}}}
	}
	return h.run(ctx, probeReady, h.snapshot(&h.ready))
}

func (h *Health) startup() Report {
	if !h.started.Load() {
		return Report{Checks: map[string]CheckResult{checkStarted: {Err: ErrNotStarted}}}
	}
	return Report{OK: true, Checks: map[string]CheckResult{}}
}

func (h *Health) snapshot(list *[]entry) []entry {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return append([]entry(nil), *list...)
}

func (h *Health) run(ctx context.Context, probe string, entries []entry) Report {
	results := make([]error, len(entries))
	var wg sync.WaitGroup
	for i, e := range entries {
		wg.Go(func() { results[i] = runCheck(ctx, e) })
	}
	wg.Wait()

	r := Report{OK: true, Checks: make(map[string]CheckResult, len(entries))}
	for i, e := range entries {
		err := results[i]
		r.Checks[e.checker.Name()] = CheckResult{Err: err, Optional: e.optional}
		if err != nil && !e.optional {
			r.OK = false
		}
		h.trackState(ctx, probe, e.checker.Name(), err)
	}
	return r
}

// runCheck ждёт результат проверки не дольше её таймаута. Одновременные пробы
// получают результат одного запуска. Проверка, игнорирующая ctx, не задерживает
// ответ, и зависшая проверка не плодит горутины на каждом запросе пробы: пока
// запуск не вернулся, новые пробы ждут его и по таймауту получают ошибку.
func runCheck(ctx context.Context, e entry) error {
	c := e.flight.join(ctx, e)
	ctx, cancel := context.WithTimeout(ctx, e.timeout)
	defer cancel()
	select {
	case <-c.done:
		return c.err
	case <-ctx.Done():
		return fmt.Errorf("health: check %q: %w", e.checker.Name(), ctx.Err())
	}
}

// join возвращает текущий запуск проверки или начинает новый.
func (f *flight) join(ctx context.Context, e entry) *call {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cur != nil {
		return f.cur
	}
	c := &call{done: make(chan struct{})}
	f.cur = c
	// Запуск общий: отмена ctx одного вызывающего (клиент отключился) не должна
	// обрывать проверку для остальных. Значения ctx (trace) сохраняются.
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), e.timeout)
	go func() {
		defer cancel()
		c.err = safeCheck(rctx, e.checker)
		f.mu.Lock()
		f.cur = nil
		f.mu.Unlock()
		close(c.done)
	}()
	return c
}

// safeCheck вызывает проверку, превращая панику в ошибку.
func safeCheck(ctx context.Context, c Checker) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("health: check %q panicked: %v", c.Name(), p)
		}
	}()
	return c.Check(ctx) //nolint:wrapcheck // ошибка проверки попадает в отчёт как есть
}

func (h *Health) trackState(ctx context.Context, probe, name string, err error) {
	key := probe + "/" + name
	h.stateMu.Lock()
	wasFailing := h.failing[key]
	h.failing[key] = err != nil
	h.stateMu.Unlock()

	switch {
	case err != nil && !wasFailing:
		h.log.LogAttrs(ctx, slog.LevelWarn, "health: check failed",
			slog.String("probe", probe), slog.String("check", name), slog.Any("err", err))
	case err == nil && wasFailing:
		h.log.LogAttrs(ctx, slog.LevelInfo, "health: check recovered",
			slog.String("probe", probe), slog.String("check", name))
	}
}
