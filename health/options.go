package health

import (
	"log/slog"
	"time"
)

// defaultCheckTimeout меньше timeoutSeconds пробы Kubernetes по умолчанию (1s):
// иначе kubelet засчитает сбой раньше, чем проверка закончится.
const defaultCheckTimeout = 800 * time.Millisecond

// Option настраивает Health.
type Option func(*Health)

// WithLogger задаёт логгер смены состояния проверок. По умолчанию slog.Default().
func WithLogger(l *slog.Logger) Option {
	return func(h *Health) { h.log = l }
}

// CheckOption настраивает проверку.
type CheckOption func(*entry)

// WithTimeout задаёт таймаут проверки. По умолчанию 800ms. timeoutSeconds
// пробы в манифесте должен быть больше самого длинного таймаута её проверок.
func WithTimeout(d time.Duration) CheckOption {
	return func(e *entry) { e.timeout = d }
}

// Optional делает проверку необязательной: она видна в отчёте,
// но не влияет на итоговый статус.
func Optional() CheckOption {
	return func(e *entry) { e.optional = true }
}
