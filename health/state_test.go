package health_test

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/a1exv1/go-platform-core/health"
)

// Дедлайн конкретного вызывающего не должен менять состояние проверки:
// иначе короткий таймаут grpchealth или мониторинга даёт ложные
// «check failed»/«check recovered» в логе.
func TestCallerDeadlineDoesNotChangeState(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var out syncBuffer
		h := health.New(health.WithLogger(slog.New(slog.NewJSONHandler(&out, nil))))
		h.AddReadiness(health.CheckFunc("slow", func(context.Context) error {
			<-time.After(50 * time.Millisecond)
			return nil
		}))
		h.MarkStarted()

		short, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
		defer cancel()
		if r := h.Ready(short); !errors.Is(r.Checks["slow"].Err, context.DeadlineExceeded) {
			t.Fatalf("short caller: %+v", r)
		}
		if r := h.Ready(t.Context()); !r.OK {
			t.Fatalf("normal caller: %+v", r)
		}
		synctest.Wait()
		if lines := out.lines(); len(lines) != 0 {
			t.Errorf("check never failed, but logs = %q", lines)
		}
	})
}

// Настоящий отказ проверки по-прежнему логируется один раз на смену состояния.
func TestRealFailureLoggedOncePerRun(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var out syncBuffer
		h := health.New(health.WithLogger(slog.New(slog.NewJSONHandler(&out, nil))))
		h.AddReadiness(health.CheckFunc("db", func(context.Context) error { return errBoom }))
		h.MarkStarted()
		h.Ready(t.Context())
		h.Ready(t.Context())
		synctest.Wait()
		if lines := out.lines(); len(lines) != 1 {
			t.Errorf("logs = %q, want one failure record", lines)
		}
	})
}

// Последовательная проба после завершённого запуска начинает новый запуск,
// а не получает результат предыдущего: иначе восстановление проверки видно
// с опозданием на одну пробу, и «check recovered» не пишется вовремя.
func TestSequentialProbesStartNewRun(t *testing.T) {
	t.Parallel()
	var calls atomic.Int64
	h := health.New(health.WithLogger(slog.New(slog.DiscardHandler)))
	h.AddReadiness(health.CheckFunc("db", func(context.Context) error {
		calls.Add(1)
		return nil
	}))
	h.MarkStarted()
	for i := range 20000 {
		before := calls.Load()
		h.Ready(t.Context())
		if got := calls.Load() - before; got != 1 {
			t.Fatalf("проба %d: запусков проверки %d, ожидался 1 (результат прошлого запуска)", i, got)
		}
	}
}
