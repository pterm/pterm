// Command transient shows a spinner that leaves no line when the work went
// well.
package main

import (
	"time"

	"github.com/pterm/pterm"
)

func main() {
	// A check that usually finds nothing should not clutter the output. The
	// spinner vanishes on success; a failure still leaves its line.
	check := pterm.NewSpinner("Checking for updates").WithTransient(true).Start()

	time.Sleep(2 * time.Second) // stands in for the request to the update server
	check.Success()

	pterm.Info.Println("Version 1.4.2 is the latest")
}
