// Command custom-answers shows a confirm whose answers are not yes and no.
// Pick it when the two choices have better names, like overwrite and keep.
package main

import (
	"errors"
	"os"

	"github.com/pterm/pterm"
)

func main() {
	// The first letters of the two words become the keys: o and k here.
	// Pick words that start with different letters.
	overwrite, err := pterm.NewConfirm("acme.toml exists").
		WithAnswers("overwrite", "keep").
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

	if !overwrite {
		pterm.Info.Println("Kept the existing acme.toml")

		return
	}

	pterm.Success.Println("Wrote a fresh acme.toml")
}
