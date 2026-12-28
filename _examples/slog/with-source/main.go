// Command with-source shows the file and line of each logging call. Pick
// it while you develop, to find where a record comes from.
package main

import (
	"log/slog"

	"github.com/pterm/pterm"
)

func main() {
	logger := slog.New(pterm.NewLogHandler().WithSource(true))

	logger.Info("Loaded the configuration", "file", "acme.yaml")
	logger.Warn("Deprecated key", "key", "server.tls", "use", "tls.enabled")
}
