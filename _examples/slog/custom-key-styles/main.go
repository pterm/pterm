// Command custom-key-styles shows log records whose chosen keys print in a
// style of their own. Pick it to make the one value that matters stand out.
package main

import (
	"log/slog"

	"github.com/pterm/pterm"
)

func main() {
	// A key inside a group is named with its dots, as it prints.
	handler := pterm.NewLogHandler().
		WithKeyStyle("status", pterm.Style{}.WithForeground(pterm.ToneSuccess)).
		WithKeyStyle("user.name", pterm.Style{}.WithForeground(pterm.ToneAccent).WithBold(true))
	logger := slog.New(handler)

	logger.Info("Signed in", slog.Group("user", "name", "ada", "id", 42), "status", "ok")
	logger.Info("Deployed api", "version", "1.4.2", "status", "healthy")
}
