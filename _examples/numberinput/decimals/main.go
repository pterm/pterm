// Command decimals shows a number input for a fraction, stepped with the
// arrow keys. Pick a float type when whole numbers are too coarse.
package main

import (
	"errors"
	"os"

	"github.com/pterm/pterm"
)

func main() {
	// A float field takes one decimal point. Up and down step by 0.05 and
	// keep as many decimals as the step has.
	ratio, err := pterm.NewNumberInput[float64]("Sample ratio").
		WithDefault(0.25).
		WithStep(0.05).
		WithRange(0, 1).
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

	pterm.Info.Printf("Sampling %.0f%% of the requests\n", ratio*100)
}
