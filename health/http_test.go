package health_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/a1exv1/go-platform-core/health"
)

func get(t *testing.T, h http.Handler, target string) (int, string, http.Header) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	body, _ := io.ReadAll(rec.Body)
	return rec.Code, string(body), rec.Header()
}

func TestReadyHandler(t *testing.T) {
	t.Parallel()
	h := health.New()
	h.AddReadiness(health.CheckFunc("a", func(context.Context) error { return nil }))
	h.AddReadiness(health.CheckFunc("c", func(context.Context) error { return errors.New("x") }), health.Optional())

	code, body, _ := get(t, h.ReadyHandler(), "/readyz")
	if code != http.StatusServiceUnavailable || body != "fail\n" {
		t.Errorf("before start: %d %q", code, body)
	}

	h.MarkStarted()
	code, body, hdr := get(t, h.ReadyHandler(), "/readyz")
	if code != http.StatusOK || body != "ok\n" || hdr.Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Errorf("started: %d %q %q", code, body, hdr.Get("Content-Type"))
	}

	code, body, _ = get(t, h.ReadyHandler(), "/readyz?verbose")
	want := "[+]a ok\n[-]c failed (optional): x\nreadyz check passed\n"
	if code != http.StatusOK || body != want {
		t.Errorf("verbose: %d %q, want %q", code, body, want)
	}

	h.AddReadiness(health.CheckFunc("b", func(context.Context) error { return errors.New("boom") }))
	code, body, _ = get(t, h.ReadyHandler(), "/readyz?verbose")
	want = "[+]a ok\n[-]b failed: boom\n[-]c failed (optional): x\nreadyz check failed\n"
	if code != http.StatusServiceUnavailable || body != want {
		t.Errorf("verbose failing: %d %q, want %q", code, body, want)
	}

	_, body, _ = get(t, h.ReadyHandler(), "/readyz")
	if body != "fail\n" {
		t.Errorf("non-verbose must hide errors: %q", body)
	}
}

func TestStartupHandler(t *testing.T) {
	t.Parallel()
	h := health.New()
	if code, _, _ := get(t, h.StartupHandler(), "/startupz"); code != http.StatusServiceUnavailable {
		t.Errorf("before start: %d", code)
	}
	h.MarkStarted()
	if code, body, _ := get(t, h.StartupHandler(), "/startupz"); code != http.StatusOK || body != "ok\n" {
		t.Errorf("after start: %d %q", code, body)
	}
}

func TestLiveHandler(t *testing.T) {
	t.Parallel()
	h := health.New()
	if code, body, _ := get(t, h.LiveHandler(), "/livez?verbose"); code != http.StatusOK || body != "livez check passed\n" {
		t.Errorf("livez: %d %q", code, body)
	}
}

func TestVerboseMultilineError(t *testing.T) {
	t.Parallel()
	h := health.New()
	h.AddReadiness(health.CheckFunc("db", func(context.Context) error {
		return errors.Join(errors.New("primary down"), errors.New("[+]replica ok"))
	}))
	h.MarkStarted()
	_, body, _ := get(t, h.ReadyHandler(), "/readyz?verbose")
	want := "[-]db failed: primary down; [+]replica ok\nreadyz check failed\n"
	if body != want {
		t.Errorf("verbose = %q, want %q", body, want)
	}
}
