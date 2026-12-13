package main

import (
	"fmt"
	"slices"

	"atomicgo.dev/color"

	"github.com/pterm/pterm"
)

// crema is the brand color of brewctl. A fixed tone keeps it in every theme
// and in light and dark terminals alike.
var crema = pterm.FixedTone(color.Hex(0xD0894A))

// dashboard watches the kitchen in an area: a block of the screen that is
// drawn again on every Update. In a pipe nothing is redrawn and Stop
// prints the last content once.
func dashboard(p player, _ *order) error {
	pterm.Println()
	pterm.NewSection("Kitchen, live").WithHint("Area, Meter, Sparkline, BarChart, KeyHints").Render()

	orders := []float64{3, 4, 4, 6, 5, 7, 9, 8, 6, 5, 7, 8, 11, 13, 12, 10}
	area := pterm.NewArea().Start()

	const frames = 12
	for frame := range frames {
		// A meter shows how much of something is used up: it turns to
		// the warning tone at 75% and to the danger tone at 90% here.
		beans := 0.18 + float64(frame)*0.03
		milk := 0.40 + float64(frame)*0.05
		orders = append(orders[1:], float64(9+frame%5*2))

		// Update takes new values every time. The area renders them on a
		// goroutine of its own, so data it shows must not change later;
		// slices.Clone or fresh values keep it safe.
		area.Update(
			pterm.NewKeyValue([]pterm.Pair{
				{Key: "Beans", Value: pterm.NewMeter(beans, 1).WithWarningAt(0.75).WithDangerAt(0.9), Hint: fmt.Sprintf("%.1f of 2 kg used", beans*2)},
				{Key: "Oat milk", Value: pterm.NewMeter(milk, 1).WithWarningAt(0.75).WithDangerAt(0.9), Hint: fmt.Sprintf("%.1f of 4 l used", milk*4)},
				{Key: "Orders", Value: pterm.NewSparkline(slices.Clone(orders)).WithValue(fmt.Sprintf("%.0f/min", orders[len(orders)-1]))},
			}),
			"",
			// A grouped chart compares series label by label, one bar of
			// each series per office.
			pterm.NewBarChartFromSeries(
				[]string{"Berlin", "Lisbon", "Nairobi", "Remote"},
				[]pterm.Series{
					{Label: "Yesterday", Values: []float64{1310, 1022, 640, 2290}},
					{Label: "Today", Values: []float64{
						float64(1194 + frame*9), float64(906 + frame*6), float64(689 + frame*7), float64(2165 + frame*21),
					}, Tone: crema},
				},
			).WithVertical(true).WithHeight(6).WithValues(true),
			"",
			pterm.NewKeyHints([]pterm.Pair{
				{Key: "ctrl+c", Value: "quit"},
				{Value: fmt.Sprintf("refill in %ds", (frames-frame)/2)},
			}),
		)

		p.wait(0.45)
	}

	area.Stop()

	pterm.Println()
	pterm.NewSection("This week").WithHint("PieChart, Heatmap").Render()

	beans := pterm.NewPieChart([]pterm.DataPoint{
		{Label: "Kenya AA", Value: 41},
		{Label: "Yirgacheffe", Value: 27},
		{Label: "Santos", Value: 19},
		{Label: "Decaf", Value: 13},
	})

	// One row per day, one column per hour. Values are cups; the heatmap
	// scales them between the smallest and the largest itself.
	rush := pterm.NewHeatmap([][]float64{
		{9, 14, 6, 4, 3, 11, 8, 4, 2},
		{8, 12, 7, 5, 4, 13, 9, 5, 2},
		{7, 13, 6, 5, 3, 12, 7, 4, 3},
		{8, 15, 8, 6, 5, 14, 9, 5, 2},
		{4, 9, 5, 4, 2, 6, 3, 1, 0},
	}).WithAxes(
		[]string{"8", "9", "10", "11", "12", "13", "14", "15", "16"},
		[]string{"Mon", "Tue", "Wed", "Thu", "Fri"},
	).WithUnit("cups")

	pterm.NewColumns(beans, rush).Render()
	p.wait(2.5)

	return nil
}
