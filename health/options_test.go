package health_test

import (
	"context"
	"errors"
	"testing"

	"gitlab.com/platform-go/core/health"
)

func TestWithTimeoutNonPositivePanics(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Error("no panic")
		}
	}()
	health.WithTimeout(0)
}

func TestNilLoggerMeansDefault(t *testing.T) {
	t.Parallel()
	h := health.New(health.WithLogger(nil))
	h.AddReadiness(health.CheckFunc("db", func(context.Context) error { return errors.New("down") }))
	h.MarkStarted()
	h.Ready(t.Context()) // смена состояния пишется в лог: nil-логгер не должен паниковать
}
