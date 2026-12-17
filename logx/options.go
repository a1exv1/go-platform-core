package logx

import (
	"io"
	"log/slog"
)

// Option настраивает New.
type Option func(*options)

type options struct {
	writer   io.Writer
	extra    []slog.Handler
	levelVar *slog.LevelVar
}

// WithWriter задаёт поток вывода вместо os.Stdout (для тестов).
func WithWriter(w io.Writer) Option {
	return func(o *options) { o.writer = w }
}

// WithHandler добавляет ещё один хендлер (например, мост OTel Logs).
// Записи уходят во все хендлеры через slog.NewMultiHandler.
//
// Дополнительный хендлер получает атрибуты из [With] и группы, но не
// service, version, env, trace_id и span_id: мост OTel Logs берёт trace_id
// и span_id из ctx, а service.name — из Resource провайдера. Уровень
// дополнительный хендлер определяет сам.
func WithHandler(h slog.Handler) Option {
	return func(o *options) { o.extra = append(o.extra, h) }
}

// WithLevelVar связывает уровень логгера с lv: New записывает в lv уровень
// из Config, а lv.Set меняет его на ходу, без перезапуска (например, из
// служебного HTTP-обработчика).
func WithLevelVar(lv *slog.LevelVar) Option {
	return func(o *options) { o.levelVar = lv }
}
