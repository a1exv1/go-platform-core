package logx

import (
	"context"
	"log/slog"
	"slices"

	"go.opentelemetry.io/otel/trace"
)

// handler добавляет атрибуты корреляции на верхний уровень записи.
//
// Пока у логгера нет групп, WithAttrs передаётся в base: встроенные хендлеры
// slog сериализуют такие атрибуты один раз. После первой WithGroup вызовы
// копятся в ops: иначе атрибуты из ctx, добавленные в Handle, оказались бы
// внутри группы. В Handle структура групп собирается заново вокруг
// атрибутов записи.
type handler struct {
	base  slog.Handler
	ops   []op // начинается с группы; пуст, пока групп нет
	trace bool // добавлять trace_id и span_id
}

// op — либо открытие группы (group != ""), либо набор атрибутов.
type op struct {
	group string
	attrs []slog.Attr
}

func (h *handler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.base.Enabled(ctx, level)
}

func (h *handler) Handle(ctx context.Context, r slog.Record) error {
	ctxAttrs := attrsFrom(ctx)
	var sc trace.SpanContext
	if h.trace {
		sc = trace.SpanContextFromContext(ctx)
	}
	if len(h.ops) == 0 && len(ctxAttrs) == 0 && !sc.IsValid() {
		return h.base.Handle(ctx, r) //nolint:wrapcheck // хендлер — прозрачная обёртка
	}

	nr := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
	nr.AddAttrs(ctxAttrs...)
	if sc.IsValid() {
		nr.AddAttrs(
			slog.String("trace_id", sc.TraceID().String()),
			slog.String("span_id", sc.SpanID().String()),
		)
	}

	cur := make([]slog.Attr, 0, r.NumAttrs())
	r.Attrs(func(a slog.Attr) bool {
		cur = append(cur, a)
		return true
	})
	for _, o := range slices.Backward(h.ops) {
		if o.group == "" {
			cur = append(slices.Clone(o.attrs), cur...)
			continue
		}
		if len(cur) > 0 {
			cur = []slog.Attr{slog.GroupAttrs(o.group, cur...)}
		}
	}
	nr.AddAttrs(cur...)
	return h.base.Handle(ctx, nr) //nolint:wrapcheck // хендлер — прозрачная обёртка
}

func (h *handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	if len(h.ops) == 0 {
		return &handler{base: h.base.WithAttrs(attrs), trace: h.trace}
	}
	return &handler{base: h.base, ops: append(slices.Clip(h.ops), op{attrs: attrs}), trace: h.trace}
}

func (h *handler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	return &handler{base: h.base, ops: append(slices.Clip(h.ops), op{group: name}), trace: h.trace}
}
