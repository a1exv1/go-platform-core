package lifecycle_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/a1exv1/go-platform-core/lifecycle"
)

func TestFailureAfterStart(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		b := newFailing("b", j)
		app := lifecycle.New(
			lifecycle.OnStarted(func() { b.ch <- errBoom }),
			lifecycle.OnShutdown(func() { j.add("shutdown") }),
		)
		app.Add("a", &fake{name: "a", j: j})
		app.Add("b", b)
		begin := time.Now()
		err := app.Run(t.Context())
		if !errors.Is(err, errBoom) || !strings.Contains(err.Error(), `"b"`) {
			t.Errorf("Run() = %v", err)
		}
		// Отказ — не плановая остановка: drain только задержал бы перезапуск.
		if d := time.Since(begin); d != 0 {
			t.Errorf("Run() took %v, want no drain after failure", d)
		}
		assertEvents(t, j, "start a", "start b", "shutdown", "stop b", "stop a")
	})
}

func TestFailureDuringStart(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		a := newFailing("a", j)
		app := lifecycle.New(lifecycle.OnShutdown(func() { j.add("shutdown") }))
		app.Add("a", a)
		app.Add("b", &fake{name: "b", j: j, startFn: func(context.Context) error {
			a.ch <- errBoom
			<-time.After(time.Second)
			return nil
		}})
		app.Add("c", &fake{name: "c", j: j})
		begin := time.Now()
		err := app.Run(t.Context())
		if !errors.Is(err, errBoom) || !strings.Contains(err.Error(), `"a"`) {
			t.Errorf("Run() = %v", err)
		}
		if d := time.Since(begin); d != time.Second {
			t.Errorf("Run() took %v, want 1s (no drain)", d)
		}
		assertEvents(t, j, "start a", "start b", "stop b", "stop a")
	})
}

func TestFailureDuringDrain(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		ctx, stop := signalCtx(t)
		a := newFailing("a", j)
		app := lifecycle.New(
			lifecycle.OnStarted(stop),
			lifecycle.OnShutdown(func() {
				go func() {
					<-time.After(time.Second)
					a.ch <- errBoom
				}()
			}),
		)
		app.Add("a", a)
		app.Add("b", &fake{name: "b", j: j})
		err := app.Run(ctx)
		if !errors.Is(err, errBoom) {
			t.Errorf("Run() = %v", err)
		}
		assertEvents(t, j, "start a", "start b", "stop b", "stop a")
	})
}

func TestClosedFailedChannel(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		ctx, stop := signalCtx(t)
		a := newFailing("a", j)
		app := lifecycle.New(lifecycle.WithDrainDelay(0), lifecycle.OnStarted(func() {
			close(a.ch)
			go func() {
				<-time.After(time.Second)
				stop()
			}()
		}))
		app.Add("a", a)
		begin := time.Now()
		if err := app.Run(ctx); err != nil {
			t.Errorf("Run() = %v, want nil", err)
		}
		if d := time.Since(begin); d != time.Second {
			t.Errorf("Run() returned after %v, want 1s (closed channel is not a failure)", d)
		}
	})
}

func TestNoGoroutineLeak(t *testing.T) {
	t.Parallel()
	// synctest.Test падает, если горутины App остались заблокированы после Run.
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := signalCtx(t)
		app := lifecycle.New(lifecycle.WithDrainDelay(0), lifecycle.OnStarted(stop))
		for _, n := range []string{"a", "b", "c"} {
			app.Add(n, newFailing(n, &journal{}))
		}
		if err := app.Run(ctx); err != nil {
			t.Fatal(err)
		}
	})
}

func TestFailedWatchedOnlyAfterStart(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		a := newFailing("a", j)
		a.startFn = func(context.Context) error {
			a.ch <- errBoom // до завершения Start
			<-time.After(time.Second)
			j.add("start a done")
			return nil
		}
		app := lifecycle.New(lifecycle.WithDrainDelay(0))
		app.Add("a", a)
		err := app.Run(t.Context())
		if !errors.Is(err, errBoom) {
			t.Errorf("Run() = %v", err)
		}
		assertEvents(t, j, "start a", "start a done", "stop a")
	})
}
