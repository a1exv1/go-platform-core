package lifecycle_test

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/a1exv1/go-platform-core/lifecycle"
)

func ExampleApp() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	component := func(name string) lifecycle.Component {
		return lifecycle.Func(
			func(context.Context) error { fmt.Println("start", name); return nil },
			func(context.Context) error { fmt.Println("stop", name); return nil },
		)
	}

	app := lifecycle.New(
		lifecycle.WithLogger(slog.New(slog.DiscardHandler)),
		lifecycle.WithDrainDelay(0),
		lifecycle.OnStarted(cancel), // в сервисе здесь health.MarkStarted, а отмену даёт сигнал
	)
	app.Add("postgres", component("postgres"))
	app.Add("http", component("http"))

	fmt.Println("run:", app.Run(ctx))
	// Output:
	// start postgres
	// start http
	// stop http
	// stop postgres
	// run: <nil>
}
