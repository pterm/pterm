// Command demo shows a heatmap: the requests per second of a service by
// day of the week and time of day.
package main

import "github.com/pterm/pterm"

func main() {
	load := [][]float64{
		{2, 3, 2, 4, 3, 5, 9},
		{18, 20, 19, 17, 11, 4, 5},
		{31, 44, 46, 48, 35, 12, 6},
		{10, 12, 11, 22, 25, 33, 14},
	}

	days := []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
	hours := []string{"00-06", "06-12", "12-18", "18-24"}

	// A heatmap shows a pattern. With 16 colors or none the height of a
	// tile carries its value; exact numbers belong in a table.
	pterm.NewHeatmap(load).WithAxes(days, hours).WithUnit("requests/s").Render()
}
