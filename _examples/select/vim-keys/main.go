// Command vim-keys shows a select that moves with j and k. Pick a key map
// of your own when your users expect other keys.
package main

import (
	"errors"
	"os"

	"github.com/pterm/pterm"
)

func main() {
	// j and k move the cursor as in vim. A character bound to an action no
	// longer reaches the filter, so here the filter is off: every letter
	// is free for keys. Install a key map on the output with
	// Output.WithKeyMap to use it in every prompt of a program.
	vim := pterm.NewKeyMap().
		WithBinding(pterm.ActionUp, "up", "k").
		WithBinding(pterm.ActionDown, "down", "j").
		WithBinding(pterm.ActionCancel, "esc", "q")

	branch, err := pterm.NewSelect("Check out", []string{"main", "release/1.4", "feat/search", "fix/login-timeout"}).
		WithKeyMap(vim).
		WithFilter(false).
		WithDefault("main").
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

	pterm.Success.Println("Switched to " + branch)
}
