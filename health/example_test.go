package health_test

import (
	"context"
	"fmt"

	"github.com/a1exv1/go-platform-core/health"
)

func ExampleHealth() {
	hl := health.New()
	hl.AddReadiness(health.CheckFunc("cache-warm", func(context.Context) error { return nil }))

	fmt.Println("before start:", hl.Ready(context.Background()).OK)
	hl.MarkStarted()
	fmt.Println("after start:", hl.Ready(context.Background()).OK)
	hl.MarkShuttingDown()
	fmt.Println("shutting down:", hl.Ready(context.Background()).OK)
	// Output:
	// before start: false
	// after start: true
	// shutting down: false
}

// Транспорт с подпиской на статус (Watch в grpc.health.v1) ждёт канал
// ShuttingDown и сообщает подписчикам об остановке сразу, без опроса Ready.
func ExampleHealth_ShuttingDown() {
	hl := health.New()
	hl.MarkStarted()

	done := make(chan struct{})
	go func() {
		defer close(done)
		<-hl.ShuttingDown()
		fmt.Println("watch: NOT_SERVING")
	}()

	hl.MarkShuttingDown() // хук lifecycle.OnShutdown
	<-done
	// Output:
	// watch: NOT_SERVING
}
