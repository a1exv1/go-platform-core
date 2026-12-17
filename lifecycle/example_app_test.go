package lifecycle_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"gitlab.com/platform-go/core/buildinfo"
	"gitlab.com/platform-go/core/config"
	"gitlab.com/platform-go/core/health"
	"gitlab.com/platform-go/core/lifecycle"
	"gitlab.com/platform-go/core/logx"
	"gitlab.com/platform-go/core/otelx"
)

// serviceConfig — корневой конфиг сервиса из пакетов core. config.Load сам
// вызывает Validate у вложенных конфигов; собственный Validate корню нужен
// только для проверок между полями.
type serviceConfig struct {
	Service buildinfo.Config
	Log     logx.Config
	OTel    otelx.Config // OTEL_* без префикса
}

// run повторяет run() из main сервиса. В main ctx даёт lifecycle.NotifyContext.
func run(ctx context.Context, env map[string]string) (err error) {
	cfg, err := config.Load[serviceConfig](config.WithEnvironment(env))
	if err != nil {
		return err
	}
	info := buildinfo.New(cfg.Service)
	log := logx.New(cfg.Log, info, logx.WithWriter(io.Discard))

	tel, err := otelx.Setup(ctx, cfg.OTel, info, otelx.WithLogger(log))
	if err != nil {
		return err
	}
	// Телеметрия — не компонент App: сбрасывается даже при ошибке до Run.
	defer func() {
		sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		err = errors.Join(err, tel.Shutdown(sctx))
	}()

	hl := health.New(health.WithLogger(log))
	ctx, stop := context.WithCancel(ctx) // вместо сигнала
	defer stop()

	app := lifecycle.New(
		lifecycle.WithLogger(log),
		lifecycle.WithDrainDelay(0), // в сервисе — значение по умолчанию 10s
		lifecycle.OnStarted(hl.MarkStarted),
		lifecycle.OnStarted(func() {
			fmt.Println("ready:", hl.Ready(ctx).OK)
			stop()
		}),
		lifecycle.OnShutdown(hl.MarkShuttingDown),
	)
	component := func(name string) lifecycle.Component {
		return lifecycle.Func(nil, func(context.Context) error { fmt.Println("stop", name); return nil })
	}
	app.Add("postgres", component("postgres"))
	app.Add("http", component("http"))
	return app.Run(ctx)
}

func Example_service() {
	err := run(context.Background(), map[string]string{
		"SERVICE_NAME":          "demo",
		"OTEL_TRACES_EXPORTER":  "none",
		"OTEL_METRICS_EXPORTER": "prometheus",
	})
	fmt.Println("run:", err)
	// Output:
	// ready: true
	// stop http
	// stop postgres
	// run: <nil>
}
