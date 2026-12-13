package pterm_test

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/pterm/pterm"
)

func ExampleLogHandler() {
	// A program calls slog.SetDefault(slog.New(handler)) instead. The time
	// is off here so that the output is the same on every run.
	logger := slog.New(pterm.NewLogHandler().WithMinLevel(slog.LevelDebug).WithTime(false))

	logger.Info("Server started", "port", 8080, slog.Group("tls", "enabled", true))
	logger.Debug("Cache warmed", "entries", 1284, "took", 1240*time.Millisecond)
	logger.Error("Connection lost", "err", errors.New("dial tcp: i/o timeout"), "retry", 3)

	// Output:
	// INFO  Server started  port=8080 tls.enabled=true
	// DEBUG Cache warmed  entries=1284 took=1.2s
	// ERROR Connection lost  err="dial tcp: i/o timeout" retry=3
}

func ExampleLogHandler_WithLevelName() {
	const levelTrace = slog.Level(-8)

	logger := slog.New(pterm.NewLogHandler().
		WithMinLevel(levelTrace).
		WithLevelName(levelTrace, "TRACE").
		WithTime(false))

	logger.Log(context.Background(), levelTrace, "Entering handler", "route", "/health")
	logger.Log(context.Background(), slog.LevelInfo+2, "Quota at 80 percent", "team", "build")

	// Output:
	// TRACE Entering handler  route=/health
	// INFO+2 Quota at 80 percent  team=build
}

func ExampleLogHandler_WithMinLevel() {
	var level slog.LevelVar // LevelInfo

	logger := slog.New(pterm.NewLogHandler().WithMinLevel(&level).WithTime(false))

	logger.Debug("Not printed at the level Info")

	level.Set(slog.LevelDebug)
	logger.Debug("Cache hit", "key", "user:42")

	// Output:
	// DEBUG Cache hit  key=user:42
}

func ExampleLogHandler_WithGroup() {
	logger := slog.New(pterm.NewLogHandler().WithTime(false)).
		WithGroup("request").
		With("method", "GET", "path", "/api/orders")

	logger.Info("Request served", "status", 200)

	// Output:
	// INFO  Request served  request.method=GET request.path=/api/orders request.status=200
}
