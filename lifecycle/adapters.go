package lifecycle

import (
	"context"
	"fmt"
	"io"
)

// Func собирает Component из функций. Любая из них может быть nil.
func Func(start, stop func(ctx context.Context) error) Component {
	return funcComponent{start: start, stop: stop}
}

type funcComponent struct {
	start, stop func(ctx context.Context) error
}

func (f funcComponent) Start(ctx context.Context) error {
	if f.start == nil {
		return nil
	}
	return f.start(ctx)
}

func (f funcComponent) Stop(ctx context.Context) error {
	if f.stop == nil {
		return nil
	}
	return f.stop(ctx)
}

// Closer превращает io.Closer в Component. Start ничего не делает, Stop
// вызывает Close в горутине и возвращается по дедлайну ctx, даже если
// Close ещё не завершился.
func Closer(c io.Closer) Component {
	if c == nil {
		panic("lifecycle: Closer with nil io.Closer")
	}
	return CloseFunc(c.Close)
}

// CloseFunc — как [Closer], но для функции закрытия без ctx.
func CloseFunc(fn func() error) Component {
	if fn == nil {
		panic("lifecycle: CloseFunc with nil fn")
	}
	return Func(nil, func(ctx context.Context) error {
		return callWithContext(ctx, func(context.Context) (err error) {
			defer catchPanic(&err) // горутина callWithContext: паника убила бы процесс
			return fn()
		})
	})
}

// callWithContext вызывает fn в горутине и возвращается по её результату
// или по ctx.Done(). Канал буферизован: опоздавшая горутина не зависнет.
func callWithContext(ctx context.Context, fn func(context.Context) error) error {
	res := make(chan error, 1)
	go func() { res <- fn(ctx) }()
	select {
	case err := <-res:
		return err
	case <-ctx.Done():
		return fmt.Errorf("lifecycle: close: %w", ctx.Err())
	}
}
