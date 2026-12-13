// Command default-value shows an input with a default and an input that
// starts with the current value. Pick a default when most users keep it.
package main

import (
	"errors"
	"os"

	"github.com/pterm/pterm"
)

func main() {
	// Enter on the empty field takes the default. In a pipe, in CI or
	// under a coding agent Show returns it at once and prints the answered
	// line with the hint "default".
	region, err := pterm.NewInput("Region").WithDefault("eu-central-1").Show()
	if errors.Is(err, pterm.ErrCanceled) || errors.Is(err, pterm.ErrInterrupted) {
		// Esc or Ctrl+C: the prompt has printed its canceled line, so the
		// program ends quietly.
		return
	}

	if err != nil {
		pterm.Error.Println(err)
		os.Exit(1)
	}

	// WithInitial puts the current value into the field to be edited. It
	// is no default: the user can delete it, and in a pipe this prompt has
	// nobody to ask and returns ErrNotInteractive. Add WithDefault as well
	// where the program must run without a terminal.
	host, err := pterm.NewInput("Hostname").WithInitial("api.acme.dev").Show()
	if errors.Is(err, pterm.ErrCanceled) || errors.Is(err, pterm.ErrInterrupted) {
		return
	}

	if err != nil {
		pterm.Error.Println(err)
		os.Exit(1)
	}

	pterm.Info.Println("Serving " + host + " from " + region)
}
