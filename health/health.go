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

	// shutdownCh закрывается при первом MarkShuttingDown. Создаётся лениво,
	// чтобы нулевое значение Health не паниковало.
	shutdownInit  sync.Once
	shutdownClose sync.Once
	shutdownCh    chan struct{}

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
	// track записывает результат запуска в состояние проверки (для логов
	// смены состояния). Вызывается один раз на запуск, а не на вызывающего.
	track func(ctx context.Context, err error)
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
	name := c.Name()
	e := entry{
		checker: c, timeout: defaultCheckTimeout, flight: new(flight),
		track: func(ctx context.Context, err error) { h.trackState(ctx, probe, name, err) },
	}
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

// MarkShuttingDown отмечает начало остановки: readiness сразу становится 503,
// канал [Health.ShuttingDown] закрывается. Повторные и одновременные вызовы
// безопасны.
func (h *Health) MarkShuttingDown() {
	// Флаг ставится до закрытия канала: кто увидел закрытый канал, тот
	// получает от Ready «не готов».
	h.shuttingDown.Store(true)
	h.shutdownClose.Do(func() { close(h.shutdownChan()) })
}

// ShuttingDown возвращает канал, который закрывается при первом вызове
// MarkShuttingDown. Канал один на экземпляр Health и доступен сразу после New.
//
// Транспорт с подпиской на статус (Watch в grpc.health.v1) ждёт этот канал,
// а не опрашивает Ready: Ready при каждом вызове заново запускает проверки.
// К моменту, когда канал виден закрытым, Ready уже отвечает «не готов».
func (h *Health) ShuttingDown() <-chan struct{} { return h.shutdownChan() }

func (h *Health) shutdownChan() chan struct{} {
	h.shutdownInit.Do(func() { h.shutdownCh = make(chan struct{}) })
	return h.shutdownCh
}

// Started сообщает, вызван ли MarkStarted.
func (h *Health) Started() bool { return h.started.Load() }

// Live выполняет liveness-проверки.
func (h *Health) Live(ctx context.Context) Report {
	return h.run(ctx, h.snapshot(&h.live))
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
	return h.run(ctx, h.snapshot(&h.ready))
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

func (h *Health) run(ctx context.Context, entries []entry) Report {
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
	logCtx := context.WithoutCancel(ctx)
	rctx, cancel := context.WithTimeout(logCtx, e.timeout)
	go func() {
		defer cancel()
		res := make(chan error, 1)
		go func() { res <- safeCheck(rctx, e.checker) }()
		returned := true
		select {
		case c.err = <-res:
		case <-rctx.Done():
			// Проверка игнорирует ctx: запуск считается упавшим по своему таймауту.
			c.err = fmt.Errorf("health: check %q: %w", e.checker.Name(), rctx.Err())
			returned = false
		}
		// Состояние меняет результат запуска, а не дедлайн отдельного вызывающего.
		e.track(logCtx, c.err)
		if returned {
			// Запуск снимается до close(done): проба, пришедшая после ответа
			// предыдущей, начинает новый запуск, а не получает старый результат.
			f.release()
			close(c.done)
			return
		}
		close(c.done)
		// Новый запуск — только после возврата зависшей проверки. Её поздний
		// результат не нужен: запуск уже засчитан упавшим по таймауту.
		<-res //nolint:errcheck // результат зависшей проверки уже не нужен
		f.release()
	}()
	return c
}

// release снимает текущий запуск: следующая проба начнёт новый.
func (f *flight) release() {
	f.mu.Lock()
	f.cur = nil
	f.mu.Unlock()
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
