package otelx

import (
	"errors"
	"fmt"
)

const (
	exporterOTLP       = "otlp"
	exporterPrometheus = "prometheus"
	exporterNone       = "none"
)

// Config — выбор экспортёров по стандартным переменным OTEL_*.
//
// Эти переменные — стандарт OpenTelemetry и никогда не префиксуются:
// сервис встраивает otelx.Config без envPrefix.
//
// Единственное намеренное отличие от стандарта: OTEL_METRICS_EXPORTER по
// умолчанию prometheus (в стандарте otlp), потому что метрики снимает
// Prometheus с debug-порта. Локально без коллектора задавайте
// OTEL_TRACES_EXPORTER=none.
type Config struct {
	Disabled        bool   `env:"OTEL_SDK_DISABLED" envDefault:"false"`
	TracesExporter  string `env:"OTEL_TRACES_EXPORTER" envDefault:"otlp"`        // otlp | none
	MetricsExporter string `env:"OTEL_METRICS_EXPORTER" envDefault:"prometheus"` // prometheus | otlp | none
}

// Validate проверяет значения экспортёров.
func (c Config) Validate() error {
	var errs []error
	switch c.TracesExporter {
	case exporterOTLP, exporterNone:
	default:
		errs = append(errs, fmt.Errorf("otelx: OTEL_TRACES_EXPORTER %q: want otlp or none", c.TracesExporter))
	}
	switch c.MetricsExporter {
	case exporterPrometheus, exporterOTLP, exporterNone:
	default:
		errs = append(errs, fmt.Errorf("otelx: OTEL_METRICS_EXPORTER %q: want prometheus, otlp or none", c.MetricsExporter))
	}
	return errors.Join(errs...)
}
