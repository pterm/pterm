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
