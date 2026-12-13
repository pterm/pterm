// Command demo shows a yes-or-no question before a deploy.
package main

import (
	"errors"
	"os"

	"github.com/pterm/pterm"
)

func main() {
	// y and n answer at once. The default is what Enter answers, and what
	// Show returns in a pipe, in CI or under a coding agent, where nobody
	// can answer. Pick the default that does no harm.
	deploy, err := pterm.NewConfirm("Deploy api 1.4.2 to production?").WithDefault(false).Show()
	if errors.Is(err, pterm.ErrCanceled) || errors.Is(err, pterm.ErrInterrupted) {
		// Esc or Ctrl+C: the prompt has printed its canceled line, so the
		// program ends quietly.
		return
	}

	if err != nil {
		pterm.Error.Println(err)
		os.Exit(1)
	}

	if !deploy {
		pterm.Info.Println("Nothing was deployed")

		return
	}

	pterm.Success.Println("Deployed api 1.4.2 to production")
}
