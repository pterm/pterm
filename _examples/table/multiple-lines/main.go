// Command multiple-lines shows cells that wrap onto several lines, with a
// line between the rows so they stay apart.
package main

import "github.com/pterm/pterm"

func main() {
	pterm.NewTable([][]string{
		{"Change", "Risk", "Notes"},
		{"Migration 0042", pterm.ToneWarning.Sprint("medium"), "Rewrites the orders table. Reads keep working, writes wait for about a minute."},
		{"Roll out 1.4.2", pterm.ToneSuccess.Sprint("low"), "Replaces the replicas one at a time.\nThe previous version stays available for a rollback."},
	}).
		WithHeader(true).
		WithRowLines(true).
		WithColumnMaxWidth(2, 44).
		Render()
}
