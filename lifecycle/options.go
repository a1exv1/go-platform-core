package lifecycle

import (
	"fmt"
	"log/slog"
	"time"
)

const (
	defaultStartTimeout    = 30 * time.Second
	defaultDrainDelay      = 10 * time.Second
	defaultShutdownTimeout = 20 * time.Second
	// minStopWindow — окно Stop для компонентов, которым не хватило общего бюджета.
	minStopWindow = time.Second
)

// Option настраивает App.
type Option func(*options)

type options struct {
	log             *slog.Logger
	startTimeout    time.Duration
	drainDelay      time.Duration
	shutdownTimeout time.Duration
	onStarted       []func()
	onShutdown      []func()
}

// WithLogger задаёт логгер событий запуска и остановки. По умолчанию (и при nil) slog.Default().
func WithLogger(l *slog.Logger) Option {
	return func(o *options) {
		if l != nil { // nil — значение по умолчанию
			o.log = l
		}
	}
}

// WithStartTimeout — общий лимит на запуск всех компонентов. По умолчанию 30s.
func WithStartTimeout(d time.Duration) Option {
	mustPositive("WithStartTimeout", d)
	return func(o *options) { o.startTimeout = d }
}

// WithDrainDelay — пауза между началом остановки и Stop компонентов,
// нужная, чтобы изменения endpoints дошли до балансировщиков. По умолчанию 10s.
// При остановке из-за отказа компонента паузы нет: сервис уже неисправен.
func WithDrainDelay(d time.Duration) Option {
	if d < 0 {
		panic(fmt.Sprintf("lifecycle: WithDrainDelay(%v): negative delay", d))
	}
	return func(o *options) { o.drainDelay = d }
}

// WithShutdownTimeout — общий лимит на Stop всех компонентов (без паузы drain).
// По умолчанию 20s.
func WithShutdownTimeout(d time.Duration) Option {
	mustPositive("WithShutdownTimeout", d)
	return func(o *options) { o.shutdownTimeout = d }
}

// OnStarted добавляет хук, вызываемый после успешного запуска всех компонентов.
//
// Хук должен вернуться сразу (переключить флаг, как health.MarkStarted):
// App вызывает хуки синхронно и без бюджета времени, длительная работа
// идёт в Start компонента. Паника в хуке — отказ запуска: оставшиеся хуки
// не вызываются, запущенные компоненты откатываются.
func OnStarted(fn func()) Option { return func(o *options) { o.onStarted = append(o.onStarted, fn) } }

// OnShutdown добавляет хук, вызываемый первым делом при начале остановки,
// до паузы drain, в том числе при остановке из-за отказа компонента.
// Не вызывается при откате неудачного запуска.
//
// Хук должен вернуться сразу (переключить флаг, как health.MarkShuttingDown
// или httpserver.Drain): App вызывает хуки синхронно, до начала бюджета
// ShutdownTimeout, и зависший хук остановил бы остановку до SIGKILL.
// Длительная работа идёт в Stop компонента. Паника в хуке попадает в
// итоговую ошибку Run; остальные хуки и остановка выполняются.
func OnShutdown(fn func()) Option {
	return func(o *options) { o.onShutdown = append(o.onShutdown, fn) }
}

// ServicePreset — значения для HTTP/RPC-сервиса за балансировщиком:
// StartTimeout 30s, DrainDelay 10s, ShutdownTimeout 20s. Они совпадают с
// умолчаниями [New]; пресет делает выбор явным в main.
//
// Пресет — обычная Option и применяется по порядку: опция после пресета
// перекрывает его значение, пресет после опции — значение опции.
func ServicePreset() Option {
	return func(o *options) {
		o.startTimeout = defaultStartTimeout
		o.drainDelay = defaultDrainDelay
		o.shutdownTimeout = defaultShutdownTimeout
	}
}

// WorkerPreset подходит и для воркеров (консьюмер очереди, [Worker]), и для
// приложений-задач ([Task]). Пауза drain нулевая: балансировщика, которому
// нужно время на снятие endpoint, нет. Остальное — как у [ServicePreset].
//
// Порядок применения — как у [ServicePreset].
func WorkerPreset() Option {
	return func(o *options) {
		ServicePreset()(o)
		o.drainDelay = 0
	}
}

// AddOption настраивает компонент в App.Add.
type AddOption func(*component)

// StopTimeout — персональный бюджет на Stop компонента. Итоговый дедлайн —
// меньшее из него и остатка общего бюджета остановки.
func StopTimeout(d time.Duration) AddOption {
	mustPositive("StopTimeout", d)
	return func(c *component) { c.stopTimeout = d }
}

// mustPositive паникует при неположительном таймауте: это ошибка
// программиста, а не конфигурации (нулевой StartTimeout ронял бы любой Start).
func mustPositive(name string, d time.Duration) {
	if d <= 0 {
		panic(fmt.Sprintf("lifecycle: %s(%v): timeout must be positive", name, d))
	}
}
