package pterm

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
