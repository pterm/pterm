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

	logger.Info("server started", "port", 8080, slog.Group("tls", "enabled", true))
	logger.Debug("cache warmed", "entries", 1284, "took", 1240*time.Millisecond)
	logger.Error("connection lost", "err", errors.New("dial tcp: i/o timeout"), "retry", 3)
	// Output:
	// INFO  server started  port=8080 tls.enabled=true
	// DEBUG cache warmed  entries=1284 took=1.2s
	// ERROR connection lost  err="dial tcp: i/o timeout" retry=3
}

func ExampleLogHandler_WithLevelName() {
	const levelTrace = slog.Level(-8)

	logger := slog.New(pterm.NewLogHandler().
		WithMinLevel(levelTrace).
		WithLevelName(levelTrace, "TRACE").
		WithTime(false))

	logger.Log(context.Background(), levelTrace, "entering handler", "route", "/health")
	logger.Log(context.Background(), slog.LevelInfo+2, "between the levels")
	// Output:
	// TRACE entering handler  route=/health
	// INFO+2 between the levels
}

func ExampleLogHandler_WithMinLevel() {
	var level slog.LevelVar // LevelInfo

	logger := slog.New(pterm.NewLogHandler().WithMinLevel(&level).WithTime(false))

	logger.Debug("not printed")

	level.Set(slog.LevelDebug)
	logger.Debug("printed", "verbose", true)
	// Output:
	// DEBUG printed  verbose=true
}

func ExampleLogHandler_WithGroup() {
	logger := slog.New(pterm.NewLogHandler().WithTime(false)).
		WithGroup("request").
		With("method", "GET", "path", "/api/orders")

	logger.Info("served", "status", 200)
	// Output:
	// INFO  served  request.method=GET request.path=/api/orders request.status=200
}
