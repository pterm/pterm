// Command static shows what a spinner prints where nothing can be redrawn:
// in a pipe, in CI and under a coding agent.
package main

import (
	"time"

	"github.com/pterm/pterm"
)

func main() {
	// PTerm picks the static mode by itself where nothing can be redrawn.
	// This program forces it, so that it looks the same in a terminal.
	pterm.SetDefault(pterm.Default().WithMode(pterm.ModeStatic))

	// A start line and a final line, and nothing in between.
	install := pterm.NewSpinner("Installing dependencies").Start()

	time.Sleep(1200 * time.Millisecond)
	install.Success("Installed 214 packages")

	download := pterm.NewSpinner("Downloading acme-1.4.2.tar.gz").WithHint("29.5 MB").Start()

	time.Sleep(1100 * time.Millisecond)
	download.Success("Downloaded acme-1.4.2.tar.gz")
}
