// Command enter-required shows a confirm that takes its answer only with
// Enter. Pick it before something that cannot be undone.
package main

import (
	"errors"
	"os"

	"github.com/pterm/pterm"
)

func main() {
	// A stray y does not drop the table: the answer keys only select, and
	// Enter submits what is selected.
	drop, err := pterm.NewConfirm("Drop the table orders with 1,284 rows?").
		WithEnterRequired(true).
		WithDefault(false).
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

	if !drop {
		pterm.Info.Println("Kept the table orders")

		return
	}

	pterm.Success.Println("Dropped the table orders")
}
