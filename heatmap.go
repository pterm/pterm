package pterm

import (
	"io"
	"math"
	"strings"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/chart"
	"github.com/pterm/pterm/internal/layout"
)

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
// Where the heatmap gets less width than it needs, the tiles narrow down
// to one column, then the row labels are cut. A tile is as wide as the
// widest column label, three columns at least. Column labels wider than
// their tiles thin out: every second, every third label stands, so that
// each one stays whole. The legend loses its unit, then narrows, and then
// goes.
//
// The zero Heatmap has no data and prints nothing.
type Heatmap struct {
	data [][]float64

	x, y []string

	stops []Tone

	values, hideLegend bool

	unit string
}

// heatSteps is the number of colors, or heights, a heatmap tells apart.
const heatSteps = 5

// tileWidth is the width of a tile that nothing widens.
const tileWidth = 3

// NewHeatmap returns a heatmap of data, a slice of rows. Its colors are
// five steps of [TonePrimary]. Rows may differ in length; missing cells
// stay empty, and so do values that are not finite numbers. The heatmap
// reads data when it renders and does not copy it.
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
// Labels past the last column or row are ignored.
func (h Heatmap) WithAxes(x, y []string) Heatmap {
	h.x, h.y = x, y

	return h
}

// WithGradient returns a copy of the heatmap whose colors run from the
// tone from at the lowest value to the tone to at the highest, through
// any further tones given after them: WithGradient(a, b, c) runs from a
// through b to c. Use [FixedTone] for colors that do not follow the theme.
// With 16 colors a tile takes the tone nearest to its value.
//
//	h = h.WithGradient(pterm.ToneSuccess, pterm.ToneWarning, pterm.ToneDanger)
func (h Heatmap) WithGradient(from, to Tone, more ...Tone) Heatmap {
	h.stops = newGradient(from, to, more).stops

	return h
}

// WithValues returns a copy of the heatmap that prints each number in
// place of its tile, in the color of the tile, when on is true. The
// default is false.
func (h Heatmap) WithValues(on bool) Heatmap {
	h.values = on

	return h
}

// WithLegend returns a copy of the heatmap with the legend switched on or
// off. The legend shows the color scale between the lowest and the highest
// value. The default is on.
func (h Heatmap) WithLegend(on bool) Heatmap {
	h.hideLegend = !on

	return h
}

// WithUnit returns a copy of the heatmap whose legend names what the
// values measure, behind the highest value: "requests/s".
func (h Heatmap) WithUnit(unit string) Heatmap {
	h.unit = unit

	return h
}

// Render prints the heatmap on the default output. See "Printing" in the package doc.
func (h Heatmap) Render() {
	render(h)
}

// String returns what Render would print. See "Printing" in the package doc.
func (h Heatmap) String() string {
	return sprint(h)
}

// View returns the heatmap laid out for c. It makes Heatmap a [Viewer].
func (h Heatmap) View(c Canvas) string {
	columns := 0
	for _, row := range h.data {
		columns = max(columns, len(row))
	}

	if columns == 0 {
		return ""
	}

	lk := c.lk()
	m := heatDrawing{c: c, h: h, columns: columns, values: h.values}

	for i := range min(len(h.x), columns) {
		m.heads = append(m.heads, lk.cleanLine(h.x[i]))
	}

	for i := range min(len(h.y), len(h.data)) {
		m.labels = append(m.labels, lk.cleanLine(h.y[i]))
	}

	var all []float64
	for _, row := range h.data {
		all = append(all, row...)
	}

	m.lo, m.hi, m.any = chart.Extent(all)
	m.tones = h.tones(c)

	return c.lk().laid(clip(c, m.draw(c.Width()), c.Width()))
}

// WriteTo writes the heatmap to w. See "Printing" in the package doc.
func (h Heatmap) WriteTo(w io.Writer) (int64, error) {
	return writeTo(h, w)
}

// tones returns the tone of each step of the heatmap on c, lowest first.
func (h Heatmap) tones(c Canvas) [heatSteps]Tone {
	var tones [heatSteps]Tone

	if len(h.stops) > 0 {
		g := gradient{stops: h.stops}
		for i := range tones {
			tones[i] = g.at(c, float64(i)/(heatSteps-1))
		}

		return tones
	}

	if !c.lk().blends() {
		for i := range tones {
			tones[i] = TonePrimary
		}

		return tones
	}

	return primaryRamp(c)
}

// primaryRamp returns the five steps of [TonePrimary] on c, lowest first,
// see [Theme.heatRamp].
func primaryRamp(c Canvas) [heatSteps]Tone {
	lk := c.lk()

	var tones [heatSteps]Tone
	for i, col := range lk.theme.heatRamp(lk.dark, lk.ansi) {
		tones[i] = FixedTone(col)
	}

	return tones
}

// heatDrawing is a heatmap with its text cleaned and its tones chosen:
// what is left is the layout.
type heatDrawing struct {
	c Canvas
	h Heatmap

	columns       int
	heads, labels []string
	lo, hi        float64
	any, values   bool
	tones         [heatSteps]Tone
}

// tile returns the tile of value v, width cells wide, or nothing for a
// value that is not a finite number.
func (m heatDrawing) tile(v float64, width int) string {
	if !chart.Finite(v) {
		return ""
	}

	step, _ := chart.Bin(v, m.lo, m.hi, heatSteps)

	return m.step(step, width)
}

// step returns a tile of the step, width cells wide: in its color where
// the output shows the ramp, with the height of the step where it does
// not.
func (m heatDrawing) step(step, width int) string {
	b := blocksOf(m.c)

	glyph := b.fill
	if !m.c.lk().blends() {
		glyph = b.heights[step]
	}

	return m.c.Sprint(m.tones[step], strings.Repeat(glyph, width))
}

// number returns value v as a heatmap with values prints it: in the color
// of its tile, except the two lowest steps of the ramp of the theme, which
// are too close to the background for text and take [ToneMuted].
func (m heatDrawing) number(v float64) string {
	if !chart.Finite(v) {
		return ""
	}

	step, _ := chart.Bin(v, m.lo, m.hi, heatSteps)

	tone := m.tones[step]
	if len(m.h.stops) == 0 && m.c.lk().blends() && step < 2 {
		tone = ToneMuted
	}

	return m.c.Sprint(tone, chart.Format(v))
}

// draw returns the heatmap fitted into width cells: tiles narrow first,
// numbers give way to tiles, and then the row labels are cut. A width of
// 0 fits nothing.
func (m heatDrawing) draw(width int) string {
	c := m.c
	ruler := c.lk().ruler

	tile := tileWidth
	for _, head := range m.heads {
		tile = max(tile, ruler.Width(head))
	}

	if m.values {
		for _, row := range m.h.data {
			for _, v := range row {
				if chart.Finite(v) {
					tile = max(tile, ruler.Width(chart.Format(v)))
				}
			}
		}
	}

	labelWidth := 0
	for _, label := range m.labels {
		labelWidth = max(labelWidth, ruler.Width(label))
	}

	gap := c.Space(SpaceColumnGap)
	lead := func() int {
		if labelWidth == 0 {
			return 0
		}

		return labelWidth + gap
	}

	grid := func() int { return m.columns*tile + m.columns - 1 }

	if width > 0 && lead()+grid() > width {
		// Numbers cannot narrow; tiles can.
		if m.values {
			m.values = false
			tile = tileWidth
		}

		tile = max(min(tile, (width-lead()+1)/m.columns-1), 1)

		if labelWidth > 0 && lead()+grid() > width {
			labelWidth = max(width-gap-grid(), 1+c.Cells(c.Glyph(GlyphEllipsis)))
		}
	}

	indent := strings.Repeat(" ", lead())

	var out []string

	if heads := m.headLine(tile, width-lead()); heads != "" {
		out = append(out, layout.TrimRight(indent+heads))
	}

	for i, row := range m.h.data {
		var b strings.Builder

		if labelWidth > 0 {
			label := ""
			if i < len(m.labels) {
				// An ellipsis would take half of a label cut to two cells.
				label = c.Sprint(ToneMuted, ruler.Slice(m.labels[i], 0, labelWidth))
			}

			b.WriteString(ruler.Pad(label, labelWidth, layout.Start) + strings.Repeat(" ", gap))
		}

		for j := range m.columns {
			if j > 0 {
				b.WriteByte(' ')
			}

			var cell string

			switch {
			case j >= len(row):
			case m.values:
				cell = ruler.Pad(m.number(row[j]), tile, layout.End)
			default:
				cell = m.tile(row[j], tile)
			}

			b.WriteString(ruler.Pad(cell, tile, layout.Start))
		}

		out = append(out, layout.TrimRight(b.String()))
	}

	// Rows of cells that are no number are empty lines, and an empty line
	// neither leads nor ends a heatmap.
	for len(out) > 0 && out[0] == "" {
		out = out[1:]
	}

	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}

	if !m.h.hideLegend && m.any {
		// The legend stands under the tiles, or at the left edge where
		// it does not fit there.
		legend := ""
		if room := width - lead(); width <= 0 || room > 0 {
			legend = m.legend(room)
		}

		if legend != "" {
			out = append(out, "", indent+legend)
		} else if legend = m.legend(width); legend != "" {
			out = append(out, "", legend)
		}
	}

	return strings.Join(out, "\n")
}

// headLine returns the line of column labels over tiles tile cells wide,
// or nothing. A label stands at the left edge of its tile, and right-aligned
// over numbers. Where labels are wider than their tiles, only every second,
// every third label stands, the fewest gaps with which each one fits
// before the next. A label is never cut: one that does not end within room
// cells, where the grid is cut, goes. A room of 0 or less cuts nothing.
func (m heatDrawing) headLine(tile, room int) string {
	c := m.c
	ruler := c.lk().ruler

	if len(m.heads) == 0 {
		return ""
	}

	// span returns the cells that k tiles from column i on offer a label,
	// one space before the next label kept.
	span := func(i, k int) int {
		return min(k, m.columns-i)*(tile+1) - 1
	}

	stride := 0

	for k := 1; k <= m.columns && stride == 0; k++ {
		stride = k

		for i := 0; i < len(m.heads); i += k {
			if ruler.Width(m.heads[i]) > span(i, k) {
				stride = 0

				break
			}
		}
	}

	if stride == 0 {
		return ""
	}

	align := layout.Start
	if m.values {
		align = layout.End
	}

	var b strings.Builder

	for i := 0; i < len(m.heads); i += stride {
		width := span(i, stride)
		if stride == 1 {
			width = tile
		}

		head := ruler.Pad(c.Sprint(ToneFaint, m.heads[i]), width, align)

		start := i * (tile + 1)
		if room > 0 && start+ruler.Width(layout.TrimRight(head)) > room {
			break
		}

		if i > 0 {
			b.WriteByte(' ')
		}

		b.WriteString(head)
	}

	return b.String()
}

// legend returns the scale of the heatmap: the lowest value, the five
// steps and the highest value with the unit, in the faint tone, fitted
// into width cells. Where it does not fit, the unit goes first, then the
// steps narrow down to one column each, and then the legend goes: a value
// is printed whole or not at all. A width of 0 fits nothing.
func (m heatDrawing) legend(width int) string {
	c := m.c

	low, high := chart.Format(m.lo), chart.Format(m.hi)

	unit := ""
	if m.h.unit != "" {
		unit = " " + c.lk().cleanLine(m.h.unit)
	}

	for _, step := range []int{tileWidth, tileWidth, 2, 1} {
		need := c.Cells(low) + 1 + heatSteps*step + 1 + c.Cells(high) + c.Cells(unit)
		if width <= 0 || need <= width {
			var b strings.Builder

			b.WriteString(c.Sprint(ToneFaint, low) + " ")

			for s := range heatSteps {
				b.WriteString(m.step(s, step))
			}

			b.WriteString(" " + c.Sprint(ToneFaint, high+unit))

			return b.String()
		}

		unit = ""
	}

	return ""
}

// toneColor returns the color of tone on the theme of c, at full depth:
// the color a gradient blends, before the output reduces it.
func toneColor(c Canvas, t Tone) color.Color {
	if t.role == roleNone {
		return t.fixed
	}

	lk := c.lk()

	return lk.theme.color(t.role, lk.dark, lk.ansi)
}

// A gradient is a color scale through two or more tones, spaced evenly.
// The zero gradient is the default foreground everywhere.
type gradient struct {
	stops []Tone
}

// newGradient returns the gradient from from to to through more.
func newGradient(from, to Tone, more []Tone) gradient {
	stops := make([]Tone, 0, 2+len(more))

	return gradient{stops: append(append(stops, from, to), more...)}
}

// at returns the tone at position t of the gradient on c, where 0 is the
// first stop and 1 the last. On an output with few colors there is nothing
// between the stops, so the gradient takes the stop nearest to t.
func (g gradient) at(c Canvas, t float64) Tone {
	n := len(g.stops)

	switch n {
	case 0:
		return ToneDefault
	case 1:
		return g.stops[0]
	}

	t = min(max(t, 0), 1)

	if !c.lk().blends() {
		return g.stops[int(math.Round(t*float64(n-1)))]
	}

	colors := make([]color.Color, n)
	for i, stop := range g.stops {
		colors[i] = toneColor(c, stop)
	}

	return FixedTone(color.NewGradient(colors...).At(t))
}
