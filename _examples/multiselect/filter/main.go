// Command filter shows a multi-select that narrows a long list as the user
// types. Pick it for more options than fit on a screen.
package main

import (
	"errors"
	"os"

	"github.com/pterm/pterm"
)

func main() {
	packages := []string{
		"@types/node", "@types/react", "eslint", "eslint-plugin-react", "prettier",
		"react", "react-dom", "react-router", "redux", "typescript", "vite", "vitest",
	}

	// With the filter on, letters are text for the filter, so a and n no
	// longer tick all and none. ctrl+a and ctrl+n do instead, for the
	// packages the filter lets through: type "react", press ctrl+a, and
	// every react package is ticked.
	keys := pterm.NewKeyMap().
		WithBinding(pterm.ActionSelectAll, "ctrl+a").
		WithBinding(pterm.ActionSelectNone, "ctrl+n")

	upgrade, err := pterm.NewMultiSelect("Upgrade", packages).
		WithFilter(true).
		WithKeyMap(keys).
		WithMaxRows(6).
		// Nothing ticked is a fine answer in a pipe: upgrade nothing.
		WithDefault(nil).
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

	pterm.Info.Printf("Upgrading %d packages\n", len(upgrade))
}
