package logx_test

import (
	"context"
	"log/slog"

	"github.com/a1exv1/go-platform-core/buildinfo"
	"github.com/a1exv1/go-platform-core/logx"
)

func ExampleNew() {
	info := buildinfo.New(buildinfo.Config{Name: "orders", Environment: "prod"})
	log := logx.New(logx.Config{Level: slog.LevelInfo, Format: "json"}, info)
	log.InfoContext(context.Background(), "service started")
}

func ExampleWith() {
	log := logx.New(logx.Config{Format: "json"}, buildinfo.Info{Name: "orders"})
	ctx := logx.With(context.Background(), slog.String("request_id", "r-42"))
	// Запись получит request_id на верхнем уровне.
	log.InfoContext(ctx, "order created", "order_id", 7)
}
