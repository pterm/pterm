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

// kitchen shows numbers as pictures: a live dashboard first, then one
// chart per scene.
func kitchen(st *stage, _ *order) error {
	st.title("The kitchen", "Charts and live numbers")

	// An area is a block of the screen that is drawn again on every
	// Update. In a pipe nothing is redrawn, and Stop prints the last
	// content once.
	_ = st.play("Area, Meter, Sparkline", "A dashboard that updates in place", 60, 5, func() error {
		orders := []float64{3, 4, 4, 6, 5, 7, 9, 8, 6, 5, 7, 8, 11, 13, 12, 10}
		area := pterm.NewArea().Start()

		// The deferred Stop leaves the last content on the screen.
		defer area.Stop()

		const frames = 14
		for frame := range frames {
			beans := 0.18 + float64(frame)*0.03
			milk := 0.40 + float64(frame)*0.04
			orders = append(orders[1:], float64(9+frame%5*2))

			// A meter turns to the warning tone at 75% and to the danger
			// tone at 90% here. The area renders on a goroutine of its
			// own, so the data it shows must not change later:
			// slices.Clone hands it a copy.
			area.Update(
				pterm.NewKeyValue([]pterm.Pair{
					{Key: "Beans", Value: pterm.NewMeter(beans, 1).WithWarningAt(0.75).WithDangerAt(0.9), Hint: fmt.Sprintf("%.1f of 2 kg", beans*2)},
					{Key: "Oat milk", Value: pterm.NewMeter(milk, 1).WithWarningAt(0.75).WithDangerAt(0.9), Hint: fmt.Sprintf("%.1f of 4 l", milk*4)},
					{Key: "Orders", Value: pterm.NewSparkline(slices.Clone(orders)).WithValue(fmt.Sprintf("%.0f/min", orders[len(orders)-1]))},
				}),
				"",
				pterm.NewKeyHints([]pterm.Pair{
					{Key: "ctrl+c", Value: "quit"},
					{Value: fmt.Sprintf("refill in %ds", (frames-frame)/2)},
				}),
			)

			st.p.wait(0.4)
		}

		return nil
	}) // nothing in it fails

	// A grouped chart compares series label by label, one bar of each
	// series per office.
	st.show("BarChart", "Yesterday and today", pterm.NewBarChartFromSeries(
		[]string{"Berlin", "Lisbon", "Nairobi", "Remote"},
		[]pterm.Series{
			{Label: "Yesterday", Values: []float64{1310, 1022, 640, 2290}},
			{Label: "Today", Values: []float64{1284, 906, 771, 2417}, Tone: crema},
		},
	).WithVertical(true).WithHeight(8).WithValues(true))

	st.show("PieChart", "Beans used this week", pterm.NewPieChart([]pterm.DataPoint{
		{Label: "Kenya AA", Value: 41},
		{Label: "Yirgacheffe", Value: 27},
		{Label: "Santos", Value: 19},
		{Label: "Decaf", Value: 13},
	}))

	// One row per day, one column per hour. Values are cups; the heatmap
	// scales them between the smallest and the largest itself.
	st.show("Heatmap", "The busy hours", pterm.NewHeatmap([][]float64{
		{9, 14, 6, 4, 3, 11, 8, 4, 2},
		{8, 12, 7, 5, 4, 13, 9, 5, 2},
		{7, 13, 6, 5, 3, 12, 7, 4, 3},
		{8, 15, 8, 6, 5, 14, 9, 5, 2},
		{4, 9, 5, 4, 2, 6, 3, 1, 0},
	}).WithAxes(
		[]string{"8", "9", "10", "11", "12", "13", "14", "15", "16"},
		[]string{"Mon", "Tue", "Wed", "Thu", "Fri"},
	).WithUnit("cups"))

	return nil
}
