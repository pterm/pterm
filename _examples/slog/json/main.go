// Command json shows styled log lines for a person at a terminal and JSON
// for everything else: a pipe, a file, CI. Pick it when a log collector
// reads the output of a program.
package main

import (
	"log/slog"
	"os"

	"github.com/pterm/pterm"
)

func main() {
	// Interactive is false where nobody watches: in a pipe, in a file, in
	// CI and under a coding agent.
	var handler slog.Handler = pterm.NewLogHandler()
	if !pterm.Default().Interactive() {
		handler = slog.NewJSONHandler(os.Stderr, nil)
	}

	logger := slog.New(handler)

	logger.Info("Server listening", "addr", ":8080")
	logger.Warn("Certificate expires soon", "days", 6)
}
