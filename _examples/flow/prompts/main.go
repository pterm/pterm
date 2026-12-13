// Command prompts asks its questions inside a flow: each question sits on
// the rail while it is open and leaves its answered line there.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/pterm/pterm"
)

func main() {
	err := pterm.NewFlow("Create a service").
		WithSuccessText("Created the service").
		Run(func() error {
			// Every prompt has a default, so a pipe or CI answers with it
			// instead of failing.
			name, err := pterm.NewInput("Service name").WithDefault("billing").Show()
			if err != nil {
				return err
			}

			replicas, err := pterm.NewNumberInput[int]("Replicas").WithRange(1, 10).WithDefault(3).Show()
			if err != nil {
				return err
			}

			pterm.NewKeyValue([]pterm.Pair{
				{Key: "Name", Value: name},
				{Key: "Replicas", Value: replicas},
				{Key: "Image", Value: fmt.Sprintf("ghcr.io/acme/%s:latest", name)},
			}).Render()

			ok, err := pterm.NewConfirm("Create it?").WithDefault(true).Show()
			if err != nil {
				return err
			}

			if !ok {
				return pterm.ErrCanceled
			}

			pterm.Success.Println("Wrote services/" + name + ".yaml")

			return nil
		})

	// Esc in any of the prompts ends the flow as canceled, and the prompt
	// has said so already. Ctrl+C ends the program below the closed flow.
	if errors.Is(err, pterm.ErrCanceled) || errors.Is(err, pterm.ErrInterrupted) {
		os.Exit(1)
	}

	if err != nil {
		pterm.Error.Println(err)
		os.Exit(1)
	}
}
