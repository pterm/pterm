// Command demo shows an area that redraws a small dashboard in place.
package main

import (
	"fmt"
	"time"

	"github.com/pterm/pterm"
)

func main() {
	services := [][]string{
		{"Service", "Status", "Requests/s", "Latency"},
		{"api", "running", "1,284", "42 ms"},
		{"worker", "starting", "0", "-"},
		{"web", "running", "312", "18 ms"},
	}

	pterm.Info.Println("Watching 3 services")

	area := pterm.NewArea().Start()

	// A deferred Stop leaves the last content on the screen, also when
	// the program returns early.
	defer area.Stop()

	for second := range 6 {
		if second == 3 {
			services[2][1], services[2][2], services[2][3] = "running", "96", "35 ms"
		}

		// Each Update replaces the whole area. In a pipe or in CI nothing
		// is redrawn, and Stop prints the last content once.
		area.Update(
			pterm.NewTable(services).WithHeader(true),
			pterm.Muted(fmt.Sprintf("refreshed %d times", second+1)),
		)

		time.Sleep(time.Second)
	}
}
