// Command negative-values shows bar charts with negative values: the change
// in monthly active users against the month before.
package main

import "github.com/pterm/pterm"

func main() {
	change := []pterm.DataPoint{
		{Label: "Jan", Value: 1200},
		{Label: "Feb", Value: -700},
		{Label: "Mar", Value: 450},
		{Label: "Apr", Value: -180},
		{Label: "May", Value: 960},
	}

	// Negative values grow from the zero line in the other direction, in
	// both orientations.
	pterm.NewBarChart(change).Render()
	pterm.Println()
	pterm.NewBarChart(change).WithVertical(true).WithHeight(6).Render()
}
