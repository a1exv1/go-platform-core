package otelx

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"gitlab.com/platform-go/core/buildinfo"
)

// Telemetry — настроенные провайдеры OTel.
type Telemetry struct {
	tp      *sdktrace.TracerProvider // nil при OTEL_SDK_DISABLED
	mp      *sdkmetric.MeterProvider // nil при noop-метриках
	tracer  trace.TracerProvider
	meter   metric.MeterProvider
	metrics http.Handler
}

var protocolEnvs = []string{
	"OTEL_EXPORTER_OTLP_PROTOCOL",
	"OTEL_EXPORTER_OTLP_TRACES_PROTOCOL",
	"OTEL_EXPORTER_OTLP_METRICS_PROTOCOL",
}

// Setup создаёт провайдеры по cfg и регистрирует их глобально вместе с
// propagator (W3C tracecontext + baggage) и обработчиком ошибок OTel, который
// пишет ошибки экспорта в slog на уровне Warn: одинаковая ошибка не чаще раза
// в минуту, с числом пропущенных повторов. Если Setup вернул ошибку,
// глобальное состояние не изменено, а созданное закрыто.
//
// Сбрасывайте телеметрию через [Telemetry.Shutdown] в defer в main.
func Setup(ctx context.Context, cfg Config, info buildinfo.Info, opts ...Option) (*Telemetry, error) {
	o := options{log: slog.Default(), newMetrics: newMeterProvider}
	for _, opt := range opts {
		opt(&o)
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	for _, env := range protocolEnvs {
		if os.Getenv(env) == "grpc" {
			return nil, fmt.Errorf("%w (%s=grpc)", ErrGRPCProtocol, env)
		}
	}

	if cfg.Disabled {
		t := &Telemetry{
			tracer:  tracenoop.NewTracerProvider(),
			meter:   metricnoop.NewMeterProvider(),
			metrics: http.NotFoundHandler(),
		}
		t.setGlobal(ctx, o.log)
		return t, nil
	}

	res, err := newResource(ctx, info, o.log)
	if err != nil {
		return nil, err
	}
	tp, err := newTracerProvider(ctx, cfg, res, &o)
	if err != nil {
		return nil, err
	}
	mp, handler, err := o.newMetrics(ctx, cfg, res, &o)
	if err != nil {
		return nil, errors.Join(err, tp.Shutdown(ctx))
	}

	t := &Telemetry{tp: tp, mp: mp, tracer: tp, meter: metricnoop.NewMeterProvider(), metrics: handler}
	if mp != nil {
		t.meter = mp
	}
	t.setGlobal(ctx, o.log)
	return t, nil
}

// setGlobal регистрирует провайдеры, propagator и обработчик ошибок OTel.
func (t *Telemetry) setGlobal(ctx context.Context, log *slog.Logger) {
	otel.SetErrorHandler(newErrorLogger(context.WithoutCancel(ctx), log))
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{}, propagation.Baggage{}))
	otel.SetTracerProvider(t.tracer)
	otel.SetMeterProvider(t.meter)
}

// Shutdown сбрасывает накопленные данные и останавливает провайдеры.
func (t *Telemetry) Shutdown(ctx context.Context) error {
	var errs []error
	// Shutdown провайдеров сам отправляет накопленное: ForceFlush не нужен.
	if t.tp != nil {
		errs = append(errs, t.tp.Shutdown(ctx))
	}
	if t.mp != nil {
		errs = append(errs, t.mp.Shutdown(ctx))
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("otelx: shutdown: %w", err)
	}
	return nil
}

// MetricsHandler отдаёт метрики в формате Prometheus при
// OTEL_METRICS_EXPORTER=prometheus; иначе отвечает 404.
func (t *Telemetry) MetricsHandler() http.Handler { return t.metrics }

// TracerProvider возвращает провайдер трейсов (noop при OTEL_SDK_DISABLED).
func (t *Telemetry) TracerProvider() trace.TracerProvider { return t.tracer }

// MeterProvider возвращает провайдер метрик (noop при none или OTEL_SDK_DISABLED).
func (t *Telemetry) MeterProvider() metric.MeterProvider { return t.meter }
