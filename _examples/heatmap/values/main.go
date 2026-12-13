// Command values shows a heatmap that prints its numbers in place of the
// tiles: the failed builds of each project on each branch. Pick it when the
// exact numbers matter as much as the pattern.
package main

import "github.com/pterm/pterm"

func main() {
	failures := [][]float64{
		{12, 4, 0, 7},
		{31, 18, 7, 2},
		{3, 0, 1, 0},
	}

	projects := []string{"api", "web", "docs", "cli"}
	branches := []string{"main", "release", "nightly"}

	// Each number takes the color of its tile, so the pattern stays.
	pterm.NewHeatmap(failures).
		WithAxes(projects, branches).
		WithValues(true).
		WithLegend(false).
		Render()
}
