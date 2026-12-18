package lifecycle_test

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/a1exv1/go-platform-core/buildinfo"
	"github.com/a1exv1/go-platform-core/config"
	"github.com/a1exv1/go-platform-core/lifecycle"
	"github.com/a1exv1/go-platform-core/logx"
)

type jobConfig struct {
	Service buildinfo.Config
	Log     logx.Config
}

// jobMain повторяет main приложения-задачи (cron, batch): Task делает работу,
// остальные компоненты — инфраструктура, которую App останавливает, когда
// задача сделана. В main ctx даёт lifecycle.NotifyContext, а код выхода
// выбирает main: os.Exit(1) при ошибке; прерванную задачу можно отличить по
// lifecycle.ErrUnfinished.
func jobMain(ctx context.Context, env map[string]string) int {
	err := runJob(ctx, env)
	switch {
	case err == nil:
		fmt.Println("job done")
		return 0
	case errors.Is(err, lifecycle.ErrUnfinished):
		fmt.Println("job interrupted:", err)
		return 1
	default:
		fmt.Println("job failed:", err)
		return 1
	}
}

func runJob(ctx context.Context, env map[string]string) error {
	cfg, err := config.Load[jobConfig](config.WithEnvironment(env))
	if err != nil {
		return err
	}
	info := buildinfo.New(cfg.Service)
	log := logx.New(cfg.Log, info, logx.WithWriter(io.Discard))

	app := lifecycle.New(lifecycle.WorkerPreset(), lifecycle.WithLogger(log))
	app.Add("postgres", lifecycle.CloseFunc(func() error { fmt.Println("close postgres"); return nil }))
	app.Add("report", lifecycle.Task(func(context.Context) error {
		fmt.Println("build report for", info.Name, "in", info.Environment)
		return nil
	}))
	return app.Run(ctx)
}

func Example_task() {
	code := jobMain(context.Background(), map[string]string{"SERVICE_NAME": "nightly-report"})
	fmt.Println("exit code:", code)
	// Output:
	// build report for nightly-report in local
	// close postgres
	// job done
	// exit code: 0
}
