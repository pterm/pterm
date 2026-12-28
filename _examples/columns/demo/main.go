// Command demo shows health checks, a table and a note side by side.
package main

import "github.com/pterm/pterm"

func main() {
	// To put several things into one cell, wrap them in a stack.
	checks := pterm.NewStack(
		pterm.Success.Sprint("api"),
		pterm.Success.Sprint("worker"),
		pterm.Warning.Sprint("scheduler"),
	)

	replicas := pterm.NewTable([][]string{
		{"Name", "Replicas"},
		{"api", "5"},
		{"worker", "3"},
		{"scheduler", "1"},
	}).WithHeader(true)

	note := pterm.Muted("Rollouts stop at the first failed health check, so a broken image never reaches every replica.")

	// Cells of different heights line up at the top, and the note wraps in
	// the room that is left. In a terminal too narrow for all three, the
	// cells stack, one blank line apart.
	pterm.NewColumns(checks, replicas, note).Render()
}
