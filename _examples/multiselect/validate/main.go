// Command validate shows a multi-select that checks the ticked options.
// Pick it when the answer needs a least or a most number of options.
package main

import (
	"errors"
	"os"

	"github.com/pterm/pterm"
)

func main() {
	team := []string{"ada", "grace", "linus", "margaret", "ken"}

	// The check runs when the user presses Enter; its message stands under
	// the question until the next key.
	reviewers, err := pterm.NewMultiSelect("Request reviews from", team).
		WithValidate(func(picked []string) error {
			switch {
			case len(picked) < 2:
				return errors.New("pick at least two reviewers")
			case len(picked) > 3:
				return errors.New("pick at most three reviewers")
			}

			return nil
		}).
		Show()
	if errors.Is(err, pterm.ErrCanceled) || errors.Is(err, pterm.ErrInterrupted) {
		// Esc or Ctrl+C: the prompt has printed its canceled line, so the
		// program ends quietly.
		return
	}

	if errors.Is(err, pterm.ErrNotInteractive) {
		// Without a default there is no answer in a pipe, in CI or under a
		// coding agent, where nobody can choose.
		pterm.Warning.Println("Run this in a terminal to pick reviewers")

		return
	}

	if err != nil {
		pterm.Error.Println(err)
		os.Exit(1)
	}

	pterm.Success.Printf("Requested %d reviews\n", len(reviewers))
}
