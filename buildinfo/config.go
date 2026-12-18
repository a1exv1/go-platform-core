package buildinfo

import "errors"

// defaultEnvironment — среда, если Environment пуста.
const defaultEnvironment = "local"

// Config — имя и среда сервиса.
//
// Нулевое значение поля означает значение по умолчанию: его подставляет
// [New]. Действующие значения читайте в [Info], а не в Config.
type Config struct {
	// Name — имя сервиса, источник правды для service.name в логах и
	// телеметрии. Обязательно.
	Name string `env:"SERVICE_NAME"`
	// Environment — среда развёртывания: local, dev, prod и т. п.
	// Пусто — "local".
	Environment string `env:"SERVICE_ENV"`
}

// Validate проверяет, что имя задано.
func (c Config) Validate() error {
	if c.Name == "" {
		return errors.New("buildinfo: Name is required")
	}
	return nil
}
