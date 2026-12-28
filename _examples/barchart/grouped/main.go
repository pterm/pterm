// Command grouped shows a grouped bar chart: the requests per minute of
// each region, last week against this week. Pick it to compare several
// series label by label.
package main

import "github.com/pterm/pterm"

func main() {
	regions := []string{"eu-central-1", "us-east-1", "ap-south-1"}

	// Each series gives one bar to every group. Without colors, as in a
	// pipe or in CI, the series differ by the shade of their bars, and the
	// legend shows the same shades.
	pterm.NewBarChartFromSeries(regions, []pterm.Series{
		{Label: "last week", Values: []float64{1104, 790.5, 212}},
		{Label: "this week", Values: []float64{1284, 842, 366}},
	}).Render()
}
