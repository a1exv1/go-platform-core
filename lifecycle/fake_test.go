package lifecycle_test

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/a1exv1/go-platform-core/lifecycle"
)

// journal — общий журнал событий компонентов и хуков.
type journal struct {
	mu     sync.Mutex
	events []string
}

func (j *journal) add(e string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.events = append(j.events, e)
}

func (j *journal) get() []string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return slices.Clone(j.events)
}

// fake — настраиваемый компонент.
type fake struct {
	name     string
	j        *journal
	startErr error
	stopErr  error
	// startFn и stopFn, если заданы, выполняются вместо стандартного поведения.
	startFn func(ctx context.Context) error
	stopFn  func(ctx context.Context) error

	mu           sync.Mutex
	stopDeadline time.Duration // дедлайн ctx Stop относительно момента вызова
	stopCtxErr   error         // ctx.Err() в момент вызова Stop
}

func (f *fake) Start(ctx context.Context) error {
	f.j.add("start " + f.name)
	if f.startFn != nil {
		return f.startFn(ctx)
	}
	return f.startErr
}

func (f *fake) Stop(ctx context.Context) error {
	f.j.add("stop " + f.name)
	f.mu.Lock()
	if dl, ok := ctx.Deadline(); ok {
		f.stopDeadline = time.Until(dl)
	}
	f.stopCtxErr = ctx.Err()
	f.mu.Unlock()
	if f.stopFn != nil {
		return f.stopFn(ctx)
	}
	return f.stopErr
}

func (f *fake) deadline() time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stopDeadline
}

// failing — fake с каналом Failed.
type failing struct {
	*fake
	ch chan error
}

func (f *failing) Failed() <-chan error { return f.ch }

func newFailing(name string, j *journal) *failing {
	return &failing{fake: &fake{name: name, j: j}, ch: make(chan error, 1)}
}

// signalCtx — ctx, отмена которого имитирует SIGTERM.
func signalCtx(t *testing.T) (context.Context, func()) {
	t.Helper()
	ctx, cancel := context.WithCancelCause(t.Context())
	return ctx, func() { cancel(&lifecycle.SignalError{Signal: syscall.SIGTERM}) }
}

func discardLogger() *slog.Logger { return slog.New(slog.DiscardHandler) }

// finishing — fake с каналом Finished.
type finishing struct {
	*fake
	done chan struct{}
}

func (f *finishing) Finished() <-chan struct{} { return f.done }

func newFinishing(name string, j *journal) *finishing {
	return &finishing{fake: &fake{name: name, j: j}, done: make(chan struct{})}
}

// failFinishing — fake и с Failed, и с Finished.
type failFinishing struct {
	*finishing
	ch chan error
}

func (f *failFinishing) Failed() <-chan error { return f.ch }
