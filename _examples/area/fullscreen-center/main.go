// Command fullscreen-center shows a fullscreen area with its content in the
// middle of the terminal. Pick it for a splash screen or a big clock.
package main

import (
	"time"

	"github.com/pterm/pterm"
)

func main() {
	area := pterm.NewArea().WithFullscreen(true).WithCenter(true).Start()

	// A deferred Stop gives the terminal its screen back however main
	// returns.
	defer area.Stop()

	steps := []string{"Checking the cluster", "Pulling acme/api:1.4.2", "Starting 3 replicas", "Routing traffic"}

	for i, step := range steps {
		area.Update(
			pterm.Primary("acme deploy"),
			"",
			step,
			pterm.Muted("step ", i+1, " of ", len(steps)),
		)

		time.Sleep(1200 * time.Millisecond)
	}
}
