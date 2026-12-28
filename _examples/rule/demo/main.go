// Command demo shows rules that divide output, with and without a title.
package main

import "github.com/pterm/pterm"

func main() {
	// A rule spans the terminal, or 80 columns in a pipe.
	pterm.NewRule().WithTitle("Results").Render()
	pterm.Success.Println("5 of 5 replicas healthy")
	pterm.NewRule().Render()
	pterm.Println()

	// A tone and a width of its own set a rule apart from the others.
	pterm.NewRule().WithTitle("Danger zone").WithTone(pterm.ToneDanger).WithWidth(40).Render()
	pterm.Warning.Println("The next step deletes the staging database")
}
