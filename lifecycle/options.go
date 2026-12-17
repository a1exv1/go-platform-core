package lifecycle

import (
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

// WithLogger задаёт логгер событий запуска и остановки. По умолчанию slog.Default().
func WithLogger(l *slog.Logger) Option { return func(o *options) { o.log = l } }

// WithStartTimeout — общий лимит на запуск всех компонентов. По умолчанию 30s.
func WithStartTimeout(d time.Duration) Option { return func(o *options) { o.startTimeout = d } }

// WithDrainDelay — пауза между началом остановки и Stop компонентов,
// нужная, чтобы изменения endpoints дошли до балансировщиков. По умолчанию 10s.
// При остановке из-за отказа компонента паузы нет: сервис уже неисправен.
func WithDrainDelay(d time.Duration) Option { return func(o *options) { o.drainDelay = d } }

// WithShutdownTimeout — общий лимит на Stop всех компонентов (без паузы drain).
// По умолчанию 20s.
func WithShutdownTimeout(d time.Duration) Option {
	return func(o *options) { o.shutdownTimeout = d }
}

// OnStarted добавляет хук, вызываемый после успешного запуска всех компонентов.
func OnStarted(fn func()) Option { return func(o *options) { o.onStarted = append(o.onStarted, fn) } }

// OnShutdown добавляет хук, вызываемый первым делом при начале остановки,
// до паузы drain, в том числе при остановке из-за отказа компонента.
// Не вызывается при откате неудачного запуска.
func OnShutdown(fn func()) Option {
	return func(o *options) { o.onShutdown = append(o.onShutdown, fn) }
}

// AddOption настраивает компонент в App.Add.
type AddOption func(*component)

// StopTimeout — персональный бюджет на Stop компонента. Итоговый дедлайн —
// меньшее из него и остатка общего бюджета остановки.
func StopTimeout(d time.Duration) AddOption { return func(c *component) { c.stopTimeout = d } }
