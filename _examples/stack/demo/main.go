// Command demo shows a stack: a deploy report built from several printers
// and kept as one value.
package main

import "github.com/pterm/pterm"

func main() {
	// A stack is one value: return it from a function, put it into a cell
	// of Columns, or write it to a file with WriteTo.
	report := pterm.NewStack(
		pterm.Success.Sprint("Deployed api 1.4.2"),
		pterm.NewTable([][]string{
			{"Replica", "State", "Age"},
			{"api-1", pterm.ToneSuccess.Sprint("ready"), "2m"},
			{"api-2", pterm.ToneSuccess.Sprint("ready"), "1m"},
			{"api-3", pterm.ToneWarning.Sprint("starting"), "4s"},
		}).WithHeader(true),
		pterm.Faint("3 replicas, 1 starting"),
	).WithGap(1) // without WithGap the parts follow each other directly

	report.Render()
}
