package lifecycle_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/a1exv1/go-platform-core/lifecycle"
)

func TestInvalidOptionsPanic(t *testing.T) {
	t.Parallel()
	for name, fn := range map[string]func(){
		"start timeout 0":     func() { lifecycle.WithStartTimeout(0) },
		"shutdown timeout -1": func() { lifecycle.WithShutdownTimeout(-time.Second) },
		"drain delay -1":      func() { lifecycle.WithDrainDelay(-time.Second) },
		"stop timeout 0":      func() { lifecycle.StopTimeout(0) },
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

func TestNilLoggerMeansDefault(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := signalCtx(t)
		app := lifecycle.New(lifecycle.WithLogger(nil), lifecycle.WithDrainDelay(0), lifecycle.OnStarted(stop))
		app.Add("a", lifecycle.Func(nil, nil))
		if err := app.Run(ctx); err != nil {
			t.Fatal(err)
		}
	})
}
