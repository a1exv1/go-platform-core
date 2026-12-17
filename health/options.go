package health

import (
	"fmt"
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
	return func(h *Health) {
		if l != nil { // nil — значение по умолчанию
			h.log = l
		}
	}
}

// CheckOption настраивает проверку.
type CheckOption func(*entry)

// WithTimeout задаёт таймаут проверки. По умолчанию 800ms. timeoutSeconds
// пробы в манифесте должен быть больше самого длинного таймаута её проверок.
// Неположительный таймаут — паника: проверка с ним всегда падала бы.
func WithTimeout(d time.Duration) CheckOption {
	if d <= 0 {
		panic(fmt.Sprintf("health: WithTimeout(%v): timeout must be positive", d))
	}
	return func(e *entry) { e.timeout = d }
}

// Optional делает проверку необязательной: она видна в отчёте,
// но не влияет на итоговый статус.
func Optional() CheckOption {
	return func(e *entry) { e.optional = true }
}
