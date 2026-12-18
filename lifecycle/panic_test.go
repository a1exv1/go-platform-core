package lifecycle_test

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/a1exv1/go-platform-core/lifecycle"
)

func TestPanicInStopDoesNotSkipOthers(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		ctx, stop := signalCtx(t)
		app := lifecycle.New(lifecycle.WithDrainDelay(0), lifecycle.OnStarted(stop))
		app.Add("a", &fake{name: "a", j: j})
		app.Add("b", &fake{name: "b", j: j, stopFn: func(context.Context) error { panic("bug in Stop") }})
		err := app.Run(ctx)
		if err == nil || !strings.Contains(err.Error(), `stop "b": panicked: bug in Stop`) {
			t.Fatalf("Run() = %v", err)
		}
		if !strings.Contains(err.Error(), "goroutine") {
			t.Errorf("panic error must carry a stack trace: %v", err)
		}
		assertEvents(t, j, "start a", "start b", "stop b", "stop a")
	})
}

func TestPanicInStartRollsBack(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		app := lifecycle.New()
		app.Add("a", &fake{name: "a", j: j})
		app.Add("b", &fake{name: "b", j: j, startFn: func(context.Context) error { panic("bug in Start") }})
		err := app.Run(t.Context())
		if err == nil || !strings.Contains(err.Error(), `start "b": panicked: bug in Start`) {
			t.Fatalf("Run() = %v", err)
		}
		assertEvents(t, j, "start a", "start b", "stop a")
	})
}

func TestCloseFuncPanic(t *testing.T) {
	t.Parallel()
	c := lifecycle.CloseFunc(func() error { panic("bug in Close") })
	err := c.Stop(t.Context())
	if err == nil || !strings.Contains(err.Error(), "panicked: bug in Close") {
		t.Fatalf("Stop() = %v", err)
	}
}

func TestPanicInOnStartedRollsBack(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		app := lifecycle.New(
			lifecycle.OnStarted(func() { j.add("hook 1") }),
			lifecycle.OnStarted(func() { panic("bug in hook") }),
			lifecycle.OnStarted(func() { j.add("hook 3") }),
			lifecycle.OnShutdown(func() { j.add("shutdown") }),
		)
		app.Add("a", &fake{name: "a", j: j})
		err := app.Run(t.Context())
		if err == nil || !strings.Contains(err.Error(), "OnStarted hook: panicked: bug in hook") {
			t.Fatalf("Run() = %v", err)
		}
		assertEvents(t, j, "start a", "hook 1", "stop a")
	})
}

func TestPanicInOnShutdownContinues(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		ctx, stop := signalCtx(t)
		app := lifecycle.New(
			lifecycle.WithDrainDelay(0),
			lifecycle.OnStarted(stop),
			lifecycle.OnShutdown(func() { panic("bug in hook") }),
			lifecycle.OnShutdown(func() { j.add("shutdown 2") }),
		)
		app.Add("a", &fake{name: "a", j: j})
		err := app.Run(ctx)
		if err == nil || !strings.Contains(err.Error(), "OnShutdown hook: panicked: bug in hook") {
			t.Fatalf("Run() = %v", err)
		}
		assertEvents(t, j, "start a", "shutdown 2", "stop a")
	})
}
