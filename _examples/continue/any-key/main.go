// Command any-key shows a pause that goes on at any key, with a text of its
// own. Pick it when the user only has to look at something first.
package main

import (
	"errors"
	"os"

	"github.com/pterm/pterm"
)

func main() {
	pterm.Info.Println("The release notes of acme 1.4.2 are in your browser")

	// Any key goes on, except Esc and Ctrl+C: they still cancel.
	err := pterm.NewContinue().
		WithAnyKey(true).
		WithText("Press any key when you have read them").
		Show()
	if errors.Is(err, pterm.ErrCanceled) || errors.Is(err, pterm.ErrInterrupted) {
		// Esc or Ctrl+C: the prompt has printed its canceled line, so the
		// program ends quietly.
		return
	}

	if err != nil {
		pterm.Error.Println(err)
		os.Exit(1)
	}

	pterm.Success.Println("Upgraded to acme 1.4.2")
}
