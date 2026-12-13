// Command center shows an area that centers its content in the width of the
// terminal. Pick it for a countdown or a notice that should stand apart from
// the log lines around it.
package main

import (
	"fmt"
	"time"

	"github.com/pterm/pterm"
)

func main() {
	area := pterm.NewArea().WithCenter(true).Start()
	defer area.Stop()

	// The content is centered as one block, so the lines keep their
	// alignment among each other. In a pipe the width is unknown and
	// nothing moves.
	for left := 5; left > 0; left-- {
		area.Update(
			pterm.Primary("Deploying acme/api 1.4.2 to production"),
			pterm.Muted(fmt.Sprintf("rolling out in %ds, press ctrl+c to cancel", left)),
		)

		time.Sleep(time.Second)
	}

	area.Update(pterm.Primary("Deploying acme/api 1.4.2 to production"), pterm.Muted("rolling out now"))
}
