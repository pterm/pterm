// Command custom shows a header in another tone with a long description,
// and a header with a title alone.
package main

import "github.com/pterm/pterm"

func main() {
	// A description that does not fit behind the title moves to lines of
	// its own below it.
	pterm.NewHeader("migrate").
		WithBadge("acme").
		WithTone(pterm.ToneAccent).
		WithDescription("Apply the pending database migrations of every service in the cluster, " +
			"in the order of their dependencies").
		Render()
	pterm.Println()

	pterm.NewHeader("status").Render()
}
