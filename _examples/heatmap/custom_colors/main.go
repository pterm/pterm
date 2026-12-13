// Command custom_colors shows a heatmap with a gradient of its own: the
// error rate of each service in each region, from green to red. Pick it
// when high values are bad and the colors should say so.
package main

import "github.com/pterm/pterm"

func main() {
	errorRate := [][]float64{
		{0.1, 0.4, 0.2},
		{1.8, 0.9, 3.6},
		{0.3, 0.2, 0.7},
		{2.4, 5.1, 1.2},
	}

	regions := []string{"eu", "us", "ap"}
	services := []string{"api", "auth", "web", "billing"}

	// Tones follow the theme. For colors that must not change with it,
	// pass pterm.FixedTone.
	pterm.NewHeatmap(errorRate).
		WithAxes(regions, services).
		WithGradient(pterm.ToneSuccess, pterm.ToneWarning, pterm.ToneDanger).
		WithUnit("% errors").
		Render()
}
