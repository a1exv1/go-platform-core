package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"
)

// App запускает компоненты в порядке Add и останавливает в обратном.
type App struct {
	opts options

	mu    sync.Mutex
	comps []*component
	names map[string]bool
	ran   bool
}

type component struct {
	name        string
	c           Component
	stopTimeout time.Duration
}

// New создаёт App.
func New(opts ...Option) *App {
	o := options{
		log:             slog.Default(),
		startTimeout:    defaultStartTimeout,
		drainDelay:      defaultDrainDelay,
		shutdownTimeout: defaultShutdownTimeout,
	}
	for _, opt := range opts {
		opt(&o)
	}
	return &App{opts: o, names: map[string]bool{}}
}

// Add регистрирует компонент. Запуск идёт в порядке Add, остановка — в
// обратном. name используется в логах и ошибках и должен быть уникален.
// Add после Run, nil-компонент и повторное имя — паника.
func (a *App) Add(name string, c Component, opts ...AddOption) {
	if c == nil {
		panic(fmt.Sprintf("lifecycle: Add(%q) with nil Component", name))
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ran {
		panic(fmt.Sprintf("lifecycle: Add(%q) after Run", name))
	}
	if a.names[name] {
		panic(fmt.Sprintf("lifecycle: duplicate component %q", name))
	}
	comp := &component{name: name, c: c}
	for _, opt := range opts {
		opt(comp)
	}
	a.names[name] = true
	a.comps = append(a.comps, comp)
}

// Run запускает компоненты, ждёт отмены ctx (обычно сигнал из
// [NotifyContext]) или отказа компонента и останавливает сервис.
//
// Возвращает nil, если остановка штатная (отмена ctx) и Stop прошли без
// ошибок; иначе — errors.Join причины отказа и ошибок Stop.
// Отмена ctx во время запуска — не ошибка: запущенное откатывается.
func (a *App) Run(ctx context.Context) error {
	a.mu.Lock()
	if a.ran {
		a.mu.Unlock()
		return ErrAlreadyRun
	}
	a.ran = true
	comps := a.comps
	a.mu.Unlock()

	w := newWatcher(len(comps))
	defer w.close()

	started, err := a.start(ctx, comps, w)
	if err != nil || ctx.Err() != nil {
		// Откат: без хуков OnShutdown и без паузы drain.
		err = errors.Join(err, a.stop(ctx, started, w))
		return errors.Join(err, a.late(ctx, w))
	}
	for _, fn := range a.opts.onStarted {
		fn()
	}

	var cause error
	drain := a.opts.drainDelay
	select {
	case <-ctx.Done():
		a.logCause(ctx)
	case f := <-w.failures:
		cause = a.failed(ctx, f)
		drain = 0 // отказ: сервис уже неисправен, drain только задержит перезапуск
	}
	err = errors.Join(cause, a.shutdown(ctx, started, w, drain))
	return errors.Join(err, a.late(ctx, w))
}

// late останавливает наблюдение и возвращает отказы, которые пришли
// во время остановки, но ещё не были обработаны.
func (a *App) late(ctx context.Context, w *watcher) error {
	w.close()
	var errs []error
	for _, f := range w.pending() {
		errs = append(errs, a.failed(context.WithoutCancel(ctx), f))
	}
	return errors.Join(errs...)
}

func (a *App) start(ctx context.Context, comps []*component, w *watcher) ([]*component, error) {
	startCtx, cancel := context.WithTimeout(ctx, a.opts.startTimeout)
	defer cancel()
	started := make([]*component, 0, len(comps))
	for _, c := range comps {
		if ctx.Err() != nil {
			return started, nil
		}
		select {
		case f := <-w.failures:
			return started, a.failed(ctx, f)
		default:
		}
		if err := startCtx.Err(); err != nil {
			return started, fmt.Errorf("lifecycle: start %q: %w", c.name, err)
		}
		begin := time.Now()
		if err := c.c.Start(startCtx); err != nil {
			if ctx.Err() != nil {
				return started, nil // запуск прерван отменой ctx: штатно
			}
			return started, fmt.Errorf("lifecycle: start %q: %w", c.name, err)
		}
		a.opts.log.LogAttrs(ctx, slog.LevelInfo, "lifecycle: component started",
			slog.String("component", c.name), slog.Duration("duration", time.Since(begin)))
		started = append(started, c)
		w.watch(c)
		if ctx.Err() == nil && startCtx.Err() != nil {
			// Start проигнорировал ctx и вернулся после дедлайна.
			return started, fmt.Errorf("lifecycle: start %q: %w", c.name, startCtx.Err())
		}
	}
	select {
	case f := <-w.failures:
		return started, a.failed(ctx, f)
	default:
	}
	return started, nil
}

// failed пишет отказ в лог как событие и возвращает его как ошибку.
// Полную цепочку ошибки логирует тот, кто получит результат Run.
func (a *App) failed(ctx context.Context, f failure) error {
	a.opts.log.LogAttrs(ctx, slog.LevelWarn, "lifecycle: component failed",
		slog.String("component", f.name))
	return fmt.Errorf("lifecycle: component %q failed: %w", f.name, f.err)
}

func (a *App) logCause(ctx context.Context) {
	if se, ok := errors.AsType[*SignalError](context.Cause(ctx)); ok {
		a.opts.log.LogAttrs(ctx, slog.LevelInfo, "lifecycle: shutting down",
			slog.String("reason", "signal"), slog.String("signal", se.Signal.String()))
		return
	}
	a.opts.log.LogAttrs(ctx, slog.LevelInfo, "lifecycle: shutting down",
		slog.String("reason", "context canceled"))
}

// shutdown — остановка после запуска: хуки, пауза drain (если > 0), Stop.
func (a *App) shutdown(ctx context.Context, started []*component, w *watcher, drain time.Duration) error {
	for _, fn := range a.opts.onShutdown {
		fn()
	}
	var errs []error
	if drain > 0 {
		a.opts.log.LogAttrs(ctx, slog.LevelInfo, "lifecycle: draining",
			slog.Duration("delay", drain))
		timer := time.NewTimer(drain)
	drain:
		for {
			select {
			case <-timer.C:
				break drain
			case f := <-w.failures:
				errs = append(errs, a.failed(ctx, f))
			}
		}
	}
	return errors.Join(append(errs, a.stop(ctx, started, w))...)
}

// stop останавливает компоненты в обратном порядке с общим бюджетом.
// Контекст Stop не наследует отмену ctx.
func (a *App) stop(ctx context.Context, started []*component, w *watcher) error {
	base := context.WithoutCancel(ctx)
	deadline := time.Now().Add(a.opts.shutdownTimeout)
	var errs []error
	for _, c := range slices.Backward(started) {
		window := time.Until(deadline)
		if window <= 0 {
			window = minStopWindow // общий бюджет исчерпан: всё равно даём шанс закрыться
		}
		if c.stopTimeout > 0 {
			window = min(window, c.stopTimeout)
		}
		begin := time.Now()
		err := stopWithin(base, c, window)
		a.opts.log.LogAttrs(base, slog.LevelInfo, "lifecycle: component stopped",
			slog.String("component", c.name), slog.Duration("duration", time.Since(begin)),
			slog.Bool("ok", err == nil))
		if err != nil {
			errs = append(errs, err)
		}
		// Отказы, пришедшие во время остановки, тоже попадают в результат.
		for _, f := range w.pending() {
			errs = append(errs, a.failed(base, f))
		}
	}
	return errors.Join(errs...)
}

// stopWithin вызывает Stop в горутине и возвращается не позже окна, даже
// если компонент нарушает контракт и игнорирует ctx.
func stopWithin(base context.Context, c *component, window time.Duration) error {
	ctx, cancel := context.WithTimeout(base, window)
	defer cancel()
	res := make(chan error, 1)
	go func() { res <- c.c.Stop(ctx) }()
	select {
	case err := <-res:
		if err != nil {
			return fmt.Errorf("lifecycle: stop %q: %w", c.name, err)
		}
		return nil
	case <-ctx.Done():
		return fmt.Errorf("lifecycle: stop %q: %w", c.name, ctx.Err())
	}
}
