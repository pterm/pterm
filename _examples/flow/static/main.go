// Command static shows what a flow prints where nothing can be redrawn:
// in a pipe, in CI and under a coding agent. The rail is plain text, so
// the transcript keeps its shape.
package main

import (
	"time"

	"github.com/pterm/pterm"
)

func main() {
	// A terminal is detected. This output is static whatever it writes to.
	pterm.SetDefault(pterm.Default().WithMode(pterm.ModeStatic))

	// The steps only wait and cannot fail, and the prompt answers with its
	// default, so Run has no error to report.
	_ = pterm.NewFlow("Deploy api").
		WithHint("production").
		WithSuccessText("Deployed api 1.4.2").
		Run(func() error {
			// A step that takes time prints a pending line when it starts
			// and its status line when it ends.
			_ = pterm.NewSpinner("Building image").
				WithSuccessText("Built image").
				Run(func() error {
					time.Sleep(1200 * time.Millisecond)

					return nil
				})

			// Nobody can answer here, so the prompt takes its default and
			// says so.
			if _, err := pterm.NewConfirm("Deploy api to production?").WithDefault(true).Show(); err != nil {
				return err
			}

			_ = pterm.NewSpinner("Rolling out").
				WithSuccessText("Rolled out 5 replicas").
				Run(func() error {
					time.Sleep(1100 * time.Millisecond)

					return nil
				})

			return nil
		})
}
