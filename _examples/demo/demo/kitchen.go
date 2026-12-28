package main

import (
	"fmt"
	"math"
	"time"

	"atomicgo.dev/color"

	"github.com/pterm/pterm"
)

// crema is the brand color of brewctl. A fixed tone keeps it the same in
// every theme and in light and dark terminals.
var crema = pterm.FixedTone(color.Hex(0xD0894A))

// kitchen shows numbers as pictures: a live dashboard first, then one
// chart per scene. Every scene plays in the frame of the kitchen screen,
// and the charts grow in frame by frame.
func kitchen(st *stage, _ *order) error {
	st.title("Charts", "Static charts and a live dashboard")

	scenes := []struct {
		name, note string
		frames     int
		step       float64
		view       func(i int) pterm.Viewer
	}{
		{"Area, Meter, Sparkline", "A dashboard that updates in place", 14, 0.4, supplies},
		{"BarChart", "Yesterday and today", 16, 0.15, ordersToday},
		{"PieChart", "Beans used this week", len(weekdays), 0.8, beansThisWeek},
		{"Heatmap", "The busy hours", len(weekdays), 0.6, busyHours},
	}

	// The frame is as high as the tallest chart, so it stays in its place
	// from one scene to the next.
	rows := 0
	for _, s := range scenes {
		rows = max(rows, lines(s.view(s.frames-1)))
	}

	// The clock of the kitchen starts at 07:00 and runs through the whole
	// chapter, one minute for each frame.
	clock := time.Date(2026, time.October, 1, 7, 0, 0, 0, time.UTC)

	for _, s := range scenes {
		// The stage draws every frame in an area. An area is a block of
		// the screen that Update draws again. In a pipe nothing is
		// redrawn, and the last content prints once.
		st.animate(s.name, s.note, s.frames, s.step, s.view, func(i int, v pterm.Viewer) pterm.Viewer {
			return screen(v, rows, i, clock.Add(time.Duration(i)*time.Minute))
		})

		clock = clock.Add(time.Duration(s.frames) * time.Minute)
	}

	return nil
}

// kitchenCols is the width of the kitchen screen.
const kitchenCols = 66

// screen puts v in the middle of the kitchen screen: a box with a live
// mark that blinks and a clock. Empty lines above and below v fill it up
// to rows lines, so every screen has the same height.
func screen(v pterm.Viewer, rows, frame int, clock time.Time) pterm.Viewer {
	space := rows - lines(v)

	content := make([]any, 0, rows)
	for range space / 2 {
		content = append(content, "")
	}

	content = append(content, v)
	for range space - space/2 {
		content = append(content, "")
	}

	live := paint(pterm.ToneSuccess, "●")
	if frame%2 == 1 {
		live = pterm.Faint("●")
	}

	return pterm.NewBox(pterm.NewStack(content...).WithAlign(pterm.AlignCenter)).
		WithTitle("brewctl kitchen").
		WithFooter(live+" live · "+clock.Format("15:04")).
		WithPadding(1, 2).
		WithExpand(true).
		WithWidth(kitchenCols)
}

// supplies is the dashboard of the kitchen at frame i: two meters that fill
// up and a sparkline of the orders.
func supplies(i int) pterm.Viewer {
	beans := 0.18 + float64(i)*0.03
	milk := 0.40 + float64(i)*0.04

	// The sparkline shows the last 16 values. Each frame adds one value
	// at the end.
	orders := []float64{3, 4, 4, 6, 5, 7, 9, 8, 6, 5, 7, 8, 11, 13, 12, 10}
	for n := range i + 1 {
		orders = append(orders[1:], float64(9+n%5*2))
	}

	// A meter turns to the warning tone at 75% and to the danger tone at
	// 90% here.
	return pterm.NewStack(
		pterm.NewKeyValue([]pterm.Pair{
			{Key: "Beans", Value: pterm.NewMeter(beans, 1).WithWarningAt(0.75).WithDangerAt(0.9), Hint: fmt.Sprintf("%.1f of 2 kg", beans*2)},
			{Key: "Oat milk", Value: pterm.NewMeter(milk, 1).WithWarningAt(0.75).WithDangerAt(0.9), Hint: fmt.Sprintf("%.1f of 4 l", milk*4)},
			{Key: "Orders", Value: pterm.NewSparkline(orders).WithValue(fmt.Sprintf("%.0f/min", orders[len(orders)-1]))},
		}),
		"",
		pterm.NewKeyHints([]pterm.Pair{
			{Key: "ctrl+c", Value: "quit"},
			{Value: fmt.Sprintf("refill in %ds", (14-i)/2)},
		}),
	)
}

// ordersToday is the bar chart at frame i of 16: yesterday is complete,
// and the bars of today grow as the day goes on.
func ordersToday(i int) pterm.Viewer {
	// The bars grow fast first and slow at the end.
	t := float64(i) / 15
	grown := 1 - (1-t)*(1-t)*(1-t)

	today := []float64{1284, 906, 771, 2417}
	for n := range today {
		today[n] = math.Round(today[n] * grown)
	}

	// A grouped chart compares series label by label, one bar of each
	// series for each office.
	return pterm.NewBarChartFromSeries(
		[]string{"Berlin", "Lisbon", "Nairobi", "Remote"},
		[]pterm.Series{
			{Label: "Yesterday", Values: []float64{1310, 1022, 640, 2290}},
			{Label: "Today", Values: today, Tone: crema},
		},
	).WithVertical(true).WithHeight(8).WithValues(true)
}

var weekdays = []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday"}

// beansThisWeek is the pie chart at frame i: the beans from Monday up to
// weekdays[i]. Each day adds its kilos, so the slices change size.
func beansThisWeek(i int) pterm.Viewer {
	days := [][]float64{
		// Kenya AA, Yirgacheffe, Santos, Decaf
		{9, 3, 6, 1},
		{8, 7, 4, 2},
		{9, 6, 3, 2},
		{7, 6, 3, 3},
		{8, 5, 3, 5},
	}

	sum := make([]float64, 4)

	for _, day := range days[:i+1] {
		for n, kg := range day {
			sum[n] += kg
		}
	}

	span := "Monday"
	if i > 0 {
		span = "Monday to " + weekdays[i]
	}

	return pterm.NewStack(
		pterm.NewPieChart([]pterm.DataPoint{
			{Label: "Kenya AA", Value: sum[0]},
			{Label: "Yirgacheffe", Value: sum[1]},
			{Label: "Santos", Value: sum[2]},
			{Label: "Decaf", Value: sum[3]},
		}),
		"",
		pterm.Muted(span),
	)
}

// busyHours is the heatmap at frame i: one row for each day up to
// weekdays[i], one column for each hour. The values are cups. The heatmap
// scales them between the smallest and the largest value itself.
func busyHours(i int) pterm.Viewer {
	cups := [][]float64{
		{9, 14, 6, 4, 3, 11, 8, 4, 2},
		{8, 12, 7, 5, 4, 13, 9, 5, 2},
		{7, 13, 6, 5, 3, 12, 7, 4, 3},
		{8, 15, 8, 6, 5, 14, 9, 5, 2},
		{4, 9, 5, 4, 2, 6, 3, 1, 0},
	}

	days := make([]string, 0, i+1)
	for _, day := range weekdays[:i+1] {
		days = append(days, day[:3])
	}

	return pterm.NewHeatmap(cups[:i+1]).WithAxes(
		[]string{"8", "9", "10", "11", "12", "13", "14", "15", "16"},
		days,
	).WithUnit("cups")
}
