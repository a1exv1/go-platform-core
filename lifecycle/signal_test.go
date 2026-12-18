package lifecycle_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"

	"github.com/a1exv1/go-platform-core/lifecycle"
)

const helperEnv = "LIFECYCLE_SIGNAL_HELPER"

// Сигналы процессу глобальны: тесты этого файла без t.Parallel.

func TestNotifyContextFirstSignal(t *testing.T) {
	ctx, stop := lifecycle.NotifyContext(t.Context())
	defer stop()
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	<-ctx.Done()
	var se *lifecycle.SignalError
	if !errors.As(context.Cause(ctx), &se) || se.Signal != syscall.SIGTERM {
		t.Fatalf("Cause = %v", context.Cause(ctx))
	}
	if !strings.Contains(se.Error(), "terminated") {
		t.Errorf("Error() = %q", se.Error())
	}
}

func runHelper(t *testing.T, mode string) (*exec.ExitError, string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestSignalHelper$")
	cmd.Env = append(os.Environ(), helperEnv+"="+mode)
	out, err := cmd.CombinedOutput()
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("helper %s: err = %v, output:\n%s", mode, err, out)
	}
	return ee, string(out)
}

func TestNotifyContextSecondSignalExits(t *testing.T) {
	ee, out := runHelper(t, "second")
	// 128 + SIGINT(2): как у процесса, убитого сигналом в shell.
	if ee.ExitCode() != 130 || !strings.Contains(out, "second signal") {
		t.Fatalf("exit %d, output:\n%s", ee.ExitCode(), out)
	}
}

func TestNotifyContextStop(t *testing.T) {
	ee, out := runHelper(t, "stopped")
	ws, ok := ee.Sys().(syscall.WaitStatus)
	if !ok || !ws.Signaled() || ws.Signal() != syscall.SIGTERM {
		t.Fatalf("want death by SIGTERM, got %v, output:\n%s", ee, out)
	}
}

// TestSignalHelper выполняется только в подпроцессе.
func TestSignalHelper(t *testing.T) {
	mode := os.Getenv(helperEnv)
	if mode == "" {
		t.Skip("helper for subprocess tests")
	}
	ctx, stop := lifecycle.NotifyContext(t.Context())
	switch mode {
	case "second":
		_ = syscall.Kill(os.Getpid(), syscall.SIGINT)
		<-ctx.Done()
		_ = syscall.Kill(os.Getpid(), syscall.SIGINT)
		select {} // процесс должен завершиться по второму сигналу
	case "stopped":
		stop()
		_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
		select {} // обработка по умолчанию убивает процесс
	}
}
