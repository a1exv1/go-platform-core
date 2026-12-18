package lifecycle_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/a1exv1/go-platform-core/lifecycle"
)

func TestStartedEventAfterAllComponents(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		ctx, stop := signalCtx(t)
		app := lifecycle.New(
			lifecycle.WithLogger(slog.New(journalHandler{j})),
			lifecycle.WithDrainDelay(0),
			lifecycle.OnStarted(func() { j.add("hook"); stop() }),
		)
		app.Add("a", &fake{name: "a", j: j})
		app.Add("b", &fake{name: "b", j: j})
		if err := app.Run(ctx); err != nil {
			t.Fatal(err)
		}
		ev := j.get()
		started, startB, hook := eventIndex(ev, "log lifecycle: started"), eventIndex(ev, "start b"), eventIndex(ev, "hook")
		if started < 0 || started < startB || started > hook {
			t.Errorf("want started event after last component and before OnStarted: %q", ev)
		}
	})
}

func TestStartedEventAttrs(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var buf bytes.Buffer
		ctx, stop := signalCtx(t)
		app := lifecycle.New(
			lifecycle.WithLogger(slog.New(slog.NewJSONHandler(&buf, nil))),
			lifecycle.WithDrainDelay(0),
			lifecycle.OnStarted(stop),
		)
		app.Add("a", &fake{name: "a", j: &journal{}, startFn: func(context.Context) error {
			<-time.After(2 * time.Second)
			return nil
		}})
		app.Add("b", &fake{name: "b", j: &journal{}})
		if err := app.Run(ctx); err != nil {
			t.Fatal(err)
		}
		var line string
		for l := range strings.Lines(buf.String()) {
			if strings.Contains(l, `"msg":"lifecycle: started"`) {
				line = l
			}
		}
		if !strings.Contains(line, `"components":2`) || !strings.Contains(line, `"duration":2000000000`) {
			t.Errorf("started event = %q", line)
		}
	})
}

func TestNoStartedEventOnFailedStart(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		app := lifecycle.New(lifecycle.WithLogger(slog.New(journalHandler{j})))
		app.Add("a", &fake{name: "a", j: j})
		app.Add("b", &fake{name: "b", j: j, startErr: errors.New("boom")})
		if err := app.Run(t.Context()); err == nil {
			t.Fatal("Run() = nil, want start error")
		}
		if eventIndex(j.get(), "log lifecycle: started") >= 0 {
			t.Errorf("started event must not be logged on failed start: %q", j.get())
		}
	})
}
