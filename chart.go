//nolint:revive // stub bodies leave their parameters unused; remove with the implementation
package pterm

import "io"

// A DataPoint is one labeled value of a chart. [BarChart] and [PieChart]
// take data points.
//
//	pterm.DataPoint{Label: "eu-central-1", Value: 1284}
//
// The zero DataPoint is a value of 0 without a label.
type DataPoint struct {
	// Label names the value.
	Label string

	// Value is the number to plot.
	Value float64

	// Tone is the color of the bar or slice. With the zero value,
	// [ToneDefault], the chart picks one: [TonePrimary] for every bar, and
	// a tone of its own for each slice of a pie.
	Tone Tone
}

// A Series is one named row of values in a grouped [BarChart], such as one
// year in a comparison of years.
//
//	pterm.Series{Label: "2026", Values: []float64{1284, 842, 311}}
//
// The zero Series has no values and draws no bars.
type Series struct {
	// Label names the series in the legend.
	Label string

	// Values holds one value for each label of the chart. A missing value
	// draws no bar; values past the last label are ignored.
	Values []float64

	// Tone is the color of the bars of this series. With the zero value,
	// [ToneDefault], the chart gives each series a tone of its own,
	// starting with [TonePrimary].
	Tone Tone
}

// A BarChart plots values as bars, as in a histogram: one line per value,
// with its label in front and its value behind.
//
//	eu-central-1   ▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄  1,284
//	us-east-1      ▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄  842
//	ap-south-1     ▄▄▄▄▄▄▄  311
//
// The longest bar fills the width, 80 columns at most, and a value above
// zero gets at least one cell. Negative values grow from the zero line in
// the other direction. [BarChart.WithVertical] turns the bars upright.
//
// A chart has no title of its own. Put it under a [Section].
//
// The zero BarChart has no bars and prints nothing.
type BarChart struct {
	points []DataPoint
}

// NewBarChart returns a chart with one bar for each point. A value that is
// not a number (NaN) or infinite draws no bar.
//
//	pterm.NewBarChart([]pterm.DataPoint{
//		{Label: "eu-central-1", Value: 1284},
//		{Label: "us-east-1", Value: 842},
//	}).Render()
//
// [BarChart.WithVertical] turns the bars upright.
func NewBarChart(points []DataPoint) BarChart {
	return BarChart{points: points}
}

// NewBarChartFromSeries returns a grouped chart: one group of bars for each
// label, with one bar from each series in it, under a legend that names
// the series. Without colors the series differ by the shade of their bars.
//
//	pterm.NewBarChartFromSeries(
//		[]string{"Q1", "Q2"},
//		[]pterm.Series{
//			{Label: "2025", Values: []float64{311, 420}},
//			{Label: "2026", Values: []float64{842, 1284}},
//		},
//	).Render()
func NewBarChartFromSeries(labels []string, series []Series) BarChart {
	return BarChart{}
}

// WithVertical returns a copy of the chart that draws its bars upright when
// on is true, with each value above its bar and each label below. The
// default is false: bars run from left to right.
func (bc BarChart) WithVertical(on bool) BarChart {
	return bc
}

// WithValues returns a copy of the chart that prints each value at its bar
// when on is true, which is the default.
func (bc BarChart) WithValues(on bool) BarChart {
	return bc
}

// WithLegend returns a copy of the chart with its legend switched on or
// off. By default a grouped chart shows a legend and a plain one does not.
func (bc BarChart) WithLegend(on bool) BarChart {
	return bc
}

// WithHeight returns a copy of the chart whose upright bars are rows
// terminal rows high at most. It has an effect only together with
// [BarChart.WithVertical]. The default is 8.
func (bc BarChart) WithHeight(rows int) BarChart {
	return bc
}

// WithWidth returns a copy of the chart that fits into columns terminal
// columns instead of the width it is given. The default is 0: the width it
// is given, 80 columns at most.
func (bc BarChart) WithWidth(columns int) BarChart {
	return bc
}

// Render prints the chart on the default output. See "Printing" in the package doc.
func (bc BarChart) Render() {}

// String returns what Render would print. See "Printing" in the package doc.
func (bc BarChart) String() string {
	return ""
}

// View returns the chart laid out for c. It makes BarChart a [Viewer].
func (bc BarChart) View(c Canvas) string {
	return ""
}

// WriteTo writes the chart to w. See "Printing" in the package doc.
func (bc BarChart) WriteTo(w io.Writer) (int64, error) {
	return 0, nil
}

// A PieChart plots values as shares of a disc, 16 columns wide and 8 rows
// high, with a legend beside it that lists each label and its share. The
// slices start at twelve o'clock and run clockwise in the order of the
// points.
//
// A disc needs colors to tell its slices apart. On an output without colors
// or with ASCII glyphs the chart prints one bar per slice instead: label,
// bar, percentage.
//
// The zero PieChart has no slices and prints nothing.
type PieChart struct {
	points []DataPoint
}

// NewPieChart returns a chart with one slice for each point. Points with a
// value of zero or less, or one that is not a finite number, get no slice.
//
//	pterm.NewPieChart([]pterm.DataPoint{
//		{Label: "Go", Value: 62},
//		{Label: "Shell", Value: 38},
//	}).Render()
func NewPieChart(points []DataPoint) PieChart {
	return PieChart{points: points}
}

// WithLegend returns a copy of the chart with its legend switched on or
// off. The default is on.
func (pc PieChart) WithLegend(on bool) PieChart {
	return pc
}

// WithHeight returns a copy of the chart whose disc is rows terminal rows
// high and twice as many columns wide. The default is 8.
func (pc PieChart) WithHeight(rows int) PieChart {
	return pc
}

// Render prints the chart on the default output. See "Printing" in the package doc.
func (pc PieChart) Render() {}

// String returns what Render would print. See "Printing" in the package doc.
func (pc PieChart) String() string {
	return ""
}

// View returns the chart laid out for c. It makes PieChart a [Viewer].
func (pc PieChart) View(c Canvas) string {
	return ""
}

// WriteTo writes the chart to w. See "Printing" in the package doc.
func (pc PieChart) WriteTo(w io.Writer) (int64, error) {
	return 0, nil
}

// A Sparkline shows a series of values as one line of small columns, a
// trend line, with an optional label in front and the latest value and a
// hint behind.
//
//	Latency   ▂▃▃▄▅▆▇█▇▆▅▄▃▂▂▁  42 ms  p95, last 24 hours
//
// The zero Sparkline has no values and prints an empty line.
type Sparkline struct {
	values []float64
}

// NewSparkline returns a sparkline of values in [ToneAccent], one column
// each, scaled from zero to the largest value. The smallest column is
// still drawn, so every value shows. A value that is not a finite number
// leaves a gap. When there are more values than columns, the latest ones
// are shown.
//
//	pterm.NewSparkline(latencies).WithLabel("Latency").WithValue("42 ms").Render()
func NewSparkline(values []float64) Sparkline {
	return Sparkline{values: values}
}

// WithLabel returns a copy of the sparkline with label in front of the
// line, in [ToneMuted].
func (s Sparkline) WithLabel(label string) Sparkline {
	return s
}

// WithValue returns a copy of the sparkline that prints text two spaces
// behind the line, in the default color. Use it for the latest value with
// its unit.
func (s Sparkline) WithValue(text string) Sparkline {
	return s
}

// WithHint returns a copy of the sparkline that prints hint in the faint
// tone, two spaces behind the line and its value.
func (s Sparkline) WithHint(hint string) Sparkline {
	return s
}

// WithTone returns a copy of the sparkline drawn in the color tone.
func (s Sparkline) WithTone(tone Tone) Sparkline {
	return s
}

// WithScale returns a copy of the sparkline that scales its columns from
// low to high instead of from zero to its largest value. Values outside
// are drawn as the smallest or the tallest column. Use a fixed scale to
// compare several sparklines. A high that is not above low restores the
// default.
func (s Sparkline) WithScale(low, high float64) Sparkline {
	return s
}

// WithWarningAt returns a copy of the sparkline that draws a column in
// [ToneWarning] when its value reaches ratio or more. The ratio is a
// fraction of the scale: 0.8 means 80 percent of the way from its low end
// to its high end.
func (s Sparkline) WithWarningAt(ratio float64) Sparkline {
	return s
}

// WithDangerAt returns a copy of the sparkline that draws a column in
// [ToneDanger] when its value reaches ratio or more, a fraction of the
// scale like in [Sparkline.WithWarningAt]. It is checked before the
// warning ratio.
func (s Sparkline) WithDangerAt(ratio float64) Sparkline {
	return s
}

// Render prints the sparkline on the default output. See "Printing" in the package doc.
func (s Sparkline) Render() {}

// String returns what Render would print. See "Printing" in the package doc.
func (s Sparkline) String() string {
	return ""
}

// View returns the sparkline laid out for c. It makes Sparkline a [Viewer].
func (s Sparkline) View(c Canvas) string {
	return ""
}

// WriteTo writes the sparkline to w. See "Printing" in the package doc.
func (s Sparkline) WriteTo(w io.Writer) (int64, error) {
	return 0, nil
}
