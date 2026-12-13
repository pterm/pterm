package pterm_test

import "github.com/pterm/pterm"

func ExampleBarChart() {
	pterm.NewBarChart([]pterm.DataPoint{
		{Label: "eu-central-1", Value: 1284},
		{Label: "us-east-1", Value: 842},
		{Label: "ap-south-1", Value: 311, Tone: pterm.ToneWarning},
	}).Render()

	// Output:
	// eu-central-1   ▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄  1,284
	// us-east-1      ▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄  842
	// ap-south-1     ▄▄▄▄▄▄▄▄▄▄▄▄▄▄  311
}

func ExampleBarChart_negative() {
	// Negative values grow from the zero line to the left.
	pterm.NewBarChart([]pterm.DataPoint{
		{Label: "Jan", Value: 12},
		{Label: "Feb", Value: -7},
		{Label: "Mar", Value: 4.5},
	}).WithWidth(40).Render()

	// Output:
	// Jan              ▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄  12
	// Feb   ▄▄▄▄▄▄▄▄▄▄▄  -7
	// Mar              ▄▄▄▄▄▄▄  4.5
}

func ExampleBarChart_grouped() {
	// Without colors the series differ by the shade of their bars.
	pterm.NewBarChartFromSeries([]string{"Q1", "Q2"}, []pterm.Series{
		{Label: "2025", Values: []float64{3.1, 4.0}},
		{Label: "2026", Values: []float64{4.2, 4.8}},
	}).WithWidth(40).Render()

	// Output:
	//      █ 2025   ▓ 2026
	//
	// Q1   ███████████████████  3.1
	//      ▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓  4.2
	//
	// Q2   █████████████████████████  4
	//      ▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓  4.8
}

func ExampleBarChart_vertical() {
	pterm.NewBarChart([]pterm.DataPoint{
		{Label: "Mon", Value: 12},
		{Label: "Tue", Value: 7},
		{Label: "Wed", Value: 9},
	}).WithVertical(true).WithHeight(6).Render()

	// Output:
	//   12
	// █████           9
	// █████    7    ▄▄▄▄▄
	// █████  ▄▄▄▄▄  █████
	// █████  █████  █████
	// █████  █████  █████
	// █████  █████  █████
	//  Mon    Tue    Wed
}

func ExampleNewBarChartFromSeries() {
	quarters := []string{"Q1", "Q2", "Q3", "Q4"}

	chart := pterm.NewBarChartFromSeries(quarters, []pterm.Series{
		{Label: "2025", Values: []float64{3.1, 4.0, 4.4, 5.2}},
		{Label: "2026", Values: []float64{4.2, 4.8, 6.1, 7.5}},
	})

	pterm.NewSection("Revenue", chart).WithHint("million EUR").Render()

	// Output:
	// Revenue  million EUR
	//        █ 2025   ▓ 2026
	//
	//   Q1   ████████████████████████████  3.1
	//        ▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓  4.2
	//
	//   Q2   ████████████████████████████████████  4
	//        ▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓  4.8
	//
	//   Q3   ████████████████████████████████████████  4.4
	//        ▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓  6.1
	//
	//   Q4   ███████████████████████████████████████████████  5.2
	//        ▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓  7.5
}

func ExamplePieChart() {
	pterm.NewPieChart([]pterm.DataPoint{
		{Label: "Go", Value: 62},
		{Label: "Shell", Value: 23},
		{Label: "Other", Value: 15},
	}).Render()

	// On an output without colors, as here, the slices print as bars.
	// With colors the chart is a disc with the legend beside it.

	// Output:
	// Go      ▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄  62%
	// Shell   ▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄  23%
	// Other   ▄▄▄▄▄▄▄▄▄▄  15%
}

func ExampleMeter() {
	used, total := 2.1, 6.2

	// The fill turns to the warning tone at 75 percent and to the danger
	// tone at 90.
	pterm.NewMeter(used, total).
		WithLabel("Disk").
		WithWarningAt(0.75).
		WithDangerAt(0.9).
		WithHint("2.1 of 6.2 GB").
		Render()

	// Output:
	// Disk   ▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁   34%  2.1 of 6.2 GB
}

func ExampleMeter_WithBarWidth() {
	// Where the line does not fit, the bar shrinks down to 8 cells, then
	// the hint goes.
	meter := pterm.NewMeter(13, 16).WithLabel("Memory").WithHint("13 of 16 GB").WithBarWidth(10)

	meter.Render()
	pterm.Default().WithWidth(26).Println(meter)

	// Output:
	// Memory   ▄▄▄▄▄▄▄▄▁▁   81%  13 of 16 GB
	// Memory   ▄▄▄▄▄▄▄▄▁▁   81%
}

func ExampleMeter_aligned() {
	// Meters as the values of a key-value list line up under each other.
	pterm.NewKeyValue([]pterm.Pair{
		{Key: "Disk", Value: pterm.NewMeter(2.1, 6.2), Hint: "2.1 of 6.2 GB"},
		{Key: "Memory", Value: pterm.NewMeter(11, 16), Hint: "11 of 16 GB"},
	}).Render()

	// Output:
	// Disk     ▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁   34%  2.1 of 6.2 GB
	// Memory   ▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁   69%  11 of 16 GB
}

func ExampleSparkline() {
	latency := []float64{2, 3, 3, 4, 5, 6, 7, 8, 7, 6, 5, 4, 3, 2, 2, 1}

	pterm.NewSparkline(latency).
		WithLabel("Latency").
		WithValue("42 ms").
		WithHint("p95, last 24 hours").
		Render()

	// Output:
	// Latency   ▃▄▄▅▅▆▇█▇▆▅▅▄▃▃▂  42 ms  p95, last 24 hours
}

func ExampleSparkline_WithWarningAt() {
	cores := []float64{12, 9, 15, 96, 14, 18, 81, 10}

	// A fixed scale from 0 to 100 percent, and each column toned by its
	// own level.
	pterm.NewSparkline(cores).
		WithLabel("CPU").
		WithScale(0, 100).
		WithWarningAt(0.75).
		WithDangerAt(0.9).
		WithValue("10%").
		Render()

	// Output:
	// CPU   ▂▂▂█▂▂▇▂  10%
}

func ExampleHeatmap() {
	data := [][]float64{
		{0.9, 0.2, 0.7},
		{0.1, 0.8, 0.3},
	}

	pterm.NewHeatmap(data).
		WithAxes([]string{"Mon", "Tue", "Wed"}, []string{"00-12", "12-24"}).
		WithUnit("requests/s").
		Render()

	// Without colors, as here, the height of a tile carries its value.

	// Output:
	//         Mon Tue Wed
	// 00-12   ███ ▁▁▁ ▆▆▆
	// 12-24   ▁▁▁ ███ ▂▂▂
	//
	//         0.1 ▁▁▁▂▂▂▄▄▄▆▆▆███ 0.9 requests/s
}

func ExampleHeatmap_WithValues() {
	builds := [][]float64{
		{12, 4, 0},
		{31, 18, 7},
	}

	// The numbers print in place of the tiles, in the color of their tile.
	pterm.NewHeatmap(builds).
		WithAxes([]string{"api", "web", "docs"}, []string{"main", "release"}).
		WithValues(true).
		WithLegend(false).
		Render()

	// Output:
	//            api  web docs
	// main        12    4    0
	// release     31   18    7
}

func ExampleBigText() {
	// Each big letter takes the color of the character it stands for.
	pterm.NewBigText(pterm.Accent("P") + pterm.Primary("Term")).Render()

	// Output:
	// ████████    ██████████  ██████████  ████████    ██      ██
	// ██      ██      ██      ██          ██      ██  ████  ████
	// ████████        ██      ████████    ████████    ██  ██  ██
	// ██              ██      ██          ██    ██    ██      ██
	// ██              ██      ██████████  ██      ██  ██      ██
}

func ExampleBigText_wrapped() {
	// Where the letters do not fit, the text breaks between words.
	pterm.NewBigText("Deploy done").Render()

	// Output:
	// ████████    ██████████  ████████    ██            ██████    ██      ██
	// ██      ██  ██          ██      ██  ██          ██      ██    ██  ██
	// ██      ██  ████████    ████████    ██          ██      ██      ██
	// ██      ██  ██          ██          ██          ██      ██      ██
	// ████████    ██████████  ██          ██████████    ██████        ██
	//
	// ████████      ██████    ██      ██  ██████████
	// ██      ██  ██      ██  ████    ██  ██
	// ██      ██  ██      ██  ██  ██  ██  ████████
	// ██      ██  ██      ██  ██    ████  ██
	// ████████      ██████    ██      ██  ██████████
}

func ExampleHeatmap_WithGradient() {
	data := [][]float64{{1, 4, 9}, {2, 6, 3}}

	// From green over yellow to red.
	pterm.NewHeatmap(data).
		WithGradient(pterm.ToneSuccess, pterm.ToneWarning, pterm.ToneDanger).
		Render()

	// Output:
	// ▁▁▁ ▂▂▂ ███
	// ▁▁▁ ▆▆▆ ▂▂▂
	//
	// 1 ▁▁▁▂▂▂▄▄▄▆▆▆███ 9
}

func ExampleBigText_gradient() {
	// The gradient runs from the left edge to the right. Without colors,
	// as here, the letters print plain.
	pterm.NewBigText("Deploy").WithGradient(pterm.TonePrimary, pterm.ToneAccent).Render()

	// Output:
	// ████████    ██████████  ████████    ██            ██████    ██      ██
	// ██      ██  ██          ██      ██  ██          ██      ██    ██  ██
	// ██      ██  ████████    ████████    ██          ██      ██      ██
	// ██      ██  ██          ██          ██          ██      ██      ██
	// ████████    ██████████  ██          ██████████    ██████        ██
}
