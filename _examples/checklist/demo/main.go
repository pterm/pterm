// Command demo shows a checklist: the state of a pipeline, printed once.
package main

import "github.com/pterm/pterm"

func main() {
	// An entry without a state is pending. A running entry has a mark that
	// does not move, because a checklist prints once; for a line that
	// animates while the work runs, start a pterm.Spinner.
	pterm.NewChecklist([]pterm.CheckItem{
		{Text: "Lint", State: pterm.CheckDone},
		{Text: "Unit tests", State: pterm.CheckDone, Hint: "1,204 passed"},
		{Text: "Integration tests", State: pterm.CheckFailed, Hint: "2 of 86 failed"},
		{Text: "Publish", State: pterm.CheckRunning},
		{Text: "Deploy", Hint: "waiting for approval"},
		{Text: "Smoke tests", State: pterm.CheckSkipped, Hint: "skipped"},
	}).Render()
}
