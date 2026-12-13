//nolint:revive // stub bodies leave their parameters unused; remove with the implementation
package pterm

import "io"

// A Heatmap shows a grid of numbers as colored tiles, from the lowest
// value in the faintest color to the highest in the strongest, with a
// legend below.
//
//	        Mon Tue Wed Thu
//	00-06   ▄▄▄ ▄▄▄ ▄▄▄ ▄▄▄
//	06-12   ▄▄▄ ▄▄▄ ▄▄▄ ▄▄▄
//
//	        0 ▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄ 48 requests/s
//
// With 16 colors or fewer the height of a tile carries its value instead
// of its color. A heatmap shows a pattern; exact values belong in a
// [Table].
//
// The zero Heatmap has no data and prints nothing.
type Heatmap struct {
	data [][]float64
}

// NewHeatmap returns a heatmap of data, a slice of rows. Its colors are
// five steps of [TonePrimary]. Rows may differ in length; missing cells
// stay empty, and so do values that are not finite numbers.
//
//	pterm.NewHeatmap(load).
//		WithAxes([]string{"Mon", "Tue"}, []string{"00-06", "06-12"}).
//		WithUnit("requests/s").
//		Render()
func NewHeatmap(data [][]float64) Heatmap {
	return Heatmap{data: data}
}

// WithAxes returns a copy of the heatmap with labels along its axes: x
// names the columns and y the rows. Pass nil to leave an axis unlabeled.
func (h Heatmap) WithAxes(x, y []string) Heatmap {
	return h
}

// WithGradient returns a copy of the heatmap whose colors run from the
// tone from at the lowest value to the tone to at the highest, through
// any further tones given after them: WithGradient(a, b, c) runs from a
// through b to c. Use [FixedTone] for colors that do not follow the theme.
//
//	h = h.WithGradient(pterm.ToneSuccess, pterm.ToneWarning, pterm.ToneDanger)
func (h Heatmap) WithGradient(from, to Tone, more ...Tone) Heatmap {
	return h
}

// WithValues returns a copy of the heatmap that prints each number in
// place of its tile, in the color of the tile, when on is true. The
// default is false.
func (h Heatmap) WithValues(on bool) Heatmap {
	return h
}

// WithLegend returns a copy of the heatmap with the legend switched on or
// off. The legend shows the color scale between the lowest and the highest
// value. The default is on.
func (h Heatmap) WithLegend(on bool) Heatmap {
	return h
}

// WithUnit returns a copy of the heatmap whose legend names what the
// values measure, behind the highest value: "requests/s".
func (h Heatmap) WithUnit(unit string) Heatmap {
	return h
}

// Render prints the heatmap on the default output. See "Printing" in the package doc.
func (h Heatmap) Render() {}

// String returns what Render would print. See "Printing" in the package doc.
func (h Heatmap) String() string {
	return ""
}

// View returns the heatmap laid out for c. It makes Heatmap a [Viewer].
func (h Heatmap) View(c Canvas) string {
	return ""
}

// WriteTo writes the heatmap to w. See "Printing" in the package doc.
func (h Heatmap) WriteTo(w io.Writer) (int64, error) {
	return 0, nil
}
