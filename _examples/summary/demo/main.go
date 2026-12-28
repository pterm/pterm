// Command demo shows summary lines that end two runs: a cleanup that worked
// and a test run that failed.
package main

import "github.com/pterm/pterm"

func main() {
	pterm.Success.WithHint("4.2s").Println("Cleaned the build cache")
	pterm.NewSummary([]pterm.Pair{
		{Value: 3, Key: "removed"},
		{Value: 1, Key: "skipped"},
		{Value: "12.4 MB", Key: "freed"},
	}).Render()

	pterm.Println()

	// The figures take the tone of the outcome.
	pterm.NewStatus(pterm.GlyphError).WithHint("2 of 86 failed").Println("Integration tests")
	pterm.NewSummary([]pterm.Pair{
		{Value: 84, Key: "passed"},
		{Value: 2, Key: "failed"},
	}).WithTone(pterm.ToneDanger).Render()
}
