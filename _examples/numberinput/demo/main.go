// Command demo shows number inputs for whole numbers, one inside a range.
package main

import (
	"errors"
	"os"

	"github.com/pterm/pterm"
)

func main() {
	// The field takes digits only. Up and down change the value by one,
	// starting from the default, and a number outside the range keeps the
	// prompt open with a message. With a default the prompt also answers
	// in a pipe, in CI and under a coding agent.
	replicas, err := pterm.NewNumberInput[int]("Replicas").WithRange(1, 10).WithDefault(3).Show()
	if errors.Is(err, pterm.ErrCanceled) || errors.Is(err, pterm.ErrInterrupted) {
		// Esc or Ctrl+C: the prompt has printed its canceled line, so the
		// program ends quietly.
		return
	}

	if err != nil {
		pterm.Error.Println(err)
		os.Exit(1)
	}

	port, err := pterm.NewNumberInput[uint16]("Port").WithDefault(8080).Show()
	if errors.Is(err, pterm.ErrCanceled) || errors.Is(err, pterm.ErrInterrupted) {
		return
	}

	if err != nil {
		pterm.Error.Println(err)
		os.Exit(1)
	}

	pterm.Info.Printf("Starting %d replicas on port %d\n", replicas, port)
}
