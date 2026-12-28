// Command vertical shows a bar chart with upright bars: the deploys of a
// team on each day of a week. Pick it for a time series with short labels.
package main

import "github.com/pterm/pterm"

func main() {
	deploys := []pterm.DataPoint{
		{Label: "Mon", Value: 42},
		{Label: "Tue", Value: 61},
		{Label: "Wed", Value: 58},
		{Label: "Thu", Value: 87},
		{Label: "Fri", Value: 73},
		{Label: "Sat", Value: 24},
		{Label: "Sun", Value: 12},
	}

	// The tops use eighth blocks, so a bar shows more than whole rows.
	pterm.NewBarChart(deploys).WithVertical(true).WithHeight(6).Render()
}
