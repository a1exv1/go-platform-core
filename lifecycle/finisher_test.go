package lifecycle_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/a1exv1/go-platform-core/lifecycle"
)

// attrHandler пишет в журнал сообщение и атрибуты записи.
type attrHandler struct{ j *journal }

func (h attrHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h attrHandler) Handle(_ context.Context, r slog.Record) error {
	var b strings.Builder
	b.WriteString("log " + r.Message)
	r.Attrs(func(a slog.Attr) bool {
		fmt.Fprintf(&b, " %s=%v", a.Key, a.Value)
		return true
	})
	h.j.add(b.String())
	return nil
}
func (h attrHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h attrHandler) WithGroup(string) slog.Handler      { return h }

func hasEvent(events []string, prefix string) bool {
	for _, e := range events {
		if strings.HasPrefix(e, prefix) {
			return true
		}
	}
	return false
}

func TestTaskAppReturnsNil(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		app := lifecycle.New(lifecycle.WithLogger(discardLogger()),
			lifecycle.OnShutdown(func() { j.add("hook shutdown") }))
		app.Add("infra", &fake{name: "infra", j: j})
		app.Add("job", lifecycle.Task(func(context.Context) error { j.add("job ran"); return nil }))
		begin := time.Now()
		if err := app.Run(t.Context()); err != nil {
			t.Fatalf("Run() = %v, want nil", err)
		}
		if d := time.Since(begin); d >= time.Second {
			t.Errorf("Run() took %v: no drain expected", d)
		}
		ev := j.get()
		if eventIndex(ev, "hook shutdown") < 0 || eventIndex(ev, "stop infra") < eventIndex(ev, "job ran") {
			t.Errorf("events = %q", ev)
		}
	})
}

func TestTwoTasksWaitBoth(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		a, b := newFinishing("a", j), newFinishing("b", j)
		app := lifecycle.New(lifecycle.WithLogger(discardLogger()))
		app.Add("a", a)
		app.Add("b", b)
		res := make(chan error, 1)
		go func() { res <- app.Run(t.Context()) }()
		close(a.done)
		synctest.Wait()
		select {
		case err := <-res:
			t.Fatalf("Run() returned before b finished: %v", err)
		default:
		}
		close(b.done)
		if err := <-res; err != nil {
			t.Fatalf("Run() = %v", err)
		}
	})
}

func TestMixedAppStopsAfterTask(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		app := lifecycle.New(lifecycle.WithLogger(slog.New(attrHandler{j})))
		app.Add("http", &fake{name: "http", j: j})
		app.Add("migrate", lifecycle.Task(func(context.Context) error { return nil }))
		if err := app.Run(t.Context()); err != nil {
			t.Fatalf("Run() = %v", err)
		}
		ev := j.get()
		if !hasEvent(ev, "log lifecycle: component finished component=migrate") {
			t.Errorf("no finished event: %q", ev)
		}
		if !hasEvent(ev, "log lifecycle: shutting down reason=tasks finished tasks=[migrate]") {
			t.Errorf("no tasks finished event: %q", ev)
		}
		if eventIndex(ev, "stop http") < 0 {
			t.Errorf("http not stopped: %q", ev)
		}
	})
}

func TestSignalWithUnfinishedTask(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		ctx, stop := signalCtx(t)
		app := lifecycle.New(lifecycle.WithLogger(slog.New(attrHandler{j})), lifecycle.OnStarted(stop))
		app.Add("job", newFinishing("job", j))
		err := app.Run(ctx)
		if !errors.Is(err, lifecycle.ErrUnfinished) || !strings.Contains(err.Error(), "job") {
			t.Fatalf("Run() = %v, want ErrUnfinished naming job", err)
		}
		if !hasEvent(j.get(), "log lifecycle: tasks unfinished tasks=[job]") {
			t.Errorf("no unfinished warning: %q", j.get())
		}
	})
}

func TestSignalNamesOnlyUnfinished(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		ctx, stop := signalCtx(t)
		a, b := newFinishing("first", j), newFinishing("second", j)
		close(a.done)
		app := lifecycle.New(lifecycle.WithLogger(discardLogger()), lifecycle.WithDrainDelay(0),
			lifecycle.OnStarted(func() { go func() { time.Sleep(time.Millisecond); stop() }() }))
		app.Add("first", a)
		app.Add("second", b)
		err := app.Run(ctx)
		if !errors.Is(err, lifecycle.ErrUnfinished) {
			t.Fatalf("Run() = %v", err)
		}
		if strings.Contains(err.Error(), "first") || !strings.Contains(err.Error(), "second") {
			t.Errorf("Run() = %v, want only second", err)
		}
	})
}

func TestFailureWithUnfinishedTask(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		a := newFailing("a", j)
		app := lifecycle.New(lifecycle.WithLogger(discardLogger()),
			lifecycle.OnStarted(func() { a.ch <- errBoom }))
		app.Add("a", a)
		app.Add("job", newFinishing("job", j))
		err := app.Run(t.Context())
		if !errors.Is(err, errBoom) || !errors.Is(err, lifecycle.ErrUnfinished) {
			t.Fatalf("Run() = %v, want failure and ErrUnfinished", err)
		}
	})
}

func TestFailureBeatsFinished(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		c := &failFinishing{finishing: newFinishing("c", j), ch: make(chan error, 1)}
		c.startFn = func(context.Context) error {
			c.ch <- errBoom
			close(c.done)
			return nil
		}
		app := lifecycle.New(lifecycle.WithLogger(discardLogger()))
		app.Add("c", c)
		app.Add("next", &fake{name: "next", j: j})
		if err := app.Run(t.Context()); !errors.Is(err, errBoom) {
			t.Fatalf("Run() = %v, want failure", err)
		}
	})
}

func TestTaskDoneDuringStart(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		job := newFinishing("job", j)
		job.startFn = func(context.Context) error { close(job.done); return nil }
		app := lifecycle.New(lifecycle.WithLogger(discardLogger()),
			lifecycle.OnStarted(func() { j.add("hook started") }))
		app.Add("job", job)
		app.Add("after", &fake{name: "after", j: j, startFn: func(context.Context) error {
			synctest.Wait() // «сделано» уже доставлено до старта следующего компонента
			return nil
		}})
		if err := app.Run(t.Context()); err != nil {
			t.Fatalf("Run() = %v", err)
		}
		assertEvents(t, j, "start job", "start after", "hook started", "stop after", "stop job")
	})
}

func TestUnfinishedOnStartPaths(t *testing.T) {
	t.Parallel()
	tests := map[string]func(app *lifecycle.App, stop func()) []lifecycle.Option{
		"signal during start": func(app *lifecycle.App, stop func()) []lifecycle.Option {
			app.Add("b", &fake{name: "b", j: &journal{}, startFn: func(ctx context.Context) error {
				stop()
				return ctx.Err()
			}})
			return nil
		},
		"start error": func(app *lifecycle.App, _ func()) []lifecycle.Option {
			app.Add("b", &fake{name: "b", j: &journal{}, startErr: errBoom})
			return nil
		},
	}
	for name, add := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ctx, stop := signalCtx(t)
				app := lifecycle.New(lifecycle.WithLogger(discardLogger()))
				app.Add("job", newFinishing("job", &journal{}))
				add(app, stop)
				if err := app.Run(ctx); !errors.Is(err, lifecycle.ErrUnfinished) {
					t.Fatalf("Run() = %v, want ErrUnfinished", err)
				}
			})
		})
	}
	t.Run("panic in OnStarted", func(t *testing.T) {
		t.Parallel()
		app := lifecycle.New(lifecycle.WithLogger(discardLogger()), lifecycle.OnStarted(func() { panic("x") }))
		app.Add("job", newFinishing("job", &journal{}))
		if err := app.Run(t.Context()); !errors.Is(err, lifecycle.ErrUnfinished) {
			t.Fatalf("Run() = %v, want ErrUnfinished", err)
		}
	})
	t.Run("not started task counts", func(t *testing.T) {
		t.Parallel()
		app := lifecycle.New(lifecycle.WithLogger(discardLogger()))
		app.Add("a", &fake{name: "a", j: &journal{}, startErr: errBoom})
		app.Add("job", newFinishing("job", &journal{}))
		if err := app.Run(t.Context()); !errors.Is(err, lifecycle.ErrUnfinished) || !strings.Contains(err.Error(), "job") {
			t.Fatalf("Run() = %v, want ErrUnfinished naming job", err)
		}
	})
}

func TestFinisherClosedOnStopIsUnfinished(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		ctx, stop := signalCtx(t)
		job := newFinishing("job", j)
		job.stopFn = func(context.Context) error { close(job.done); return nil }
		app := lifecycle.New(lifecycle.WithLogger(discardLogger()), lifecycle.WithDrainDelay(0),
			lifecycle.OnStarted(stop))
		app.Add("job", job)
		if err := app.Run(ctx); !errors.Is(err, lifecycle.ErrUnfinished) {
			t.Fatalf("Run() = %v, want ErrUnfinished: closing Finished in Stop is not done", err)
		}
	})
}
