package config

// Option настраивает Load.
type Option func(*options)

type options struct {
	prefix      string
	environment map[string]string
}

// WithPrefix добавляет префикс ко всем именам переменных.
func WithPrefix(prefix string) Option {
	return func(o *options) { o.prefix = prefix }
}

// WithEnvironment подменяет окружение процесса (для тестов).
func WithEnvironment(env map[string]string) Option {
	return func(o *options) { o.environment = env }
}
