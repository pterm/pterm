// Command demo shows a pie chart: the languages of a repository by lines
// of code.
package main

import "github.com/pterm/pterm"

func main() {
	// A disc needs colors that tell its slices apart. Without them, with
	// ASCII glyphs or with more than seven slices, the chart prints one bar
	// per slice instead, with the same shares.
	pterm.NewPieChart([]pterm.DataPoint{
		{Label: "Go", Value: 48210},
		{Label: "TypeScript", Value: 27133},
		{Label: "Rust", Value: 15020},
		{Label: "Shell", Value: 9870},
	}).Render()
}
