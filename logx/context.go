package logx

import (
	"context"
	"log/slog"
	"slices"
)

type ctxKey struct{}

// With возвращает ctx, к которому добавлены атрибуты. Они попадают в каждую
// запись, сделанную *Context-методом логгера из [New] с этим ctx.
// Атрибут с уже существующим ключом заменяет прежний, а не дублирует его.
func With(ctx context.Context, attrs ...slog.Attr) context.Context {
	if len(attrs) == 0 {
		return ctx
	}
	prev := attrsFrom(ctx)
	merged := make([]slog.Attr, 0, len(prev)+len(attrs))
	for _, a := range slices.Concat(prev, attrs) {
		if i := slices.IndexFunc(merged, func(m slog.Attr) bool { return m.Key == a.Key }); i >= 0 {
			merged = slices.Delete(merged, i, i+1)
		}
		merged = append(merged, a)
	}
	return context.WithValue(ctx, ctxKey{}, merged)
}

func attrsFrom(ctx context.Context) []slog.Attr {
	attrs, _ := ctx.Value(ctxKey{}).([]slog.Attr)
	return attrs
}
