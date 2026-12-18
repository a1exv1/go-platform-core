package lifecycle_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/a1exv1/go-platform-core/lifecycle"
)

var errBoom = errors.New("boom")

type closerFunc func() error

func (f closerFunc) Close() error { return f() }

func TestFuncNil(t *testing.T) {
	t.Parallel()
	c := lifecycle.Func(nil, nil)
	if err := c.Start(t.Context()); err != nil {
		t.Errorf("Start() = %v", err)
	}
	if err := c.Stop(t.Context()); err != nil {
		t.Errorf("Stop() = %v", err)
	}
}

func TestFuncErrors(t *testing.T) {
	t.Parallel()
	fail := func(context.Context) error { return errBoom }
	c := lifecycle.Func(fail, fail)
	if err := c.Start(t.Context()); !errors.Is(err, errBoom) {
		t.Errorf("Start() = %v", err)
	}
	if err := c.Stop(t.Context()); !errors.Is(err, errBoom) {
		t.Errorf("Stop() = %v", err)
	}
}

func TestCloserAdapters(t *testing.T) {
	t.Parallel()
	adapters := map[string]func(fn func() error) lifecycle.Component{
		"Closer":    func(fn func() error) lifecycle.Component { return lifecycle.Closer(closerFunc(fn)) },
		"CloseFunc": lifecycle.CloseFunc,
	}
	for name, adapt := range adapters {
		t.Run(name+"/fast", func(t *testing.T) {
			t.Parallel()
			c := adapt(func() error { return errBoom })
			if err := c.Start(t.Context()); err != nil {
				t.Errorf("Start() = %v", err)
			}
			if err := c.Stop(t.Context()); !errors.Is(err, errBoom) {
				t.Errorf("Stop() = %v", err)
			}
		})
		t.Run(name+"/blocking", func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				block := make(chan struct{})
				defer close(block)
				c := adapt(func() error { <-block; return nil })
				ctx, cancel := context.WithTimeout(t.Context(), time.Second)
				defer cancel()
				start := time.Now()
				err := c.Stop(ctx)
				if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) != time.Second {
					t.Errorf("Stop() = %v after %v", err, time.Since(start))
				}
			})
		})
	}
}
