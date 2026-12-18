package lifecycle_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/a1exv1/go-platform-core/lifecycle"
)

// journalHandler пишет сообщения логов в журнал, чтобы проверять порядок.
type journalHandler struct{ j *journal }

func (h journalHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h journalHandler) Handle(_ context.Context, r slog.Record) error {
	h.j.add("log " + r.Message)
	return nil
}
func (h journalHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h journalHandler) WithGroup(string) slog.Handler      { return h }

func eventIndex(events []string, e string) int {
	for i, ev := range events {
		if ev == e {
			return i
		}
	}
	return -1
}

func TestFailureDuringDrainLoggedBeforeStop(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		ctx, stop := signalCtx(t)
		a := newFailing("a", j)
		app := lifecycle.New(
			lifecycle.WithLogger(slog.New(journalHandler{j})),
			lifecycle.OnStarted(stop),
			lifecycle.OnShutdown(func() {
				go func() {
					<-time.After(time.Second)
					a.ch <- errBoom
				}()
			}),
		)
		app.Add("a", a)
		if err := app.Run(ctx); !errors.Is(err, errBoom) {
			t.Fatalf("Run() = %v", err)
		}
		ev := j.get()
		failed, stopA := eventIndex(ev, "log lifecycle: component failed"), eventIndex(ev, "stop a")
		if failed < 0 || failed > stopA {
			t.Errorf("failure during drain must be handled before Stop: %q", ev)
		}
	})
}

func TestFailureDuringStop(t *testing.T) {
	t.Parallel()
	for range 20 {
		synctest.Test(t, func(t *testing.T) {
			j := &journal{}
			ctx, stop := signalCtx(t)
			a := newFailing("a", j)
			app := lifecycle.New(lifecycle.WithDrainDelay(0), lifecycle.OnStarted(stop))
			app.Add("a", a)
			app.Add("b", &fake{name: "b", j: j, stopFn: func(context.Context) error {
				a.ch <- errBoom
				return nil
			}})
			if err := app.Run(ctx); !errors.Is(err, errBoom) {
				t.Fatalf("Run() = %v, want failure of a", err)
			}
		})
	}
}

func TestStopWindowFloorWhenBudgetNearlyExhausted(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		ctx, stop := signalCtx(t)
		app := lifecycle.New(lifecycle.WithDrainDelay(0), lifecycle.OnStarted(stop),
			lifecycle.WithShutdownTimeout(5*time.Second))
		x := &fake{name: "x", j: j}
		y := &fake{name: "y", j: j, stopFn: func(context.Context) error {
			<-time.After(4800 * time.Millisecond)
			return nil
		}}
		app.Add("x", x)
		app.Add("y", y)
		_ = app.Run(ctx)
		// Остаток 200ms меньше минимального окна: компонент получает 1s, как и
		// компоненты после исчерпания бюджета (без скачка 200ms → 1s).
		if got := x.deadline(); got != time.Second {
			t.Errorf("x stop window = %v, want minimum window 1s", got)
		}
	})
}

func TestStartTimeoutNamesSlowComponent(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		app := lifecycle.New(lifecycle.WithStartTimeout(time.Second))
		app.Add("a", &fake{name: "a", j: j})
		app.Add("b", &fake{name: "b", j: j, startFn: func(context.Context) error {
			<-time.After(2 * time.Second) // игнорирует ctx и возвращает nil
			return nil
		}})
		err := app.Run(t.Context())
		if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), `"b"`) {
			t.Fatalf("Run() = %v, want start timeout naming b", err)
		}
		assertEvents(t, j, "start a", "start b", "stop b", "stop a")
	})
}

// Без synctest: настоящий планировщик, гонка между наблюдателем и концом Run.
func TestFailureDuringStopRealScheduler(t *testing.T) {
	t.Parallel()
	for range 500 {
		j := &journal{}
		ctx, stop := signalCtx(t)
		a := newFailing("a", j)
		app := lifecycle.New(lifecycle.WithDrainDelay(0), lifecycle.OnStarted(stop),
			lifecycle.WithLogger(slog.New(slog.DiscardHandler)))
		app.Add("a", a)
		app.Add("b", &fake{name: "b", j: j, stopFn: func(context.Context) error {
			a.ch <- errBoom
			return nil
		}})
		if err := app.Run(ctx); !errors.Is(err, errBoom) {
			t.Fatalf("Run() = %v, want failure of a", err)
		}
	}
}
