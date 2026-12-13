// Command spinner shows log records while a spinner runs: they appear
// above the spinner line and do not tear it.
package main

import (
	"log/slog"
	"time"

	"github.com/pterm/pterm"
)

func main() {
	slog.SetDefault(slog.New(pterm.NewLogHandler()))

	// The function cannot fail, so Run returns an error only when a signal
	// ended the spinner (ErrInterrupted), and the program ends right after
	// either way.
	_ = pterm.NewSpinner("Installing dependencies").
		WithSuccessText("Installed 214 packages").
		Run(func() error {
			for i, pkg := range []string{"acme/api", "acme/store", "acme/web"} {
				time.Sleep(700 * time.Millisecond)
				slog.Info("Fetched", "package", pkg, "step", i+1)
			}

			time.Sleep(700 * time.Millisecond)
			slog.Warn("Peer dependency missing", "package", "react", "wanted", "^19")

			return nil
		})
}
