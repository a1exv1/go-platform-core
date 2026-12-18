package logx

import (
	"log/slog"
	"os"

	"github.com/a1exv1/go-platform-core/buildinfo"
)

const (
	formatJSON = "json"
	formatText = "text"
)

// New создаёт логгер. Пустой Format — json. Неизвестный Format тоже
// трактуется как json, и первой записью логгер предупреждает об этом;
// проверяйте конфиг через [Config.Validate] при загрузке (config.Load и
// config.Validate делают это сами).
func New(cfg Config, info buildinfo.Info, opts ...Option) *slog.Logger {
	o := options{writer: os.Stdout}
	for _, opt := range opts {
		opt(&o)
	}

	var level slog.Leveler = cfg.Level
	if o.levelVar != nil {
		o.levelVar.Set(cfg.Level)
		level = o.levelVar
	}
	hopts := &slog.HandlerOptions{Level: level, AddSource: cfg.Source}
	var base slog.Handler
	if cfg.Format == formatText {
		base = slog.NewTextHandler(o.writer, hopts)
	} else {
		base = slog.NewJSONHandler(o.writer, hopts)
	}
	base = base.WithAttrs([]slog.Attr{
		slog.String("service", info.Name),
		slog.String("version", info.Version),
		slog.String("env", info.Environment),
	})

	var h slog.Handler = &handler{base: base, trace: true}
	if len(o.extra) > 0 {
		hs := []slog.Handler{h}
		for _, e := range o.extra {
			hs = append(hs, &handler{base: e})
		}
		h = slog.NewMultiHandler(hs...)
	}
	l := slog.New(h)
	if cfg.Validate() != nil {
		l.Warn("logx: unknown Format, writing json", slog.String("format", cfg.Format))
	}
	return l
}

// SetDefault делает l глобальным логгером slog. Вызывается только из main.
func SetDefault(l *slog.Logger) {
	slog.SetDefault(l)
}
