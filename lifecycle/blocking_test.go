package lifecycle_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/a1exv1/go-platform-core/lifecycle"
)

var errFn = errors.New("fn failed")

func failedOf(t *testing.T, c lifecycle.Component) <-chan error {
	t.Helper()
	f, ok := c.(lifecycle.Failer)
	if !ok {
		t.Fatal("component is not a Failer")
	}
	return f.Failed()
}

func recvErr(t *testing.T, ch <-chan error) error {
	t.Helper()
	select {
	case err := <-ch:
		return err
	case <-time.After(time.Second):
		t.Fatal("no failure reported")
		return nil
	}
}

func mustStart(t *testing.T, c lifecycle.Component) {
	t.Helper()
	if err := c.Start(t.Context()); err != nil {
		t.Fatalf("Start() = %v", err)
	}
}

func stopWithin(t *testing.T, c lifecycle.Component, d time.Duration) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	return c.Stop(ctx)
}

func TestWorkerIsNotFinisher(t *testing.T) {
	t.Parallel()
	if _, ok := lifecycle.Worker(func(context.Context) error { return nil }).(lifecycle.Finisher); ok {
		t.Fatal("Worker must not be a Finisher")
	}
	if _, ok := lifecycle.Task(func(context.Context) error { return nil }).(lifecycle.Finisher); !ok {
		t.Fatal("Task must be a Finisher")
	}
}

func TestWorkerNilBeforeStop(t *testing.T) {
	t.Parallel()
	w := lifecycle.Worker(func(context.Context) error { return nil })
	mustStart(t, w)
	if err := recvErr(t, failedOf(t, w)); !errors.Is(err, lifecycle.ErrWorkerReturned) {
		t.Fatalf("failure = %v, want ErrWorkerReturned", err)
	}
	if err := stopWithin(t, w, time.Second); err != nil {
		t.Fatalf("Stop() after own return = %v, want nil", err)
	}
}

func TestWorkerErrorBeforeStop(t *testing.T) {
	t.Parallel()
	for _, want := range []error{errFn, context.Canceled} {
		w := lifecycle.Worker(func(context.Context) error { return want })
		mustStart(t, w)
		if err := recvErr(t, failedOf(t, w)); !errors.Is(err, want) {
			t.Fatalf("failure = %v, want %v", err, want)
		}
		if err := stopWithin(t, w, time.Second); err != nil {
			t.Fatalf("Stop() = %v, want nil", err)
		}
	}
}

func TestWorkerStopCanceled(t *testing.T) {
	t.Parallel()
	w := lifecycle.Worker(func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() })
	mustStart(t, w)
	if err := stopWithin(t, w, time.Second); err != nil {
		t.Fatalf("Stop() = %v", err)
	}
	select {
	case err := <-failedOf(t, w):
		t.Fatalf("failure after Stop: %v", err)
	default:
	}
}

func TestWorkerStopOtherError(t *testing.T) {
	t.Parallel()
	w := lifecycle.Worker(func(ctx context.Context) error { <-ctx.Done(); return errFn })
	mustStart(t, w)
	if err := stopWithin(t, w, time.Second); !errors.Is(err, errFn) {
		t.Fatalf("Stop() = %v, want errFn", err)
	}
}

func TestWorkerPanic(t *testing.T) {
	t.Parallel()
	w := lifecycle.Worker(func(context.Context) error { panic("boom") })
	mustStart(t, w)
	if err := recvErr(t, failedOf(t, w)); err == nil || !strings.Contains(err.Error(), "panicked") {
		t.Fatalf("failure = %v, want panic", err)
	}
}

func TestWorkerStopDeadline(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	defer close(release)
	w := lifecycle.Worker(func(context.Context) error { <-release; return nil })
	mustStart(t, w)
	begin := time.Now()
	if err := stopWithin(t, w, 50*time.Millisecond); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Stop() = %v, want DeadlineExceeded", err)
	}
	if time.Since(begin) > time.Second {
		t.Fatal("Stop() did not return by deadline")
	}
}

func TestWorkerStartTwice(t *testing.T) {
	t.Parallel()
	w := lifecycle.Worker(func(ctx context.Context) error { <-ctx.Done(); return nil })
	mustStart(t, w)
	if err := w.Start(t.Context()); err == nil {
		t.Fatal("second Start() = nil, want error")
	}
	_ = stopWithin(t, w, time.Second)
}

func TestWorkerStopWithoutStartAndTwice(t *testing.T) {
	t.Parallel()
	w := lifecycle.Worker(func(ctx context.Context) error { <-ctx.Done(); return nil })
	if err := stopWithin(t, w, time.Second); err != nil {
		t.Fatalf("Stop() without Start = %v", err)
	}
	w = lifecycle.Worker(func(ctx context.Context) error { <-ctx.Done(); return nil })
	mustStart(t, w)
	for range 2 {
		if err := stopWithin(t, w, time.Second); err != nil {
			t.Fatalf("Stop() = %v", err)
		}
	}
}

type ctxKey struct{}

func TestWorkerContext(t *testing.T) {
	t.Parallel()
	got := make(chan any, 1)
	w := lifecycle.Worker(func(ctx context.Context) error {
		got <- ctx.Value(ctxKey{})
		<-ctx.Done()
		return ctx.Err()
	})
	startCtx, cancel := context.WithCancel(context.WithValue(t.Context(), ctxKey{}, "v"))
	if err := w.Start(startCtx); err != nil {
		t.Fatal(err)
	}
	cancel()
	if v := <-got; v != "v" {
		t.Fatalf("ctx value = %v, want v", v)
	}
	select {
	case err := <-failedOf(t, w):
		t.Fatalf("Start ctx cancel stopped fn: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	if err := stopWithin(t, w, time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestTaskDone(t *testing.T) {
	t.Parallel()
	task := lifecycle.Task(func(context.Context) error { return nil })
	mustStart(t, task)
	select {
	case <-task.(lifecycle.Finisher).Finished():
	case <-time.After(time.Second):
		t.Fatal("Finished() not closed")
	}
	select {
	case err := <-failedOf(t, task):
		t.Fatalf("failure for done task: %v", err)
	default:
	}
	if err := stopWithin(t, task, time.Second); err != nil {
		t.Fatalf("Stop() = %v", err)
	}
}

func TestTaskError(t *testing.T) {
	t.Parallel()
	task := lifecycle.Task(func(context.Context) error { return errFn })
	mustStart(t, task)
	if err := recvErr(t, failedOf(t, task)); !errors.Is(err, errFn) {
		t.Fatalf("failure = %v", err)
	}
	select {
	case <-task.(lifecycle.Finisher).Finished():
		t.Fatal("Finished() closed for failed task")
	default:
	}
}

func TestAdaptersNilFnPanics(t *testing.T) {
	t.Parallel()
	for name, mk := range map[string]func(func(context.Context) error) lifecycle.Component{
		"Worker": lifecycle.Worker, "Task": lifecycle.Task,
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s(nil) did not panic", name)
				}
			}()
			mk(nil)
		}()
	}
}

func TestWorkerErrorReportedOnce(t *testing.T) {
	t.Parallel()
	app := lifecycle.New(lifecycle.WithLogger(discardLogger()), lifecycle.WithDrainDelay(0))
	app.Add("worker", lifecycle.Worker(func(context.Context) error { return errFn }))
	err := app.Run(t.Context())
	if !errors.Is(err, errFn) {
		t.Fatalf("Run() = %v, want errFn", err)
	}
	if n := strings.Count(err.Error(), errFn.Error()); n != 1 {
		t.Errorf("errFn reported %d times: %v", n, err)
	}
}
