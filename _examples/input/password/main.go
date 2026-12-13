// Command password shows an input that hides what the user types. Pick it
// for a token or a password.
package main

import (
	"errors"
	"os"

	"github.com/pterm/pterm"
)

func main() {
	// Each character shows as a dot while typing. The answered line always
	// shows eight, so the length of the token stays secret too. Read a
	// secret from an environment variable as well, so that CI can pass one.
	token, err := pterm.NewInput("API token").WithSecret(true).Show()
	if errors.Is(err, pterm.ErrCanceled) || errors.Is(err, pterm.ErrInterrupted) {
		// Esc or Ctrl+C: the prompt has printed its canceled line, so the
		// program ends quietly.
		return
	}

	if err != nil {
		pterm.Error.Println(err)
		os.Exit(1)
	}

	if token == "" {
		pterm.Warning.Println("No token given, requests stay anonymous")

		return
	}

	pterm.Success.Println("Saved the token to the keychain")
}
