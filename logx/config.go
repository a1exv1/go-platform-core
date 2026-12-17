package logx

import (
	"fmt"
	"log/slog"
)

// Config — настройки логгера из окружения.
type Config struct {
	Level  slog.Level `env:"LOG_LEVEL" envDefault:"info"`
	Format string     `env:"LOG_FORMAT" envDefault:"json"` // json | text
	Source bool       `env:"LOG_SOURCE" envDefault:"false"`
}

// Validate проверяет формат вывода.
func (c Config) Validate() error {
	switch c.Format {
	case formatJSON, formatText:
		return nil
	default:
		return fmt.Errorf("logx: LOG_FORMAT %q: want json or text", c.Format)
	}
}
