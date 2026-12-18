//go:build !race

package logx_test

import (
	"io"
	"testing"

	"github.com/a1exv1/go-platform-core/logx"
)

// Без групп и без корреляции в ctx обёртка не должна стоить аллокаций:
// атрибуты из logger.With уходят в базовый хендлер и сериализуются один раз.
func TestNoAllocsWithoutGroupsAndCorrelation(t *testing.T) {
	l := logx.New(logx.Config{Format: "json"}, info, logx.WithWriter(io.Discard)).With("component", "orders")
	ctx := t.Context()
	if n := testing.AllocsPerRun(100, func() { l.InfoContext(ctx, "m", "status", 200) }); n != 0 {
		t.Errorf("allocs per record = %v, want 0", n)
	}
}

func BenchmarkLogxWithGroup(b *testing.B) {
	l := logx.New(logx.Config{Format: "json"}, info, logx.WithWriter(io.Discard)).
		With("component", "orders").WithGroup("http")
	ctx := b.Context()
	b.ReportAllocs()
	for b.Loop() {
		l.InfoContext(ctx, "handled", "status", 200, "path", "/x")
	}
}

func BenchmarkLogxNoGroup(b *testing.B) {
	l := logx.New(logx.Config{Format: "json"}, info, logx.WithWriter(io.Discard)).With("component", "orders")
	ctx := b.Context()
	b.ReportAllocs()
	for b.Loop() {
		l.InfoContext(ctx, "handled", "status", 200, "path", "/x")
	}
}
