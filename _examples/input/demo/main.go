// Command demo shows an input that asks for the name of a new project and
// checks it.
package main

import (
	"errors"
	"os"
	"regexp"

	"github.com/pterm/pterm"
)

// projectName is what a project may be called: lowercase letters, digits
// and dashes.
var projectName = regexp.MustCompile(`^[a-z0-9-]+$`)

func main() {
	// The placeholder is an example, not an answer. The check runs when
	// the user presses Enter; its message stays under the question until
	// the next key. Without a default the prompt cannot answer in a pipe,
	// in CI or under a coding agent: Show returns ErrNotInteractive there.
	name, err := pterm.NewInput("Project name").
		WithPlaceholder("my-app").
		WithValidate(func(name string) error {
			if !projectName.MatchString(name) {
				return errors.New("use lowercase letters, digits and dashes")
			}

			return nil
		}).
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

	pterm.Success.Println("Created the project " + name)
}
