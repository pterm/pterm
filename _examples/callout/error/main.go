// Command error shows an error as a callout inside a section. Pick it when
// an error belongs to a container or to stdout instead of stderr.
package main

import (
	"fmt"
	"os"

	"github.com/pterm/pterm"
)

func main() {
	pterm.Info.Println("Loading the configuration")

	// The file does not exist, so the example fails the same way on every
	// machine.
	_, err := os.ReadFile("/etc/acme/config.yaml")
	if err == nil {
		return
	}

	// The hint travels with the error to wherever it is printed.
	err = pterm.ErrorWithHint(fmt.Errorf("could not read config.yaml: %w", err),
		"Run acme doctor to see where acme looks for it")

	pterm.Println()

	// pterm.Error prints this block on stderr. NewCalloutFromError is the
	// same block as a Viewer, for a container like this section or for
	// stdout.
	pterm.NewSection("Startup",
		pterm.NewCalloutFromError(err),
	).Render()
}
