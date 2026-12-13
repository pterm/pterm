package pterm_test

import (
	"context"
	"log/slog"

	"github.com/pterm/pterm"
)

func ExampleLogHandler() {
	slog.SetDefault(slog.New(pterm.NewLogHandler().WithMinLevel(slog.LevelDebug)))

	slog.Info("server started", "port", 8080, slog.Group("tls", "enabled", true))
	slog.Debug("cache warmed", "entries", 1284)
}

func ExampleLogHandler_WithLevelName() {
	const levelTrace = slog.Level(-8)

	logger := slog.New(pterm.NewLogHandler().
		WithMinLevel(levelTrace).
		WithLevelName(levelTrace, "TRACE").
		WithSource(true))

	logger.Log(context.Background(), levelTrace, "entering handler", "route", "/health")
}
