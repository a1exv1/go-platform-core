package buildinfo

import "errors"

// Config — имя и среда сервиса из окружения.
type Config struct {
	// Name — имя сервиса, источник правды для service.name в логах и телеметрии.
	Name string `env:"SERVICE_NAME,required"`
	// Environment — среда развёртывания: local, dev, prod и т. п.
	Environment string `env:"SERVICE_ENV" envDefault:"local"`
}

// Validate проверяет, что имя и среда заданы.
func (c Config) Validate() error {
	var errs []error
	if c.Name == "" {
		errs = append(errs, errors.New("buildinfo: SERVICE_NAME is empty"))
	}
	if c.Environment == "" {
		errs = append(errs, errors.New("buildinfo: SERVICE_ENV is empty"))
	}
	return errors.Join(errs...)
}
