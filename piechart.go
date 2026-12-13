package pterm

import (
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/pterm/pterm/internal/chart"
	"github.com/pterm/pterm/internal/layout"
)

// A PieChart plots values as shares of a disc, 16 columns wide and 8 rows
// high, with a legend beside it that lists each label and its share. The
// slices start at twelve o'clock and run clockwise in the order of the
// points.
//
// A disc needs colors to tell its slices apart. On an output without
// colors, with ASCII glyphs, or with colors that cannot tell every slice
// apart (more than seven slices, or 16 colors where two roles share one),
// the chart prints one bar per slice instead: label, bar, percentage.
//
// Where the legend does not fit beside the disc, it moves below it, and a
// disc that is wider than the chart gets smaller.
//
// The zero PieChart has no slices and prints nothing.
type PieChart struct {
	points []DataPoint

	hideLegend bool
	height     int
}

// legendGap is the distance between a pie disc and its legend.
const legendGap = 4

// maxDiscHeight is the largest height of a pie disc, 512 columns wide. The
// cost of a disc grows with its area, so it is capped below [sizeCap].
const maxDiscHeight = 256

// NewPieChart returns a chart with one slice for each point. Points with a
// value of zero or less, or one that is not a finite number, get no slice.
// The chart reads points when it renders and does not copy them.
//
//	pterm.NewPieChart([]pterm.DataPoint{
//		{Label: "Go", Value: 62},
//		{Label: "Shell", Value: 38},
//	}).Render()
func NewPieChart(points []DataPoint) PieChart {
	return PieChart{points: points}
}

// WithLegend returns a copy of the chart with its legend switched on or
// off. The default is on. The bars that stand in for the disc always show
// their labels.
func (pc PieChart) WithLegend(on bool) PieChart {
	pc.hideLegend = !on

	return pc
}

// WithHeight returns a copy of the chart whose disc is rows terminal rows
// high and twice as many columns wide. The default is 8; 0 or less
// restores it. A height above 256 rows counts as 256.
func (pc PieChart) WithHeight(rows int) PieChart {
	pc.height = min(max(rows, 0), maxDiscHeight)

	return pc
}

// Render prints the chart on the default output. See "Printing" in the package doc.
func (pc PieChart) Render() {
	render(pc)
}

// String returns what Render would print. See "Printing" in the package doc.
func (pc PieChart) String() string {
	return sprint(pc)
}

// View returns the chart laid out for c. It makes PieChart a [Viewer].
func (pc PieChart) View(c Canvas) string {
	return c.lk().laid(pc.view(c))
}

// view returns the chart laid out for c, before [look.laid] removes what an
// output without styles does not print.
func (pc PieChart) view(c Canvas) string {
	var slices []pieSlice

	for _, p := range pc.points {
		if !chart.Finite(p.Value) || p.Value <= 0 {
			continue
		}

		slices = append(slices, pieSlice{
			label: c.lk().cleanLine(p.Label),
			value: p.Value,
			tone:  seriesTone(p.Tone, len(slices)),
		})
	}

	if len(slices) == 0 {
		return ""
	}

	// The values are drawn in units of the largest, so that the sum of
	// values near the largest float64 does not overflow.
	largest := 0.0
	for _, s := range slices {
		largest = max(largest, s.value)
	}

	values := make([]float64, len(slices))
	tones := make([]Tone, len(slices))

	for i, s := range slices {
		values[i], tones[i] = s.value/largest, s.tone
	}

	for i, share := range chart.Shares(values) {
		slices[i].share = share
	}

	width := c.Width()

	rows := pc.height
	if rows <= 0 {
		rows = defaultChartHeight
	}

	if width > 0 {
		rows = min(rows, width/2)
	}

	if !blocksOf(c).parts || !c.lk().distinct(tones) || rows < 2 {
		return clip(c, pieBars(c, slices, values), width)
	}

	disc := pieDisc(c, slices, values, rows)
	if pc.hideLegend {
		return disc
	}

	ruler := c.lk().ruler
	legend := pieLegend(c, slices, 0)

	if width <= 0 || 2*rows+legendGap+ruler.Width(legend) <= width {
		joined := ruler.JoinHorizontal(layout.Center, legendGap, disc, legend)

		var out []string
		for line := range strings.SplitSeq(joined, "\n") {
			out = append(out, layout.TrimRight(line))
		}

		return strings.Join(out, "\n")
	}

	if legend = pieLegend(c, slices, width); legend == "" {
		return disc
	}

	return disc + "\n\n" + legend
}

// WriteTo writes the chart to w. See "Printing" in the package doc.
func (pc PieChart) WriteTo(w io.Writer) (int64, error) {
	return writeTo(pc, w)
}

// A pieSlice is one slice of a pie, with its label cleaned and its share
// in whole percent.
type pieSlice struct {
	label string
	value float64
	tone  Tone
	share int
}

// shareText returns the share of s as the chart prints it. A slice that
// rounds to no share at all still reads as more than nothing.
func (s pieSlice) shareText() string {
	if s.share == 0 {
		return "<1%"
	}

	return fmt.Sprint(s.share, "%")
}

// pieDisc returns the disc of the slices, rows high and twice as many
// columns wide. Each cell holds two square pixels, one above the other, and
// shows them with half blocks: the upper one in the foreground and the
// lower one in the background where the two belong to different slices.
func pieDisc(c Canvas, slices []pieSlice, values []float64, rows int) string {
	b := blocksOf(c)
	columns := 2 * rows

	// ends holds where each slice ends, as a fraction of the full turn.
	ends := make([]float64, len(slices))
	total, sum := 0.0, 0.0

	for _, v := range values {
		total += v
	}

	for i, v := range values {
		sum += v
		ends[i] = sum / total
	}

	radius := float64(columns) / 2

	// at returns the slice that the pixel with its center at x, y belongs
	// to, or -1 outside the disc.
	at := func(x, y float64) int {
		dx, dy := x-radius, y-radius
		if dx*dx+dy*dy > radius*radius {
			return -1
		}

		// The angle runs clockwise from twelve o'clock.
		turn := math.Atan2(dx, -dy) / (2 * math.Pi)
		if turn < 0 {
			turn++
		}

		for i, end := range ends {
			if turn < end {
				return i
			}
		}

		return len(ends) - 1
	}

	// A cell is a glyph in a style; runs of equal cells are styled as one.
	type cell struct {
		glyph string
		style Style
	}

	lines := make([]string, rows)

	for row := range rows {
		var (
			line strings.Builder
			run  strings.Builder
			last cell
		)

		flush := func() {
			if run.Len() > 0 {
				line.WriteString(c.SprintStyle(last.style, run.String()))
				run.Reset()
			}
		}

		for col := range columns {
			x := float64(col) + 0.5
			top, bottom := at(x, float64(2*row)+0.5), at(x, float64(2*row)+1.5)

			var next cell

			switch {
			case top < 0 && bottom < 0:
				next = cell{glyph: " "}
			case bottom < 0:
				next = cell{b.upper, Style{fg: slices[top].tone}}
			case top < 0:
				next = cell{b.fill, Style{fg: slices[bottom].tone}}
			case top == bottom:
				next = cell{b.full, Style{fg: slices[top].tone}}
			default:
				next = cell{b.upper, Style{fg: slices[top].tone, bg: slices[bottom].tone}}
			}

			if next.style != last.style {
				flush()

				last.style = next.style
			}

			run.WriteString(next.glyph)
		}

		flush()

		lines[row] = layout.TrimRight(line.String())
	}

	return strings.Join(lines, "\n")
}

// pieLegend returns the legend of the slices: a swatch in the tone of each,
// its label and its share in the faint tone, right-aligned. Where a line
// would be wider than width, the labels are cut, then they go, and where
// not even swatch and share fit, the legend goes: a share is printed whole
// or not at all, and a legend without shares says nothing. A width of 0
// cuts nothing.
func pieLegend(c Canvas, slices []pieSlice, width int) string {
	ruler := c.lk().ruler
	labelWidth := 0

	for _, s := range slices {
		labelWidth = max(labelWidth, ruler.Width(s.label))
	}

	swatch := c.Cells(c.Glyph(GlyphSwatch)) + 1
	share := len(hintGap) + 4

	if width > 0 && swatch+labelWidth+share > width {
		labelWidth = max(width-swatch-share, 0)

		if labelWidth < 1+c.Cells(c.Glyph(GlyphEllipsis)) {
			labelWidth, share = 0, 4
		}

		if swatch+share > width {
			return ""
		}
	}

	lines := make([]string, len(slices))

	for i, s := range slices {
		label := ""
		if labelWidth > 0 {
			label = ruler.Pad(c.Truncate(s.label, labelWidth), labelWidth, layout.Start) + hintGap
		}

		lines[i] = c.Sprint(s.tone, c.Glyph(GlyphSwatch)) + " " + label + c.Sprint(ToneFaint, fmt.Sprintf("%4s", s.shareText()))
	}

	return strings.Join(lines, "\n")
}

// pieBars returns the slices as bars, which stand in for a disc where the
// output cannot tell the slices apart: label, bar and share, the bar of the
// whole as long as the chart is wide.
func pieBars(c Canvas, slices []pieSlice, values []float64) string {
	total := 0.0
	for _, v := range values {
		total += v
	}

	d := barDrawing{c: c, values: true, fills: []string{blocksOf(c).fill}, hi: total}

	for i, s := range slices {
		d.groups = append(d.groups, barGroup{label: s.label, bars: []bar{{value: values[i], ok: true, text: s.shareText()}}})
		d.groupTones = append(d.groupTones, s.tone)
	}

	budget := c.Width()
	if budget <= 0 {
		budget = readingWidth
	}

	return d.across(min(budget, readingWidth), c.Width() > 0)
}
