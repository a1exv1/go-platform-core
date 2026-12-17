package otelx

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// errorRepeatInterval — как часто повторять в логе одну и ту же ошибку OTel.
// Пока коллектор недоступен, SDK сообщает об ошибке на каждой отправке
// (трейсы — раз в 5s), и без ограничения лог заполнился бы одной строкой.
const errorRepeatInterval = time.Minute

// errorLogger — обработчик ошибок OTel: пишет ошибку в slog, а её повторы
// с тем же текстом — не чаще errorRepeatInterval, с числом пропущенных.
type errorLogger struct {
	ctx context.Context
	log *slog.Logger

	mu   sync.Mutex
	seen map[string]*errorState
}

type errorState struct {
	last       time.Time
	suppressed int
}

func newErrorLogger(ctx context.Context, log *slog.Logger) *errorLogger {
	return &errorLogger{ctx: ctx, log: log, seen: map[string]*errorState{}}
}

// Handle реализует otel.ErrorHandler.
func (l *errorLogger) Handle(err error) {
	msg := err.Error()
	now := time.Now()
	l.mu.Lock()
	// Забываем давние ошибки: map не растёт от ошибок с меняющимся текстом.
	for k, s := range l.seen {
		if now.Sub(s.last) >= errorRepeatInterval && s.suppressed == 0 {
			delete(l.seen, k)
		}
	}
	s, ok := l.seen[msg]
	if ok && now.Sub(s.last) < errorRepeatInterval {
		s.suppressed++
		l.mu.Unlock()
		return
	}
	suppressed := 0
	if ok {
		suppressed = s.suppressed
	}
	l.seen[msg] = &errorState{last: now}
	l.mu.Unlock()

	attrs := []slog.Attr{slog.Any("err", err)}
	if suppressed > 0 {
		attrs = append(attrs, slog.Int("suppressed", suppressed))
	}
	l.log.LogAttrs(l.ctx, slog.LevelWarn, "otelx: telemetry error", attrs...)
}
