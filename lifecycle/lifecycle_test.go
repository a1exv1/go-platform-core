package lifecycle_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/a1exv1/go-platform-core/lifecycle"
)

func assertEvents(t *testing.T, j *journal, want ...string) {
	t.Helper()
	if got := j.get(); !slices.Equal(got, want) {
		t.Errorf("events = %q\nwant     %q", got, want)
	}
}

func TestStartStopOrder(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		ctx, stop := signalCtx(t)
		app := lifecycle.New(
			lifecycle.WithDrainDelay(0),
			lifecycle.OnStarted(func() { j.add("started"); stop() }),
		)
		for _, n := range []string{"a", "b", "c"} {
			app.Add(n, &fake{name: n, j: j})
		}
		if err := app.Run(ctx); err != nil {
			t.Fatalf("Run() = %v", err)
		}
		assertEvents(t, j, "start a", "start b", "start c", "started", "stop c", "stop b", "stop a")
	})
}

func TestHooksOrderAndDrain(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		ctx, stop := signalCtx(t)
		var shutdownAt time.Time
		app := lifecycle.New(
			lifecycle.OnStarted(stop),
			lifecycle.OnShutdown(func() { shutdownAt = time.Now(); j.add("shutdown 1") }),
			lifecycle.OnShutdown(func() { j.add("shutdown 2") }),
		)
		var stopAt time.Time
		app.Add("a", &fake{name: "a", j: j, stopFn: func(context.Context) error { stopAt = time.Now(); return nil }})
		if err := app.Run(ctx); err != nil {
			t.Fatalf("Run() = %v", err)
		}
		assertEvents(t, j, "start a", "shutdown 1", "shutdown 2", "stop a")
		if d := stopAt.Sub(shutdownAt); d != 10*time.Second {
			t.Errorf("drain = %v, want default 10s", d)
		}
	})
}

func TestRollbackOnStartError(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		app := lifecycle.New(lifecycle.OnShutdown(func() { j.add("shutdown") }))
		app.Add("a", &fake{name: "a", j: j})
		app.Add("b", &fake{name: "b", j: j, startErr: errBoom})
		app.Add("c", &fake{name: "c", j: j})
		begin := time.Now()
		err := app.Run(t.Context())
		if !errors.Is(err, errBoom) || !strings.Contains(err.Error(), `"b"`) {
			t.Errorf("Run() = %v", err)
		}
		assertEvents(t, j, "start a", "start b", "stop a")
		if d := time.Since(begin); d != 0 {
			t.Errorf("rollback took %v, want no drain", d)
		}
	})
}

func TestSignalDuringStart(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		ctx, stop := signalCtx(t)
		app := lifecycle.New()
		app.Add("a", &fake{name: "a", j: j})
		app.Add("b", &fake{name: "b", j: j, startFn: func(ctx context.Context) error {
			stop()
			return ctx.Err()
		}})
		app.Add("c", &fake{name: "c", j: j})
		if err := app.Run(ctx); err != nil {
			t.Errorf("Run() = %v, want nil", err)
		}
		assertEvents(t, j, "start a", "start b", "stop a")
	})
}

func TestSignalBetweenStarts(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		ctx, stop := signalCtx(t)
		app := lifecycle.New()
		app.Add("a", &fake{name: "a", j: j, startFn: func(context.Context) error { stop(); return nil }})
		app.Add("b", &fake{name: "b", j: j})
		if err := app.Run(ctx); err != nil {
			t.Errorf("Run() = %v, want nil", err)
		}
		assertEvents(t, j, "start a", "stop a")
	})
}

func TestStartTimeout(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		app := lifecycle.New(lifecycle.WithStartTimeout(5 * time.Second))
		app.Add("a", &fake{name: "a", j: j})
		app.Add("b", &fake{name: "b", j: j, startFn: func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		}})
		begin := time.Now()
		err := app.Run(t.Context())
		if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), `"b"`) {
			t.Errorf("Run() = %v", err)
		}
		if d := time.Since(begin); d != 5*time.Second {
			t.Errorf("start timeout after %v, want 5s", d)
		}
		assertEvents(t, j, "start a", "start b", "stop a")
	})
}

func TestStopErrorsJoined(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		ctx, stop := signalCtx(t)
		errA, errC := errors.New("a failed"), errors.New("c failed")
		app := lifecycle.New(lifecycle.WithDrainDelay(0), lifecycle.OnStarted(stop))
		app.Add("a", &fake{name: "a", j: j, stopErr: errA})
		app.Add("b", &fake{name: "b", j: j})
		app.Add("c", &fake{name: "c", j: j, stopErr: errC})
		err := app.Run(ctx)
		if !errors.Is(err, errA) || !errors.Is(err, errC) {
			t.Errorf("Run() = %v", err)
		}
		assertEvents(t, j, "start a", "start b", "start c", "stop c", "stop b", "stop a")
	})
}

func TestStopBudgets(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		ctx, stop := signalCtx(t)
		app := lifecycle.New(lifecycle.WithDrainDelay(0), lifecycle.OnStarted(stop))
		x := &fake{name: "x", j: j}
		y := &fake{name: "y", j: j, stopFn: func(ctx context.Context) error { <-ctx.Done(); return nil }}
		z := &fake{name: "z", j: j, stopFn: func(context.Context) error { <-time.After(18 * time.Second); return nil }}
		w := &fake{name: "w", j: j}
		app.Add("x", x)
		app.Add("y", y)
		app.Add("z", z)
		app.Add("w", w, lifecycle.StopTimeout(3*time.Second))
		_ = app.Run(ctx) // y может вернуть ошибку дедлайна: здесь важны только окна
		for _, tc := range []struct {
			f    *fake
			want time.Duration
		}{
			{w, 3 * time.Second},  // персональный бюджет
			{z, 20 * time.Second}, // весь общий бюджет
			{y, 2 * time.Second},  // остаток общего
			{x, time.Second},      // бюджет исчерпан: минимальное окно
		} {
			if got := tc.f.deadline(); got != tc.want {
				t.Errorf("%s stop window = %v, want %v", tc.f.name, got, tc.want)
			}
		}
	})
}

func TestStopOverrun(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		ctx, stop := signalCtx(t)
		block := make(chan struct{})
		defer close(block)
		app := lifecycle.New(lifecycle.WithDrainDelay(0), lifecycle.OnStarted(stop))
		app.Add("a", &fake{name: "a", j: j})
		app.Add("b", &fake{name: "b", j: j})
		app.Add("c", &fake{name: "c", j: j, stopFn: func(context.Context) error { <-block; return nil }},
			lifecycle.StopTimeout(2*time.Second))
		begin := time.Now()
		err := app.Run(ctx)
		if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), `"c"`) {
			t.Errorf("Run() = %v", err)
		}
		if d := time.Since(begin); d != 2*time.Second {
			t.Errorf("Run() took %v, want 2s", d)
		}
		assertEvents(t, j, "start a", "start b", "start c", "stop c", "stop b", "stop a")
	})
}

func TestStopCtxNotCanceledByRunCtx(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := signalCtx(t)
		f := &fake{name: "a", j: &journal{}}
		app := lifecycle.New(lifecycle.WithDrainDelay(0), lifecycle.OnStarted(stop))
		app.Add("a", f)
		if err := app.Run(ctx); err != nil {
			t.Fatal(err)
		}
		if f.stopCtxErr != nil {
			t.Errorf("Stop ctx already canceled: %v", f.stopCtxErr)
		}
	})
}

func TestRunTwice(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := signalCtx(t)
		app := lifecycle.New(lifecycle.WithDrainDelay(0), lifecycle.OnStarted(stop))
		if err := app.Run(ctx); err != nil {
			t.Fatal(err)
		}
		if err := app.Run(ctx); !errors.Is(err, lifecycle.ErrAlreadyRun) {
			t.Errorf("second Run() = %v", err)
		}
	})
}

func TestAddPanics(t *testing.T) {
	t.Parallel()
	ran := lifecycle.New(lifecycle.WithDrainDelay(0))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_ = ran.Run(ctx)

	dup := lifecycle.New()
	dup.Add("a", lifecycle.Func(nil, nil))

	for name, fn := range map[string]func(){
		"after run": func() { ran.Add("x", lifecycle.Func(nil, nil)) },
		"duplicate": func() { dup.Add("a", lifecycle.Func(nil, nil)) },
		"nil":       func() { lifecycle.New().Add("a", nil) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			defer func() {
				if recover() == nil {
					t.Error("no panic")
				}
			}()
			fn()
		})
	}
}
