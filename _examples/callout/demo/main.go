// Command demo shows callouts: a note, a warning with a hint and an outcome.
package main

import "github.com/pterm/pterm"

func main() {
	// The default tone is info.
	pterm.NewCallout("Migrations run before the new version receives traffic.").
		WithTitle("Note").
		Render()
	pterm.Println()

	// The hint line says what the reader can do.
	pterm.NewCallout("This removes 3 caches and cannot be undone.").
		WithTitle("Heads up").
		WithTone(pterm.ToneWarning).
		WithHint("Run " + pterm.Code("acme clean --dry-run") + " to see what goes").
		Render()
	pterm.Println()

	// Each operand starts on a line of its own, and printers fit in the
	// room right of the bar.
	pterm.NewCallout(
		"All 5 replicas are healthy. The previous version stays available for a rollback until tomorrow.",
		pterm.NewKeyValue([]pterm.Pair{
			{Key: "Version", Value: "1.4.2"},
			{Key: "Replicas", Value: 5},
		}),
	).WithTitle("Done").WithTone(pterm.ToneSuccess).Render()
}
