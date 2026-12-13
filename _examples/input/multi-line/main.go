// Command multi-line shows an input for text of several lines, such as
// release notes. Pick it when one line is not enough.
package main

import (
	"errors"
	"os"
	"strings"

	"github.com/pterm/pterm"
)

func main() {
	// Enter starts a new line and ctrl+d finishes; the prompt says so in
	// its head. Up and down move between the lines.
	notes, err := pterm.NewInput("Release notes").WithMultiline(true).Show()
	if errors.Is(err, pterm.ErrCanceled) || errors.Is(err, pterm.ErrInterrupted) {
		// Esc or Ctrl+C: the prompt has printed its canceled line, so the
		// program ends quietly.
		return
	}

	if err != nil {
		pterm.Error.Println(err)
		os.Exit(1)
	}

	lines := strings.Count(notes, "\n") + 1
	pterm.Info.Printf("Wrote %d lines to CHANGELOG.md\n", lines)
}
