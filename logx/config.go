package logx

import (
	"fmt"
	"log/slog"
)

// Config — настройки логгера.
//
// Нулевое значение поля означает значение по умолчанию: уровень info
// (нулевой slog.Level), формат json, без source.
type Config struct {
	Level  slog.Level `env:"LOG_LEVEL"`
	Format string     `env:"LOG_FORMAT"` // json | text; пусто — json
	Source bool       `env:"LOG_SOURCE"`
}

// Validate проверяет формат вывода: пусто, json или text.
func (c Config) Validate() error {
	switch c.Format {
	case "", formatJSON, formatText:
		return nil
	default:
		return fmt.Errorf("logx: Format %q: want json or text", c.Format)
	}
}
