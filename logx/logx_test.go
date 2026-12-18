package logx_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/trace"

	"github.com/a1exv1/go-platform-core/buildinfo"
	"github.com/a1exv1/go-platform-core/logx"
)

var info = buildinfo.Info{Name: "svc", Version: "v1", Commit: "c", Environment: "test"}

func newJSON(t *testing.T, cfg logx.Config, opts ...logx.Option) (*slog.Logger, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	if cfg.Format == "" {
		cfg.Format = "json"
	}
	return logx.New(cfg, info, append([]logx.Option{logx.WithWriter(&buf)}, opts...)...), &buf
}

func decode(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
		t.Fatalf("decode %q: %v", buf.String(), err)
	}
	return m
}

func spanCtx(t *testing.T) (context.Context, trace.SpanContext) {
	t.Helper()
	sc := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16},
		SpanID:     trace.SpanID{1, 2, 3, 4, 5, 6, 7, 8},
		TraceFlags: trace.FlagsSampled,
	})
	return trace.ContextWithSpanContext(t.Context(), sc), sc
}

func TestBaseAttrs(t *testing.T) {
	t.Parallel()
	l, buf := newJSON(t, logx.Config{})
	l.InfoContext(t.Context(), "m")
	m := decode(t, buf)
	for k, want := range map[string]string{"service": "svc", "version": "v1", "env": "test"} {
		if m[k] != want {
			t.Errorf("%s = %v, want %s", k, m[k], want)
		}
	}
}

func TestTraceCorrelation(t *testing.T) {
	t.Parallel()
	ctx, sc := spanCtx(t)
	l, buf := newJSON(t, logx.Config{})
	l.InfoContext(ctx, "m")
	m := decode(t, buf)
	if m["trace_id"] != sc.TraceID().String() || m["span_id"] != sc.SpanID().String() {
		t.Errorf("trace_id=%v span_id=%v", m["trace_id"], m["span_id"])
	}

	buf.Reset()
	l.InfoContext(t.Context(), "m")
	m = decode(t, buf)
	if _, ok := m["trace_id"]; ok {
		t.Error("trace_id without span")
	}
}

func TestContextAttrs(t *testing.T) {
	t.Parallel()
	ctx := logx.With(logx.With(t.Context(), slog.String("a", "1")), slog.String("b", "2"))
	l, buf := newJSON(t, logx.Config{})
	l.InfoContext(ctx, "m")
	m := decode(t, buf)
	if m["a"] != "1" || m["b"] != "2" {
		t.Errorf("ctx attrs: %v", m)
	}
}

func TestWithGroupKeepsCorrelationTopLevel(t *testing.T) {
	t.Parallel()
	ctx, sc := spanCtx(t)
	ctx = logx.With(ctx, slog.String("req", "r1"))
	l, buf := newJSON(t, logx.Config{})
	l.WithGroup("g").With("k", 1).InfoContext(ctx, "m", "x", 2)
	m := decode(t, buf)
	if m["trace_id"] != sc.TraceID().String() || m["req"] != "r1" || m["service"] != "svc" {
		t.Errorf("top-level attrs missing: %v", m)
	}
	g, ok := m["g"].(map[string]any)
	if !ok || g["k"] != float64(1) || g["x"] != float64(2) {
		t.Errorf("group g = %v", m["g"])
	}
}

func TestWithAttrsBeforeGroup(t *testing.T) {
	t.Parallel()
	l, buf := newJSON(t, logx.Config{})
	l.With("a", 1).WithGroup("g").WithGroup("h").InfoContext(t.Context(), "m", "x", 2)
	m := decode(t, buf)
	g, _ := m["g"].(map[string]any)
	h, _ := g["h"].(map[string]any)
	if m["a"] != float64(1) || h["x"] != float64(2) {
		t.Errorf("record = %v", m)
	}

	buf.Reset()
	l.WithGroup("empty").InfoContext(t.Context(), "m")
	if _, ok := decode(t, buf)["empty"]; ok {
		t.Error("empty group must be dropped")
	}
}

func TestWithHandler(t *testing.T) {
	t.Parallel()
	ctx, sc := spanCtx(t)
	ctx = logx.With(ctx, slog.String("request_id", "r1"))
	var extra bytes.Buffer
	l, buf := newJSON(t, logx.Config{}, logx.WithHandler(slog.NewJSONHandler(&extra, nil)))
	l.WithGroup("g").InfoContext(ctx, "m", "k", "v")
	if decode(t, buf)["trace_id"] != sc.TraceID().String() {
		t.Error("main handler lacks trace_id")
	}
	// Мост OTel Logs сам берёт trace_id из ctx, а service — из Resource:
	// дополнительный хендлер их от logx не получает.
	got := decode(t, &extra)
	for _, k := range []string{"trace_id", "span_id", "service", "version", "env"} {
		if _, ok := got[k]; ok {
			t.Errorf("extra handler got %s: %v", k, got)
		}
	}
	if got["request_id"] != "r1" {
		t.Errorf("extra handler lacks ctx attrs: %v", got)
	}
	if g, _ := got["g"].(map[string]any); g["k"] != "v" {
		t.Errorf("extra handler lost group: %v", got)
	}
}

func TestWithReplacesSameKey(t *testing.T) {
	t.Parallel()
	l, buf := newJSON(t, logx.Config{})
	ctx := logx.With(t.Context(), slog.String("user", "a"), slog.String("tenant", "t"))
	ctx = logx.With(ctx, slog.String("user", "b"))
	l.InfoContext(ctx, "m")
	if n := strings.Count(buf.String(), `"user"`); n != 1 {
		t.Errorf("user appears %d times: %s", n, buf)
	}
	m := decode(t, buf)
	if m["user"] != "b" || m["tenant"] != "t" {
		t.Errorf("record = %v, want user=b tenant=t", m)
	}
}

func TestWithLevelVar(t *testing.T) {
	t.Parallel()
	var lv slog.LevelVar
	l, buf := newJSON(t, logx.Config{Level: slog.LevelWarn}, logx.WithLevelVar(&lv))
	if lv.Level() != slog.LevelWarn {
		t.Fatalf("LevelVar = %v, want initialized from Config.Level", lv.Level())
	}
	l.InfoContext(t.Context(), "hidden")
	if buf.Len() != 0 {
		t.Fatalf("info written at warn level: %q", buf)
	}
	lv.Set(slog.LevelDebug)
	l.DebugContext(t.Context(), "shown")
	if !strings.Contains(buf.String(), "shown") {
		t.Errorf("debug not written after LevelVar.Set: %q", buf)
	}
}

func TestUnknownFormatWarns(t *testing.T) {
	t.Parallel()
	l, buf := newJSON(t, logx.Config{Format: "yaml"})
	first := decode(t, bytes.NewBuffer(bytes.SplitN(buf.Bytes(), []byte("\n"), 2)[0]))
	if first["level"] != "WARN" || !strings.Contains(first["msg"].(string), "Format") {
		t.Errorf("first record = %v, want WARN about Format", first)
	}
	buf.Reset()
	l.InfoContext(t.Context(), "m")
	if decode(t, buf)["msg"] != "m" {
		t.Error("logger with unknown format must still write JSON")
	}
}

func TestNewEmptyFormatNoWarning(t *testing.T) {
	t.Parallel()
	buf := new(bytes.Buffer)
	l := logx.New(logx.Config{}, info, logx.WithWriter(buf))
	if buf.Len() != 0 {
		t.Fatalf("empty Format must not warn: %q", buf)
	}
	l.InfoContext(t.Context(), "m")
	if decode(t, buf)["msg"] != "m" {
		t.Error("empty Format must write JSON")
	}
}

func TestFormatText(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	l := logx.New(logx.Config{Format: "text"}, info, logx.WithWriter(&buf))
	l.InfoContext(t.Context(), "m")
	if !strings.Contains(buf.String(), "service=svc") {
		t.Errorf("text output = %q", buf.String())
	}
}

func TestLevel(t *testing.T) {
	t.Parallel()
	l, buf := newJSON(t, logx.Config{Level: slog.LevelWarn})
	l.InfoContext(t.Context(), "m")
	if buf.Len() != 0 {
		t.Errorf("info written at warn level: %q", buf.String())
	}
}

func TestConfigValidate(t *testing.T) {
	t.Parallel()
	if err := (logx.Config{Format: "yaml"}).Validate(); err == nil || !strings.Contains(err.Error(), "Format") {
		t.Errorf("Validate() = %v", err)
	}
	for _, f := range []string{"", "json", "text"} {
		if err := (logx.Config{Format: f}).Validate(); err != nil {
			t.Errorf("Validate(%s) = %v", f, err)
		}
	}
}

func TestSetDefault(t *testing.T) {
	// Меняет глобальный логгер: без t.Parallel.
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })
	l, buf := newJSON(t, logx.Config{})
	logx.SetDefault(l)
	slog.InfoContext(t.Context(), "m")
	if decode(t, buf)["service"] != "svc" {
		t.Error("default logger not set")
	}
}
