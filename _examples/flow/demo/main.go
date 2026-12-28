// Command demo deploys a service from start to end inside a flow: steps,
// a plan, a question and the rollout, on one rail.
package main

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/pterm/pterm"
)

func main() {
	flow := pterm.NewFlow("Deploy api").
		WithHint("production, eu-central-1").
		WithSuccessText("Deployed api 1.4.2")

	// Everything printed inside Run joins the rail of the flow.
	// The calls are the same as without a flow, and the flow sets
	// the blank lines.
	err := flow.Run(func() error {
		err := pterm.NewSpinner("Building image").
			WithSuccessText("Built image").
			Run(func() error {
				time.Sleep(1800 * time.Millisecond)

				return nil
			})
		if err != nil {
			return err
		}

		// The last lines of a log stand under a running step and go when
		// the step succeeds.
		push := pterm.NewSpinner("Pushing ghcr.io/acme/api:1.4.2").WithTail(3).Start()

		for _, layer := range []string{"3f9a2c1", "77b0e4d", "a12c9f0", "c04e5d7"} {
			time.Sleep(400 * time.Millisecond)
			fmt.Fprintf(push, "layer %s pushed\n", layer)
		}

		push.Success("Pushed ghcr.io/acme/api:1.4.2")

		// A section is a heading on the rail; its content does not indent.
		pterm.NewSection("Plan", pterm.NewTable([][]string{
			{"Change", "From", "To"},
			{"image", "api:1.4.1", "api:1.4.2"},
			{"replicas", "3", "5"},
			{"migrations", "none", "2 pending"},
		}).WithHeader(true)).Render()

		// Warning and Error print on stderr, which joins the rail when it
		// goes to the same terminal, file or pipe.
		pterm.Warning.Println("Heads up\nMigration 0042 rewrites the orders table. Writes to it wait for about 20 seconds.")

		// A static output, such as a pipe or CI, takes the default.
		ok, err := pterm.NewConfirm("Deploy api to production?").WithDefault(true).Show()
		if err != nil {
			return err // Esc ends the flow as canceled, Ctrl+C ends the program
		}

		if !ok {
			return pterm.ErrCanceled // and so does a "no"
		}

		pterm.NewSection("Rollout").Render()

		migrate := pterm.NewProgress("Applying migrations", 2).Start()

		for range 2 {
			time.Sleep(900 * time.Millisecond)
			migrate.Add(1)
		}

		migrate.Success("Applied 2 migrations")

		rollout := pterm.NewProgress("Rolling out", 5).Start()

		for range 5 {
			time.Sleep(500 * time.Millisecond)
			rollout.Add(1)
		}

		rollout.Success("Rolled out 5 replicas")

		pterm.NewSummary([]pterm.Pair{
			{Key: "replicas", Value: 5},
			{Key: "migrations", Value: 2},
			{Key: "errors", Value: 0},
		}).Render()

		return nil
	})
	if err != nil {
		// Run printed the end line but not the error. A cancel needs no
		// error block.
		if !errors.Is(err, pterm.ErrCanceled) && !errors.Is(err, pterm.ErrInterrupted) {
			pterm.Error.Println(err)
		}

		os.Exit(1)
	}
}
