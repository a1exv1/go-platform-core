package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// Worker превращает блокирующую функцию фонового цикла (консьюмер, поллер,
// Run(ctx) error стороннего воркера) в [Component].
//
// Start запускает fn в горутине и сразу возвращается. Контекст fn несёт
// значения контекста Start (трассировку, логгер), но не его отмену; он
// отменяется в Stop. Stop ждёт возврата fn до дедлайна своего ctx. Если fn
// не вернулась к дедлайну, Stop возвращает ошибку дедлайна, а горутина fn
// остаётся работать: fn должна уважать отмену ctx.
//
// Возврат fn до Stop — отказ (компонент реализует [Failer]): с ошибкой fn,
// а при nil — с [ErrWorkerReturned], потому что воркер, вышедший сам, — сбой.
// context.Canceled, возвращённая до Stop, — тоже отказ. После Stop
// context.Canceled не ошибка, другую ошибку fn возвращает Stop. Если fn уже
// вернулась сама, Stop возвращает nil: отказ доставлен через Failed.
// Паника fn — отказ. Повторный Start — ошибка; Stop без Start и повторный
// Stop безопасны. fn == nil — паника.
func Worker(fn func(ctx context.Context) error) Component {
	if fn == nil {
		panic("lifecycle: Worker with nil fn")
	}
	return workerComponent{newBlocking(fn, false)}
}

// Task превращает блокирующую функцию конечной работы в [Component],
// который реализует [Finisher].
//
// Task — для приложений, чья цель — сама работа: cron- и batch-задача,
// миграция как отдельный запуск. Разовую работу при запуске сервиса делайте в
// Start компонента или в хуке [OnStarted], а не через Task: [App] с задачей
// останавливается, когда все задачи сделаны, вместе с серверами.
//
// Возврат fn с nil до Stop — «работа сделана»: канал Finished закрывается.
// Ошибка — отказ, как у [Worker]. Остальное поведение — как у [Worker].
func Task(fn func(ctx context.Context) error) Component {
	if fn == nil {
		panic("lifecycle: Task with nil fn")
	}
	return taskComponent{newBlocking(fn, true)}
}

type workerComponent struct{ *blocking }

type taskComponent struct{ *blocking }

// Finished закрывается, когда fn вернула nil до Stop.
func (t taskComponent) Finished() <-chan struct{} { return t.finished }

var (
	_ Failer   = workerComponent{}
	_ Failer   = taskComponent{}
	_ Finisher = taskComponent{}
)

// blocking — общая часть Worker и Task.
type blocking struct {
	fn   func(ctx context.Context) error
	task bool

	failed   chan error    // ёмкость 1, не больше одной отправки
	finished chan struct{} // закрывается при «сделано» (только Task)
	done     chan struct{} // закрывается, когда fn вернулась

	mu       sync.Mutex
	started  bool
	stopping bool  // Stop вызван до возврата fn
	returned bool  // fn вернулась сама, до Stop
	result   error // результат fn после Stop; читать после done
	cancel   context.CancelFunc
}

func newBlocking(fn func(ctx context.Context) error, task bool) *blocking {
	return &blocking{
		fn:       fn,
		task:     task,
		failed:   make(chan error, 1),
		finished: make(chan struct{}),
		done:     make(chan struct{}),
	}
}

func (b *blocking) Start(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.started {
		return errors.New("lifecycle: already started")
	}
	b.started = true
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	b.cancel = cancel
	go b.run(runCtx)
	return nil
}

func (b *blocking) run(ctx context.Context) {
	err := b.call(ctx)
	b.mu.Lock()
	if b.stopping {
		if errors.Is(err, context.Canceled) {
			err = nil
		}
		b.result = err
	} else {
		b.returned = true
		b.report(err)
	}
	b.mu.Unlock()
	b.cancel()
	close(b.done)
}

func (b *blocking) call(ctx context.Context) (err error) {
	defer catchPanic(&err)
	return b.fn(ctx)
}

// report сообщает о возврате fn до Stop. Вызывается под mu один раз.
func (b *blocking) report(err error) {
	switch {
	case err == nil && b.task:
		close(b.finished)
		return
	case err == nil:
		err = ErrWorkerReturned
	}
	b.failed <- err // ёмкость 1, отправка единственная
}

func (b *blocking) Stop(ctx context.Context) error {
	b.mu.Lock()
	if !b.started || b.returned {
		b.mu.Unlock()
		return nil
	}
	b.stopping = true
	b.mu.Unlock()
	b.cancel()
	select {
	case <-b.done:
		return b.result
	case <-ctx.Done():
		return fmt.Errorf("lifecycle: wait for fn: %w", ctx.Err())
	}
}

// Failed реализует [Failer].
func (b *blocking) Failed() <-chan error { return b.failed }
