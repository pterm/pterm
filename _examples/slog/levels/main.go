// Command levels shows a level of your own and a minimum level that
// changes while the program runs, as a --verbose flag would.
package main

import (
	"context"
	"log/slog"

	"github.com/pterm/pterm"
)

// levelTrace is a level below the four of slog.
const levelTrace = slog.Level(-8)

func main() {
	var level slog.LevelVar // LevelInfo until it is set

	handler := pterm.NewLogHandler().
		WithMinLevel(&level).
		WithLevelName(levelTrace, "TRACE")
	logger := slog.New(handler)
	ctx := context.Background()

	logger.Debug("Not printed at the level Info")

	level.Set(levelTrace)
	logger.Log(ctx, levelTrace, "Entering handler", "route", "/health")
	logger.Debug("Cache hit", "key", "user:42")
	logger.Info("Request served", "status", 200)

	// Levels between the named ones print as slog names them, in the color
	// of the named level below.
	logger.Log(ctx, slog.LevelInfo+2, "Quota at 80 percent", "team", "build")
	logger.Warn("Quota at 95 percent", "team", "build")
	logger.Error("Quota exceeded", "team", "build")
	logger.Log(ctx, slog.LevelError+4, "Shutting down")
}
