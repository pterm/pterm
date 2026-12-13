// Command fullscreen shows an area that takes over the whole terminal. Pick
// it for a monitor that runs until the user quits, like top.
package main

import (
	"fmt"
	"time"

	"github.com/pterm/pterm"
)

func main() {
	// A fullscreen area draws on the alternate screen, like top or less.
	// When it stops, the terminal shows what it showed before, and the
	// area leaves nothing behind. In a pipe there is no alternate screen,
	// and Stop prints the last content once.
	area := pterm.NewArea().WithFullscreen(true).Start()

	for i := range 5 {
		area.Update(
			pterm.NewTable([][]string{
				{"Process", "CPU", "Memory"},
				{"acme-api", fmt.Sprintf("%d%%", 38+i*3), "412 MB"},
				{"acme-worker", fmt.Sprintf("%d%%", 61-i*4), "1.2 GB"},
				{"postgres", "7%", "2.1 GB"},
			}).WithHeader(true),
			pterm.Muted(fmt.Sprintf("sample %d of 5", i+1)),
		)

		time.Sleep(time.Second)
	}

	// Stop here rather than in a defer: what should stay on the screen
	// goes after it.
	area.Stop()
	pterm.Success.Println("Collected 5 samples")
}
