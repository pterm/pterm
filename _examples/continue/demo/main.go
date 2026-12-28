// Command demo shows a pause in a setup that waits until the user is ready
// to go on.
package main

import (
	"errors"
	"os"

	"github.com/pterm/pterm"
)

func main() {
	pterm.Info.Println("Plug in the security key you want to register")

	// The pause leaves no line behind. In a pipe, in CI or under a coding
	// agent it does not wait at all, so the program runs through.
	err := pterm.NewContinue().Show()
	if errors.Is(err, pterm.ErrCanceled) || errors.Is(err, pterm.ErrInterrupted) {
		// Esc or Ctrl+C: the prompt has printed its canceled line, so the
		// program ends quietly.
		return
	}

	if err != nil {
		pterm.Error.Println(err)
		os.Exit(1)
	}

	pterm.Success.Println("Registered the security key")
}
