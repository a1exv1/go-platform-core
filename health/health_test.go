package health_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/a1exv1/go-platform-core/health"
)

var errBoom = errors.New("boom")

type counter struct{ n atomic.Int32 }

func (c *counter) check(err error) func(context.Context) error {
	return func(context.Context) error {
		c.n.Add(1)
		return err
	}
}

func TestProbeStates(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		started   bool
		shutdown  bool
		checkErr  error
		optional  bool
		wantOK    bool
		wantCalls int32
		wantKey   string
		wantErr   error
	}{
		{"before start", false, false, nil, false, false, 0, "started", health.ErrNotStarted},
		{"started ok", true, false, nil, false, true, 1, "db", nil},
		{"required fails", true, false, errBoom, false, false, 1, "db", errBoom},
		{"optional fails", true, false, errBoom, true, true, 1, "db", errBoom},
		{"shutting down", true, true, nil, false, false, 0, "shutdown", health.ErrShuttingDown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var c counter
			h := health.New()
			var opts []health.CheckOption
			if tt.optional {
				opts = append(opts, health.Optional())
			}
			h.AddReadiness(health.CheckFunc("db", c.check(tt.checkErr)), opts...)
			if tt.started {
				h.MarkStarted()
			}
			if tt.shutdown {
				h.MarkShuttingDown()
			}
			r := h.Ready(t.Context())
			if r.OK != tt.wantOK {
				t.Errorf("OK = %v, want %v", r.OK, tt.wantOK)
			}
			if got := c.n.Load(); got != tt.wantCalls {
				t.Errorf("check calls = %d, want %d", got, tt.wantCalls)
			}
			res, ok := r.Checks[tt.wantKey]
			if !ok || !errors.Is(res.Err, tt.wantErr) || (tt.wantErr == nil && res.Err != nil) {
				t.Errorf("Checks[%q] = %+v (present %v), want err %v", tt.wantKey, res, ok, tt.wantErr)
			}
			if res.Optional != tt.optional {
				t.Errorf("Optional = %v, want %v", res.Optional, tt.optional)
			}
		})
	}
}

func TestLive(t *testing.T) {
	t.Parallel()
	h := health.New()
	r := h.Live(t.Context())
	if !r.OK || r.Checks == nil || len(r.Checks) != 0 {
		t.Errorf("Live() without checks = %+v", r)
	}
	h.AddLiveness(health.CheckFunc("deadlock", func(context.Context) error { return errBoom }))
	h.MarkStarted()
	h.MarkShuttingDown()
	r = h.Live(t.Context())
	if r.OK || !errors.Is(r.Checks["deadlock"].Err, errBoom) {
		t.Errorf("Live() with failing check = %+v", r)
	}
}

func TestStarted(t *testing.T) {
	t.Parallel()
	h := health.New()
	if h.Started() {
		t.Error("Started() before MarkStarted")
	}
	h.MarkStarted()
	if !h.Started() {
		t.Error("Started() after MarkStarted")
	}
}

func TestChecksRunInParallel(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		h := health.New()
		slow := func(ctx context.Context) error {
			select {
			case <-time.After(500 * time.Millisecond):
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		h.AddReadiness(health.CheckFunc("a", slow))
		h.AddReadiness(health.CheckFunc("b", slow))
		h.MarkStarted()
		start := time.Now()
		r := h.Ready(t.Context())
		if !r.OK {
			t.Errorf("Ready() = %+v", r)
		}
		if d := time.Since(start); d != 500*time.Millisecond {
			t.Errorf("Ready() took %v, want 500ms", d)
		}
	})
}

func TestCheckTimeout(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		block := make(chan struct{})
		defer close(block)
		h := health.New()
		h.AddReadiness(health.CheckFunc("stuck", func(context.Context) error {
			<-block // игнорирует ctx
			return nil
		}), health.WithTimeout(time.Second))
		h.MarkStarted()
		start := time.Now()
		r := h.Ready(t.Context())
		if d := time.Since(start); d != time.Second {
			t.Errorf("Ready() took %v, want 1s", d)
		}
		if r.OK || !errors.Is(r.Checks["stuck"].Err, context.DeadlineExceeded) {
			t.Errorf("Ready() = %+v", r)
		}
	})
}

func TestDefaultTimeout(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		h := health.New()
		h.AddReadiness(health.CheckFunc("slow", func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		}))
		h.MarkStarted()
		start := time.Now()
		h.Ready(t.Context())
		// Меньше timeoutSeconds пробы Kubernetes по умолчанию (1s).
		if d := time.Since(start); d != 800*time.Millisecond {
			t.Errorf("default timeout = %v, want 800ms", d)
		}
	})
}

func TestCheckPanic(t *testing.T) {
	t.Parallel()
	h := health.New()
	h.AddReadiness(health.CheckFunc("bad", func(context.Context) error { panic("oops") }))
	h.MarkStarted()
	r := h.Ready(t.Context())
	if r.OK || r.Checks["bad"].Err == nil || !strings.Contains(r.Checks["bad"].Err.Error(), "panic") {
		t.Errorf("Ready() = %+v", r)
	}
}

func TestDuplicateNamePanics(t *testing.T) {
	t.Parallel()
	ok := func(context.Context) error { return nil }
	h := health.New()
	h.AddReadiness(health.CheckFunc("db", ok))
	h.AddLiveness(health.CheckFunc("db", ok)) // другая проба — допустимо
	for name, add := range map[string]func(){
		"readiness": func() { h.AddReadiness(health.CheckFunc("db", ok)) },
		"liveness":  func() { h.AddLiveness(health.CheckFunc("db", ok)) },
		"nil":       func() { h.AddReadiness(nil) },
		"empty":     func() { h.AddReadiness(health.CheckFunc("", ok)) },
		"started":   func() { h.AddReadiness(health.CheckFunc("started", ok)) },
		"shutdown":  func() { h.AddLiveness(health.CheckFunc("shutdown", ok)) },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("no panic")
				}
			}()
			add()
		})
	}
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) lines() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := strings.TrimSpace(b.buf.String())
	b.buf.Reset()
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func TestLogsOnlyStateChanges(t *testing.T) {
	t.Parallel()
	var out syncBuffer
	var fail atomic.Bool
	fail.Store(true)
	h := health.New(health.WithLogger(slog.New(slog.NewJSONHandler(&out, nil))))
	h.AddReadiness(health.CheckFunc("db", func(context.Context) error {
		if fail.Load() {
			return errBoom
		}
		return nil
	}))
	h.MarkStarted()

	for range 3 {
		h.Ready(t.Context())
	}
	lines := out.lines()
	if len(lines) != 1 || !strings.Contains(lines[0], `"level":"WARN"`) || !strings.Contains(lines[0], `"check":"db"`) {
		t.Fatalf("after 3 failures logs = %v", lines)
	}

	fail.Store(false)
	h.Ready(t.Context())
	lines = out.lines()
	if len(lines) != 1 || !strings.Contains(lines[0], `"level":"INFO"`) {
		t.Fatalf("after recovery logs = %v", lines)
	}

	h.Ready(t.Context())
	if lines = out.lines(); len(lines) != 0 {
		t.Fatalf("steady state logs = %v", lines)
	}
}

func TestStuckCheckSingleFlight(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		block := make(chan struct{})
		defer close(block)
		var calls atomic.Int32
		h := health.New()
		h.AddReadiness(health.CheckFunc("stuck", func(context.Context) error {
			calls.Add(1)
			<-block // игнорирует ctx и не возвращается
			return nil
		}), health.WithTimeout(time.Second))
		h.MarkStarted()
		h.Ready(t.Context())
		start := time.Now()
		r := h.Ready(t.Context())
		if d := time.Since(start); d != 0 {
			t.Errorf("second probe waited %v, want immediate result of the timed-out run", d)
		}
		if n := calls.Load(); n != 1 {
			t.Errorf("check started %d times while previous run still in progress, want 1", n)
		}
		if err := r.Checks["stuck"].Err; !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Err = %v, want deadline exceeded", err)
		}
	})
}

func TestConcurrentProbesShareRun(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		h := health.New()
		h.AddReadiness(health.CheckFunc("db", func(context.Context) error {
			calls.Add(1)
			<-time.After(100 * time.Millisecond) // медленная, но здоровая
			return nil
		}))
		h.MarkStarted()
		var wg sync.WaitGroup
		reports := make([]health.Report, 3)
		for i := range reports {
			wg.Go(func() { reports[i] = h.Ready(t.Context()) })
		}
		wg.Wait()
		for i, r := range reports {
			if !r.OK {
				t.Errorf("probe %d: %+v, want OK", i, r.Checks)
			}
		}
		if n := calls.Load(); n != 1 {
			t.Errorf("check ran %d times for concurrent probes, want 1", n)
		}
	})
}

func TestSharedRunSurvivesCallerCancel(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		h := health.New()
		h.AddReadiness(health.CheckFunc("db", func(ctx context.Context) error {
			select {
			case <-time.After(100 * time.Millisecond):
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}))
		h.MarkStarted()
		first, cancel := context.WithCancel(t.Context())
		go h.Ready(first) // запускает проверку и уходит: клиент отключился
		<-time.After(10 * time.Millisecond)
		cancel()
		if r := h.Ready(t.Context()); !r.OK {
			t.Errorf("second probe = %+v: shared run cancelled by first caller", r.Checks)
		}
	})
}
