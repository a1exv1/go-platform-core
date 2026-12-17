package lifecycle

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
)

// SignalError — причина отмены ctx из [NotifyContext].
type SignalError struct {
	Signal os.Signal
}

func (e *SignalError) Error() string {
	return "lifecycle: received signal " + e.Signal.String()
}

// NotifyContext возвращает ctx, который отменяется по первому SIGINT или
// SIGTERM; context.Cause(ctx) тогда — *[SignalError]. Второй сигнал
// немедленно завершает процесс с кодом 128+номер сигнала (130 для SIGINT,
// 143 для SIGTERM, как у shell) и записью в slog.Default(): так двойной
// Ctrl+C прерывает затянувшуюся остановку.
//
// Вызывается только из main. CancelFunc снимает подписку на сигналы.
func NotifyContext(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancelCause(parent)
	ch := make(chan os.Signal, 2)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	done := make(chan struct{})
	logCtx := context.WithoutCancel(parent)
	go func() {
		received := 0
		for {
			select {
			case sig := <-ch:
				received++
				if received == 1 {
					cancel(&SignalError{Signal: sig})
					continue
				}
				slog.Default().LogAttrs(logCtx, slog.LevelError,
					"lifecycle: second signal, exiting immediately", slog.String("signal", sig.String()))
				os.Exit(exitCode(sig))
			case <-done:
				return
			}
		}
	}()
	var once sync.Once
	return ctx, func() {
		once.Do(func() {
			signal.Stop(ch)
			close(done)
			cancel(context.Canceled)
		})
	}
}

// exitCode — код выхода процесса, прерванного сигналом: 128+номер.
func exitCode(sig os.Signal) int {
	if s, ok := sig.(syscall.Signal); ok {
		return 128 + int(s)
	}
	return 1
}
