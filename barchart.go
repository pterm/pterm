package pterm

import (
	"io"
	"math"
	"strings"

	"github.com/pterm/pterm/internal/chart"
	"github.com/pterm/pterm/internal/layout"
)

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
// Where the chart gets less width than it needs, the bars shrink first,
// down to 8 cells, then the labels are cut, and then the bars shrink
// further. A value is printed whole or not at all: where not one cell of
// bar is left, the values go, and then the labels. Upright bars get
// narrower, down to one column, and lose their values when those no
// longer fit above them.
//
// A chart has no title of its own. Put it under a [Section].
//
// The zero BarChart has no bars and prints nothing.
type BarChart struct {
	points []DataPoint

	labels  []string
	series  []Series
	grouped bool

	vertical  bool
	hideValue bool

	legend, hasLegend bool

	height, width int
}

// NewBarChart returns a chart with one bar for each point. A value that is
// not a number (NaN) or infinite draws no bar. The chart reads points when
// it renders and does not copy them.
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
// the series. Where the colors of the output cannot tell the series apart,
// as without colors, the series differ by the shade of their bars.
//
//	pterm.NewBarChartFromSeries(
//		[]string{"Q1", "Q2"},
//		[]pterm.Series{
//			{Label: "2025", Values: []float64{311, 420}},
//			{Label: "2026", Values: []float64{842, 1284}},
//		},
//	).Render()
func NewBarChartFromSeries(labels []string, series []Series) BarChart {
	return BarChart{labels: labels, series: series, grouped: true}
}

// WithVertical returns a copy of the chart that draws its bars upright when
// on is true, with each value above its bar and each label below. The
// default is false: bars run from left to right.
func (bc BarChart) WithVertical(on bool) BarChart {
	bc.vertical = on

	return bc
}

// WithValues returns a copy of the chart that prints each value at its bar
// when on is true, which is the default.
func (bc BarChart) WithValues(on bool) BarChart {
	bc.hideValue = !on

	return bc
}

// WithLegend returns a copy of the chart with its legend switched on or
// off. By default a grouped chart shows a legend and a plain one does not.
// The legend of a plain chart names each bar.
func (bc BarChart) WithLegend(on bool) BarChart {
	bc.legend, bc.hasLegend = on, true

	return bc
}

// WithHeight returns a copy of the chart whose upright bars are rows
// terminal rows high at most. It has an effect only together with
// [BarChart.WithVertical]. The default is 8; 0 or less restores it. A
// height above 4096 rows counts as 4096.
func (bc BarChart) WithHeight(rows int) BarChart {
	bc.height = capped(rows)

	return bc
}

// WithWidth returns a copy of the chart that fits into columns terminal
// columns instead of the width it is given. It holds where that width is
// unknown, and never makes the chart wider than a known width. The default
// is 0: the width it is given, 80 columns at most. A width above 4096
// columns counts as 4096.
func (bc BarChart) WithWidth(columns int) BarChart {
	bc.width = capped(columns)

	return bc
}

// Render prints the chart on the default output. See "Printing" in the package doc.
func (bc BarChart) Render() {
	render(bc)
}

// String returns what Render would print. See "Printing" in the package doc.
func (bc BarChart) String() string {
	return sprint(bc)
}

// View returns the chart laid out for c. It makes BarChart a [Viewer].
func (bc BarChart) View(c Canvas) string {
	d := bc.drawing(c)
	if len(d.groups) == 0 {
		return ""
	}

	if bc.vertical {
		return c.lk().laid(clip(c, d.upright(bc.height, ownWidth(c, bc.width)), ownWidth(c, bc.width)))
	}

	budget := ownWidth(c, bc.width)
	if bc.width == 0 {
		budget = min(max(budget, 0), readingWidth)
		if budget == 0 {
			budget = readingWidth
		}
	}

	return c.lk().laid(clip(c, d.across(budget, ownWidth(c, bc.width) > 0), ownWidth(c, bc.width)))
}

// WriteTo writes the chart to w. See "Printing" in the package doc.
func (bc BarChart) WriteTo(w io.Writer) (int64, error) {
	return writeTo(bc, w)
}

// defaultChartHeight is the height of upright bars and of a pie disc that
// no option sets.
const defaultChartHeight = 8

// A bar is one value of a chart, ready to draw.
type bar struct {
	value float64

	// ok is false for a value that draws no bar: a missing one, NaN or an
	// infinity.
	ok bool

	// text is the value as the chart prints it.
	text string
}

// A barGroup is a label and its bars: one bar in a plain chart, one per
// series in a grouped one.
type barGroup struct {
	label string
	bars  []bar
}

// A legendEntry is one name in the legend of a chart, with its tone and
// the glyph of its swatch.
type legendEntry struct {
	name   string
	tone   Tone
	swatch string
}

// barDrawing is a chart with its text cleaned and its tones and fills
// chosen: what is left is the layout.
type barDrawing struct {
	c Canvas

	groups []barGroup

	// tones and fills hold the tone and the fill glyph of each bar of a
	// group, by its place in the group. A plain chart, whose groups hold a
	// single bar, gives each group its own tone instead, in groupTones.
	tones, groupTones []Tone
	fills             []string

	legend      []legendEntry
	values      bool
	lo, hi      float64
	hasNegative bool
	grouped     bool
}

// drawing returns the chart with its text cleaned, for c.
func (bc BarChart) drawing(c Canvas) barDrawing {
	lk := c.lk()
	b := blocksOf(c)
	d := barDrawing{c: c, values: !bc.hideValue, grouped: bc.grouped}

	newBar := func(v float64, present bool) bar {
		if !present || !chart.Finite(v) {
			return bar{}
		}

		return bar{value: v, ok: true, text: chart.Format(v)}
	}

	showLegend := bc.grouped
	if bc.hasLegend {
		showLegend = bc.legend
	}

	if bc.grouped {
		if len(bc.series) == 0 {
			return d
		}

		for i, s := range bc.series {
			d.tones = append(d.tones, seriesTone(s.Tone, i))
		}

		// Where the colors cannot tell the series apart, the shade of the
		// bars does, as it does in a legend without colors.
		shaded := !lk.distinct(d.tones)

		for i, s := range bc.series {
			fill, swatch := b.fill, c.Glyph(GlyphSwatch)
			if shaded {
				fill = b.shades[i%len(b.shades)]
				swatch = fill
			}

			d.fills = append(d.fills, fill)

			if showLegend {
				d.legend = append(d.legend, legendEntry{name: lk.cleanLine(s.Label), tone: d.tones[i], swatch: swatch})
			}
		}

		for j, label := range bc.labels {
			g := barGroup{label: lk.cleanLine(label)}

			for _, s := range bc.series {
				g.bars = append(g.bars, newBar(valueAt(s.Values, j)))
			}

			d.groups = append(d.groups, g)
		}
	} else {
		d.fills = []string{b.fill}

		for _, p := range bc.points {
			label := lk.cleanLine(p.Label)
			tone := seriesTone(p.Tone, 0)

			d.groups = append(d.groups, barGroup{label: label, bars: []bar{newBar(p.Value, true)}})
			d.groupTones = append(d.groupTones, tone)

			if showLegend {
				d.legend = append(d.legend, legendEntry{name: label, tone: tone, swatch: c.Glyph(GlyphSwatch)})
			}
		}
	}

	for _, g := range d.groups {
		for _, br := range g.bars {
			if br.ok {
				d.lo, d.hi = math.Min(d.lo, br.value), math.Max(d.hi, br.value)
			}
		}
	}

	d.hasNegative = d.lo < 0

	return d
}

// valueAt returns values[i] and whether there is one.
func valueAt(values []float64, i int) (float64, bool) {
	if i < 0 || i >= len(values) {
		return 0, false
	}

	return values[i], true
}

// tone returns the tone of bar i of group g.
func (d barDrawing) tone(g, i int) Tone {
	if d.grouped {
		return d.tones[i]
	}

	return d.groupTones[g]
}

// legendLines returns the legend as lines of entries three spaces apart,
// broken between entries where a line would be wider than width. A width
// of 0 breaks nothing.
func (d barDrawing) legendLines(width int) []string {
	c := d.c
	gap := strings.Repeat(" ", c.Space(SpaceColumnGap))

	var (
		lines []string
		line  string
	)

	for _, e := range d.legend {
		entry := c.Sprint(e.tone, e.swatch) + " " + c.Sprint(ToneMuted, e.name)

		switch {
		case line == "":
			line = entry
		case width > 0 && c.Cells(line+gap+entry) > width:
			lines = append(lines, line)
			line = entry
		default:
			line += gap + entry
		}
	}

	if line != "" {
		lines = append(lines, line)
	}

	return lines
}

// across returns the chart with bars from left to right, the longest bar
// filling budget cells. With fit it fits the chart into budget; without,
// on a width that is unknown, it cuts nothing and the bars keep
// minBarWidth cells.
func (d barDrawing) across(budget int, fit bool) string {
	c := d.c
	gap := c.Space(SpaceColumnGap)

	labelWidth, naturalLabels, valueWidth := 0, 0, 0

	for _, g := range d.groups {
		naturalLabels = max(naturalLabels, c.Cells(g.label))

		for _, br := range g.bars {
			valueWidth = max(valueWidth, c.Cells(br.text))
		}
	}

	values, labels := d.values && valueWidth > 0, naturalLabels > 0

	var lead, tail, room int

	// measure lays the line out for the parts that are shown. The bars
	// give way down to minBarWidth, then the labels, which keep one
	// character and the ellipsis, then the bars again.
	measure := func() {
		tail, lead, labelWidth = 0, 0, 0

		if values {
			tail = len(hintGap) + valueWidth
		}

		if labels {
			labelWidth = naturalLabels
			lead = labelWidth + gap
		}

		room = budget - lead - tail

		if fit && room < minBarWidth && labels {
			keep := max(budget-gap-tail-minBarWidth, 1+c.Cells(c.Glyph(GlyphEllipsis)))
			labelWidth = min(labelWidth, keep)
			lead = labelWidth + gap
			room = budget - lead - tail
		}
	}

	measure()

	// A value cut short reads as another number, so the values go as a
	// whole where not one cell of bar is left, and then the labels.
	if fit && room < 1 && values {
		values = false

		measure()
	}

	if fit && room < 1 && labels {
		labels = false

		measure()
	}

	if !fit {
		room = max(room, minBarWidth)
	}

	room = max(room, 1)
	below, above := chart.Split(d.lo, d.hi, room)

	var out []string

	if len(d.legend) > 0 {
		legendWidth := 0
		if fit {
			legendWidth = max(budget-lead, 1)
		}

		for _, line := range d.legendLines(legendWidth) {
			out = append(out, strings.Repeat(" ", lead)+line)
		}

		out = append(out, "")
	}

	for gi, g := range d.groups {
		if d.grouped && gi > 0 {
			out = append(out, "")
		}

		for i, br := range g.bars {
			// A missing value of a series leaves no line, unless the line
			// carries the label of its group.
			if !br.ok && i > 0 {
				continue
			}

			var b strings.Builder

			if lead > 0 {
				label := ""
				if i == 0 {
					label = c.Sprint(ToneMuted, c.Truncate(g.label, labelWidth))
				}

				b.WriteString(c.lk().ruler.Pad(label, labelWidth, layout.Start) + strings.Repeat(" ", gap))
			}

			if br.ok {
				b.WriteString(d.horizontalBar(br.value, d.tone(gi, i), d.fills[min(i, len(d.fills)-1)], below, above))

				if values {
					b.WriteString(hintGap + br.text)
				}
			}

			out = append(out, layout.TrimRight(b.String()))
		}
	}

	return strings.Join(out, "\n")
}

// horizontalBar returns the bar of value: on a chart with negative values
// a part of below cells left of the zero line, then the part of above
// cells right of it. A negative bar ends at the zero line.
func (d barDrawing) horizontalBar(value float64, tone Tone, fill string, below, above int) string {
	c := d.c

	if value < 0 {
		n := chart.Length(-value, -d.lo, below)

		return strings.Repeat(" ", below-n) + c.Sprint(tone, strings.Repeat(fill, n))
	}

	return strings.Repeat(" ", below) + c.Sprint(tone, strings.Repeat(fill, chart.Length(value, d.hi, above)))
}

// columnLayout is the shape of an upright chart: how wide a bar is, how
// much room it has, and the gaps between bars and between groups.
type columnLayout struct {
	bar, slot, gap, groupGap int
	values                   bool
}

// width returns the width of the chart in this layout.
func (l columnLayout) width(groups []barGroup) int {
	total := 0

	for gi, g := range groups {
		if gi > 0 {
			total += l.groupGap
		}

		total += len(g.bars)*l.slot + (len(g.bars)-1)*l.gap
	}

	return total
}

// columns returns the layout of the upright chart: bars 5 columns wide and
// 2 apart, or in groups 1 apart with a column gap between groups. Where
// that is wider than width, the bars narrow down to one column, then the
// gaps narrow to one column, and then the values go.
func (d barDrawing) columns(width int) columnLayout {
	c := d.c

	valueWidth := 0

	for _, g := range d.groups {
		for _, br := range g.bars {
			valueWidth = max(valueWidth, c.Cells(br.text))
		}
	}

	l := columnLayout{gap: 2, groupGap: 2}
	if d.grouped {
		l.gap, l.groupGap = 1, c.Space(SpaceColumnGap)
	}

	try := func(values bool) bool {
		for w := 5; w >= 1; w-- {
			l.bar, l.slot, l.values = w, w, values

			if values {
				l.slot = max(w, valueWidth)
			}

			if width <= 0 || l.width(d.groups) <= width {
				return true
			}
		}

		return false
	}

	wide, groupWide := l.gap, l.groupGap

	for _, values := range []bool{d.values, false} {
		for _, narrow := range []bool{false, true} {
			l.gap, l.groupGap = wide, groupWide
			if narrow {
				l.gap, l.groupGap = 1, 1
			}

			if try(values) {
				return l
			}
		}
	}

	return l
}

// upright returns the chart with upright bars, rows high, the values above
// the bars and the labels below, fitted into width cells.
func (d barDrawing) upright(rows, width int) string {
	c := d.c
	b := blocksOf(c)

	if rows <= 0 {
		rows = defaultChartHeight
	}

	l := d.columns(width)
	below, above := chart.Split(d.lo, d.hi, rows)

	// One row above the bars holds the value of the tallest, and on a chart
	// with negative values one below them the value of the lowest.
	top, bottom := 0, 0
	if l.values {
		top = 1

		if d.hasNegative {
			bottom = 1
		}
	}

	height := top + above + below + bottom
	grid := make([][]string, height)

	for gi, g := range d.groups {
		for i, br := range g.bars {
			cells := d.column(br, b, below, above)
			tone := d.tone(gi, i)
			fill := d.fills[min(i, len(d.fills)-1)]

			if d.grouped && fill != b.fill {
				// A shaded series keeps its shade over the whole bar.
				for r := range cells {
					if cells[r] != "" {
						cells[r] = fill
					}
				}
			}

			for r := range height {
				var cell string

				if at := r - top; at >= 0 && at < len(cells) && cells[at] != "" {
					cell = c.Sprint(tone, strings.Repeat(cells[at], l.bar))
				}

				if l.values && br.ok && r == d.valueRow(br, cells, top, above) {
					cell = br.text
				}

				grid[r] = append(grid[r], c.lk().ruler.Pad(cell, l.slot, layout.Center))
			}
		}
	}

	var out []string

	if len(d.legend) > 0 {
		out = append(out, d.legendLines(width)...)
		out = append(out, "")
	}

	// Where no value is above zero, the rows over the zero line stay
	// empty, and an empty row leads no chart.
	leading := true

	for _, cells := range grid {
		row := layout.TrimRight(d.join(cells, l))
		if leading && row == "" {
			continue
		}

		leading = false

		out = append(out, row)
	}

	labels := make([]string, 0, len(d.groups))

	for _, g := range d.groups {
		w := len(g.bars)*l.slot + (len(g.bars)-1)*l.gap
		labels = append(labels, c.lk().ruler.Pad(c.Sprint(ToneMuted, c.Truncate(g.label, w)), w, layout.Center))
	}

	if row := layout.TrimRight(strings.Join(labels, strings.Repeat(" ", l.groupGap))); row != "" {
		out = append(out, row)
	}

	return strings.Join(out, "\n")
}

// join returns the cells of one row of an upright chart, which hold one
// cell per bar in the order of the groups, with the gaps between them.
func (d barDrawing) join(cells []string, l columnLayout) string {
	var b strings.Builder

	k := 0

	for gi, g := range d.groups {
		if gi > 0 {
			b.WriteString(strings.Repeat(" ", l.groupGap))
		}

		for i := range g.bars {
			if i > 0 {
				b.WriteString(strings.Repeat(" ", l.gap))
			}

			b.WriteString(cells[k])
			k++
		}
	}

	return b.String()
}

// column returns the rows of the upright bar of br from the top of the
// chart down, above rows over the zero line and below rows under it.
// Above it the top cell takes an eighth block for the part of a cell the
// value reaches; under it the last cell is a half block. A block set
// without parts of a cell, such as ASCII, rounds to whole cells.
func (d barDrawing) column(br bar, b blockSet, below, above int) []string {
	cells := make([]string, above+below)
	if !br.ok {
		return cells
	}

	if br.value >= 0 {
		eighths := chart.Eighths(br.value, d.hi, above)
		if !b.parts && eighths > 0 {
			eighths = max((eighths+4)/8, 1) * 8
		}

		full, part := eighths/8, eighths%8

		for k := range full {
			cells[above-1-k] = b.full
		}

		if part > 0 && full < above {
			cells[above-1-full] = b.ramp[part-1]
		}

		return cells
	}

	halves := chart.Length(-br.value, -d.lo, below*2)
	if !b.parts {
		halves = (halves + 1) / 2 * 2
	}

	full, half := halves/2, halves%2

	for k := range full {
		cells[above+k] = b.full
	}

	if half > 0 && full < below {
		cells[above+full] = b.upper
	}

	return cells
}

// valueRow returns the row of the grid that holds the value of br: the row
// above the top of a bar that stands on the zero line, the row below the
// end of one that hangs from it.
func (d barDrawing) valueRow(br bar, cells []string, top, above int) int {
	if br.value >= 0 {
		row := top + above

		for k := above - 1; k >= 0 && cells[k] != ""; k-- {
			row = top + k
		}

		return row - 1
	}

	row := top + above

	for k := above; k < len(cells) && cells[k] != ""; k++ {
		row = top + k
	}

	return row + 1
}

// seriesTones are the tones that series and slices take in turn when they
// have none of their own. The order keeps neighbors far apart in hue and
// puts danger and success late, so that a chart of two or three series
// does not look like a verdict. After the last one the order repeats.
var seriesTones = [...]Tone{TonePrimary, ToneAccent, ToneWarning, ToneDanger, ToneInfo, ToneSuccess, ToneCode}

// seriesTone returns the tone of the series or slice at index i: tone when
// it is set, the tone of its place in [seriesTones] otherwise.
func seriesTone(tone Tone, i int) Tone {
	if tone != ToneDefault {
		return tone
	}

	return seriesTones[i%len(seriesTones)]
}
