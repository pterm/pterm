package pterm

import (
	"io"
	"math"
	"strings"

	"github.com/pterm/pterm/internal/chart"
	"github.com/pterm/pterm/internal/layout"
)

// A Sparkline shows a series of values as one line of small columns, a
// trend line, with an optional label in front and the latest value and a
// hint behind.
//
//	Latency   ▃▄▄▅▅▆▇█▇▆▅▅▄▃▃▂  42 ms  p95, last 24 hours
//
// Where the sparkline gets less width than it needs, the line drops its
// oldest columns first, down to 8, then the hint goes, then the label is
// cut, and then the line drops more columns. The value stays.
//
// The zero Sparkline has no values and prints nothing.
type Sparkline struct {
	values []float64

	label, value, hint string

	tone    Tone
	hasTone bool

	low, high float64
	hasScale  bool

	levels thresholds
}

// NewSparkline returns a sparkline of values in [ToneAccent], one column
// each, scaled from zero to the largest value, or from the smallest value
// when values fall below zero. The smallest column is still drawn, so
// every value shows. A value that is not a finite number leaves a gap.
// When there are more values than columns, the latest ones are shown. The
// sparkline reads values when it renders and does not copy them.
//
//	pterm.NewSparkline(latencies).WithLabel("Latency").WithValue("42 ms").Render()
func NewSparkline(values []float64) Sparkline {
	return Sparkline{values: values}
}

// WithLabel returns a copy of the sparkline with label in front of the
// line, in [ToneMuted].
func (s Sparkline) WithLabel(label string) Sparkline {
	s.label = label

	return s
}

// WithValue returns a copy of the sparkline that prints text two spaces
// behind the line, in the default color. Use it for the latest value with
// its unit.
func (s Sparkline) WithValue(text string) Sparkline {
	s.value = text

	return s
}

// WithHint returns a copy of the sparkline that prints hint in the faint
// tone, two spaces behind the line and its value.
func (s Sparkline) WithHint(hint string) Sparkline {
	s.hint = hint

	return s
}

// WithTone returns a copy of the sparkline drawn in the color tone. With a
// threshold set, it is the tone of the columns below the thresholds.
func (s Sparkline) WithTone(tone Tone) Sparkline {
	s.tone, s.hasTone = tone, true

	return s
}

// WithScale returns a copy of the sparkline that scales its columns from
// low to high instead of from zero to its largest value. Values outside
// are drawn as the smallest or the tallest column. Use a fixed scale to
// compare several sparklines. A high that is not above low, or a bound
// that is not a finite number, restores the default.
func (s Sparkline) WithScale(low, high float64) Sparkline {
	s.low, s.high = low, high
	s.hasScale = high > low && chart.Finite(low) && chart.Finite(high)

	return s
}

// WithWarningAt returns a copy of the sparkline that draws a column in
// [ToneWarning] when its value reaches ratio or more. The ratio is a
// fraction of the scale: 0.8 means 80 percent of the way from its low end
// to its high end. Columns below the thresholds are [ToneSuccess], or the
// tone set with [Sparkline.WithTone]. A ratio that is not a number removes
// the threshold.
func (s Sparkline) WithWarningAt(ratio float64) Sparkline {
	s.levels.warning, s.levels.hasWarning = ratio, !math.IsNaN(ratio)

	return s
}

// WithDangerAt returns a copy of the sparkline that draws a column in
// [ToneDanger] when its value reaches ratio or more, a fraction of the
// scale like in [Sparkline.WithWarningAt]. It is checked before the
// warning ratio.
func (s Sparkline) WithDangerAt(ratio float64) Sparkline {
	s.levels.danger, s.levels.hasDanger = ratio, !math.IsNaN(ratio)

	return s
}

// Render prints the sparkline on the default output. See "Printing" in the package doc.
func (s Sparkline) Render() {
	render(s)
}

// String returns what Render would print. See "Printing" in the package doc.
func (s Sparkline) String() string {
	return sprint(s)
}

// View returns the sparkline laid out for c. It makes Sparkline a [Viewer].
func (s Sparkline) View(c Canvas) string {
	lk := c.lk()

	line := barLine{bar: len(s.values)}
	if s.label != "" {
		line.label = lk.cleanLine(s.label)
	}

	if s.value != "" {
		line.tail = hintGap + lk.cleanLine(s.value)
	}

	if s.hint != "" {
		line.hint = lk.cleanLine(s.hint)
	}

	line = line.fit(c, c.Width())

	var b strings.Builder

	if line.label != "" {
		b.WriteString(c.Sprint(ToneMuted, line.label) + strings.Repeat(" ", c.Space(SpaceColumnGap)))
	}

	// Without columns the value takes their place behind the label.
	if line.bar == 0 {
		b.WriteString(strings.TrimLeft(line.tail, " "))
	} else {
		b.WriteString(s.columns(c, s.values[len(s.values)-line.bar:]))
		b.WriteString(line.tail)
	}

	if line.hint != "" {
		b.WriteString(hintGap + c.Sprint(ToneFaint, line.hint))
	}

	return c.lk().laid(clip(c, layout.TrimRight(b.String()), c.Width()))
}

// WriteTo writes the sparkline to w. See "Printing" in the package doc.
func (s Sparkline) WriteTo(w io.Writer) (int64, error) {
	return writeTo(s, w)
}

// scale returns the low and the high end of the scale the columns are
// drawn on.
func (s Sparkline) scale() (low, high float64) {
	if s.hasScale {
		return s.low, s.high
	}

	lo, hi, _ := chart.Extent(s.values)

	return min(lo, 0), max(hi, 0)
}

// columns returns one column for each of values, the runs of one tone
// styled together.
func (s Sparkline) columns(c Canvas, values []float64) string {
	low, high := s.scale()
	ramp := blocksOf(c).ramp

	var (
		b    strings.Builder
		run  strings.Builder
		tone Tone
	)

	flush := func() {
		b.WriteString(c.Sprint(tone, run.String()))
		run.Reset()
	}

	for _, v := range values {
		step, ok := chart.Step(v, low, high, len(ramp))
		if !ok || !chart.Finite(v) {
			flush()
			b.WriteByte(' ')

			continue
		}

		ratio := 0.0
		if high > low {
			ratio = chart.Position(v, low, high)
		}

		if t := s.levels.tone(ratio, s.tone, s.hasTone); t != tone {
			flush()

			tone = t
		}

		run.WriteString(ramp[step])
	}

	flush()

	return b.String()
}
