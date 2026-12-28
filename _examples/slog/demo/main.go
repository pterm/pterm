// Command demo shows the records of log/slog printed by PTerm.
package main

import (
	"errors"
	"log/slog"
	"time"

	"github.com/pterm/pterm"
)

func main() {
	// Debug records are dropped unless the minimum level lets them through.
	slog.SetDefault(slog.New(pterm.NewLogHandler().WithMinLevel(slog.LevelDebug)))

	slog.Info("Server listening", "addr", ":8080", "env", "production")
	slog.Debug("Cache warmed", "entries", 1284, "took", 1240*time.Millisecond)
	slog.Warn("Slow query", "table", "orders", "duration", 2400*time.Millisecond)
	slog.Error("Connection lost", "err", errors.New("dial tcp 10.0.0.4:5432: i/o timeout"), "retry", 3)

	// Groups and attributes bound with With print as dotted keys.
	req := slog.Default().WithGroup("http").With("method", "GET", "path", "/api/orders")
	req.Info("Request served", "status", 200, "took", 42*time.Millisecond)
}
