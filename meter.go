package pterm

import (
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/pterm/pterm/internal/chart"
)

// A Meter is a gauge: it shows how much of a whole is used, such as a
// quota, with an optional label, a bar, the percentage and an optional
// hint. For progress of running work use a [Progress] instead.
//
//	Disk   ▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁   34%  2.1 of 6.2 GB
//
// To line up several meters, make them the values of a [KeyValue] instead
// of giving each a label:
//
//	pterm.NewKeyValue([]pterm.Pair{
//		{Key: "Disk", Value: pterm.NewMeter(2.1, 6.2)},
//		{Key: "Memory", Value: pterm.NewMeter(11, 16)},
//	}).Render()
//
// Where the meter gets less width than it needs, the bar shrinks first,
// down to 8 cells, then the hint goes, then the label is cut, and then the
// bar shrinks further. The percentage stays as long as it fits whole;
// where it does not, the meter is as much bar as fits.
//
// The zero Meter is an empty meter at 0%.
type Meter struct {
	value, total float64

	label, hint string

	tone    Tone
	hasTone bool

	levels thresholds

	barWidth int
}

// defaultBarWidth is the length of a bar that no option sets, and
// minBarWidth the length a bar keeps while the rest of its line gives way.
const (
	defaultBarWidth = 24
	minBarWidth     = 8
)

// NewMeter returns a meter filled to value out of total, in [ToneAccent].
// A value outside 0 to total is drawn as empty or full. A total of 0 or
// less, and a value that is not a number, give an empty meter.
//
//	pterm.NewMeter(2.1, 6.2).WithLabel("Disk").WithHint("2.1 of 6.2 GB").Render()
//
// The fill can change color as the meter fills up, see
// [Meter.WithWarningAt].
func NewMeter(value, total float64) Meter {
	return Meter{value: value, total: total}
}

// WithLabel returns a copy of the meter with label in front of the bar, in
// [ToneMuted].
func (m Meter) WithLabel(label string) Meter {
	m.label = label

	return m
}

// WithHint returns a copy of the meter that prints hint in the faint tone,
// two spaces behind the percentage.
func (m Meter) WithHint(hint string) Meter {
	m.hint = hint

	return m
}

// WithTone returns a copy of the meter whose fill uses tone. With a
// threshold set, it is the tone below the thresholds.
func (m Meter) WithTone(tone Tone) Meter {
	m.tone, m.hasTone = tone, true

	return m
}

// WithWarningAt returns a copy of the meter whose fill is [ToneWarning]
// once the meter is filled to ratio or more. The ratio is a fraction of
// the total: 0.8 means 80 percent. Below it the fill is [ToneSuccess], or
// the tone set with [Meter.WithTone]. Thresholds are options because a
// full meter is not always bad. A ratio that is not a number removes the
// threshold.
//
//	pterm.NewMeter(used, total).WithWarningAt(0.75).WithDangerAt(0.9)
func (m Meter) WithWarningAt(ratio float64) Meter {
	m.levels.warning, m.levels.hasWarning = ratio, !math.IsNaN(ratio)

	return m
}

// WithDangerAt returns a copy of the meter whose fill is [ToneDanger] once
// the meter is filled to ratio or more. The ratio is a fraction of the
// total: 0.9 means 90 percent. It is checked before the warning ratio, so
// the two can be set in any order. Below it the fill is like below a
// warning ratio, see [Meter.WithWarningAt].
func (m Meter) WithDangerAt(ratio float64) Meter {
	m.levels.danger, m.levels.hasDanger = ratio, !math.IsNaN(ratio)

	return m
}

// WithBarWidth returns a copy of the meter whose bar is columns terminal
// columns long. The default is 24; 0 or less restores it. The bar shrinks
// when the meter gets less width than it needs. A bar above 4096 columns
// counts as 4096.
func (m Meter) WithBarWidth(columns int) Meter {
	m.barWidth = capped(columns)

	return m
}

// Render prints the meter on the default output. See "Printing" in the package doc.
func (m Meter) Render() {
	render(m)
}

// String returns what Render would print. See "Printing" in the package doc.
func (m Meter) String() string {
	return sprint(m)
}

// View returns the meter laid out for c. It makes Meter a [Viewer].
func (m Meter) View(c Canvas) string {
	ratio := chart.Ratio(m.value, m.total)

	label, hint := "", ""
	if m.label != "" {
		label = c.lk().cleanLine(m.label)
	}

	if m.hint != "" {
		hint = c.lk().cleanLine(m.hint)
	}

	percent := fmt.Sprintf("%4s", fmt.Sprint(chart.Percent(ratio), "%"))

	line := barLine{label: label, hint: hint, bar: m.barWidth, tail: hintGap + percent}
	if line.bar == 0 {
		line.bar = defaultBarWidth
	}

	line = line.fit(c, c.Width())

	var b strings.Builder

	if line.label != "" {
		b.WriteString(c.Sprint(ToneMuted, line.label) + strings.Repeat(" ", c.Space(SpaceColumnGap)))
	}

	b.WriteString(drawBar(c, ratio, line.bar, m.levels.tone(ratio, m.tone, m.hasTone)))
	b.WriteString(line.tail)

	if line.hint != "" {
		b.WriteString(hintGap + c.Sprint(ToneFaint, line.hint))
	}

	return c.lk().laid(clip(c, b.String(), c.Width()))
}

// WriteTo writes the meter to w. See "Printing" in the package doc.
func (m Meter) WriteTo(w io.Writer) (int64, error) {
	return writeTo(m, w)
}

// thresholds are the warning and the danger ratio of a [Meter] or a
// [Sparkline].
type thresholds struct {
	warning, danger       float64
	hasWarning, hasDanger bool
}

// tone returns the tone of a fill at ratio: danger from the danger ratio
// on, warning from the warning ratio on, and below them base, or
// [ToneSuccess] for a chart with a threshold and no tone of its own, or
// [ToneAccent] for one with neither.
func (th thresholds) tone(ratio float64, base Tone, hasBase bool) Tone {
	switch {
	case th.hasDanger && ratio >= th.danger:
		return ToneDanger
	case th.hasWarning && ratio >= th.warning:
		return ToneWarning
	case hasBase:
		return base
	case th.hasWarning || th.hasDanger:
		return ToneSuccess
	}

	return ToneAccent
}

// A barLine is a one-line chart that has to fit a width: a label with a
// column gap behind it, a bar, a tail that always stays (a percentage, a
// value) and a hint. Its fields are clean text and the length of the bar.
type barLine struct {
	label, hint, tail string
	bar               int
}

// fit returns the line made to fit into width cells. The bar shrinks
// first, down to [minBarWidth], then the hint goes, then the label is cut,
// and then the bar shrinks down to one cell. Last the bar goes, and a tail
// without room goes as a whole. A width of 0 fits nothing.
func (l barLine) fit(c Canvas, width int) barLine {
	if width <= 0 {
		return l
	}

	floor := min(l.bar, minBarWidth)
	gap := c.Space(SpaceColumnGap)

	labelWidth := func() int {
		if l.label == "" {
			return 0
		}

		return c.Cells(l.label) + gap
	}

	rest := func() int {
		w := labelWidth() + c.Cells(l.tail)
		if l.hint != "" {
			w += len(hintGap) + c.Cells(l.hint)
		}

		return w
	}

	if room := width - rest(); room >= floor {
		l.bar = min(l.bar, room)

		return l
	}

	l.hint = ""

	if room := width - rest(); room >= floor {
		l.bar = min(l.bar, room)

		return l
	}

	if l.label != "" {
		// The label keeps one character and the ellipsis at least; with
		// less room than that it goes as a whole.
		keep := width - floor - c.Cells(l.tail) - gap
		ellipsis := c.Cells(c.Glyph(GlyphEllipsis))

		if keep >= 1+ellipsis || keep >= c.Cells(l.label) {
			l.label = c.Truncate(l.label, keep)
		} else {
			l.label = ""
		}
	}

	// Without room for one cell of bar the tail is what the line is for,
	// where it fits whole: a number cut short reads as another number.
	// Where it does not fit, the line is as much bar as fits.
	if width-rest() < 1 {
		l.tail = strings.TrimLeft(l.tail, " ")

		if labelWidth()+c.Cells(l.tail) > width {
			l.label = ""
		}

		if c.Cells(l.tail) <= width {
			l.bar = 0

			return l
		}

		l.label, l.tail = "", ""
		l.bar = min(l.bar, width)

		return l
	}

	l.bar = min(l.bar, width-rest())

	return l
}
