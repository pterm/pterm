package pterm

import (
	"fmt"
	"io"
	"math"
	"strings"
	"testing"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/layout"
)

// languages are the slices of the style guide.
var languages = []DataPoint{
	{Label: "Go", Value: 48},
	{Label: "TypeScript", Value: 27},
	{Label: "Rust", Value: 15},
	{Label: "Other", Value: 10},
}

func TestPieChartSnapshots(t *testing.T) {
	snapshotView(t, "languages", NewPieChart(languages))
	snapshotView(t, "small", NewPieChart(languages).WithHeight(4).WithLegend(false))
}

func TestPieChartLayout(t *testing.T) {
	truecolor := pinned(io.Discard).WithColorLevel(color.LevelTrueColor).Canvas()

	tests := []struct {
		name  string
		chart PieChart
		c     Canvas
		want  string
	}{
		{"zero chart", PieChart{}, truecolor, ""},
		{"no slice above zero", NewPieChart([]DataPoint{{Label: "a"}, {Label: "b", Value: -2}, {Label: "c", Value: math.NaN()}}), truecolor, ""},
		{
			"one slice fills the disc", NewPieChart([]DataPoint{{Label: "all", Value: 3}}).WithHeight(2), truecolor,
			"▄██▄    ■ all  100%\n▀██▀",
		},
		{
			"two halves, the first on the right", NewPieChart([]DataPoint{{Label: "a", Value: 1}, {Label: "b", Value: 1}}).WithHeight(2).WithLegend(false), truecolor,
			"▄██▄\n▀██▀",
		},
		{
			"bars without colors", NewPieChart(languages), Canvas{},
			"Go           " + strings.Repeat("▄", 30) + "  48%\nTypeScript   " + strings.Repeat("▄", 17) + "  27%\nRust         " + strings.Repeat("▄", 9) + "  15%\nOther        " + strings.Repeat("▄", 6) + "  10%",
		},
		{
			"a share below one percent", NewPieChart([]DataPoint{{Label: "a", Value: 1000}, {Label: "b", Value: 1}}), Canvas{}.WithWidth(20),
			"a   ▄▄▄▄▄▄▄▄▄▄  100%\nb   ▄  <1%",
		},
		{
			"points without a share are left out", NewPieChart([]DataPoint{{Label: "a", Value: 1}, {Label: "x"}, {Label: "b", Value: 3}}), Canvas{}.WithWidth(20),
			"a   ▄▄▄  25%\nb   ▄▄▄▄▄▄▄▄  75%",
		},
		{
			"the legend moves below a disc it does not fit beside", NewPieChart([]DataPoint{{Label: "alpha", Value: 1}}).WithHeight(2), truecolor.WithWidth(13),
			"▄██▄\n▀██▀\n\n■ alpha  100%",
		},
		{
			"and cuts its labels", NewPieChart([]DataPoint{{Label: "alpha beta", Value: 1}}).WithHeight(2), truecolor.WithWidth(12),
			"▄██▄\n▀██▀\n\n■ alp…  100%",
		},
		{
			"a disc wider than the chart gets smaller", NewPieChart([]DataPoint{{Label: "a", Value: 1}}).WithLegend(false), truecolor.WithWidth(4),
			"▄██▄\n▀██▀",
		},
		{
			"a legend below a narrow disc keeps its shares and drops its labels",
			NewPieChart([]DataPoint{{Label: "alpha", Value: 1}, {Label: "beta", Value: 3}}).WithHeight(2), truecolor.WithWidth(8),
			"▄██▄\n▀██▀\n\n■  25%\n■  75%",
		},
		{
			"a legend without room for its shares goes",
			NewPieChart([]DataPoint{{Label: "alpha", Value: 1}, {Label: "beta", Value: 3}}).WithHeight(2), truecolor.WithWidth(5),
			"▄██▄\n▀██▀",
		},
		{
			"a disc that cannot get smaller becomes bars, which give way as in a bar chart",
			NewPieChart([]DataPoint{{Label: "a", Value: 1}}), truecolor.WithWidth(3),
			"▄▄▄",
		},
		{
			"values that overflow a sum", NewPieChart([]DataPoint{{Label: "a", Value: 1e308}, {Label: "b", Value: 1e308}, {Label: "c", Value: 2e308 / 2}}),
			Canvas{}.WithWidth(20),
			"a   ▄▄▄▄  34%\nb   ▄▄▄▄  33%\nc   ▄▄▄▄  33%",
		},
		{
			"bars on an unknown width cut no label", NewPieChart([]DataPoint{{Label: strings.Repeat("x", 78), Value: 1}}), Canvas{},
			strings.Repeat("x", 78) + "   " + strings.Repeat("▄", 8) + "  100%",
		},
		{
			"labels are cleaned", NewPieChart([]DataPoint{{Label: "a\nb\x1b[2K", Value: 1}}), Canvas{}.WithWidth(20),
			"a b   ▄▄▄▄▄▄▄▄  100%",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := layout.Strip(tt.chart.View(tt.c)); got != tt.want {
				t.Errorf("View:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

// A disc needs colors that tell every slice apart; where the output has
// none, the chart prints bars.
func TestPieChartFallsBackToBars(t *testing.T) {
	out := pinned(io.Discard)

	slices := func(n int) []DataPoint {
		points := make([]DataPoint, n)
		for i := range points {
			points[i] = DataPoint{Label: string(rune('a' + i)), Value: 1}
		}

		return points
	}

	tests := []struct {
		name string
		c    Canvas
		n    int
		bars bool
	}{
		{"true color", out.WithColorLevel(color.LevelTrueColor).Canvas(), 7, false},
		{"eight slices repeat a tone", out.WithColorLevel(color.LevelTrueColor).Canvas(), 8, true},
		{"256 colors", out.WithColorLevel(color.Level256).Canvas(), 4, false},
		{"16 colors on dark", out.WithColorLevel(color.Level16).Canvas(), 5, false},
		{"16 colors on light share cyan", out.WithColorLevel(color.Level16).WithTheme(ThemeLight()).Canvas(), 5, true},
		{"no color", out.Canvas(), 2, true},
		{"ascii", out.WithColorLevel(color.LevelTrueColor).WithGlyphs(GlyphsASCII()).Canvas(), 2, true},
	}

	// Bars print one line per slice, each with its share; a disc has rows
	// without one.
	isBars := func(got string) bool {
		for line := range strings.SplitSeq(got, "\n") {
			if !strings.Contains(line, "%") {
				return false
			}
		}

		return true
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NewPieChart(slices(tt.n)).View(tt.c)
			if bars := isBars(got); bars != tt.bars {
				t.Errorf("View printed bars = %v; want %v:\n%s", bars, tt.bars, got)
			}
		})
	}
}

func TestPieChartIsImmutable(t *testing.T) {
	base := NewPieChart(languages)
	before := base.String()

	_ = base.WithLegend(false).WithHeight(3)

	if got := base.String(); got != before {
		t.Errorf("an option changed the chart it was called on:\n%s\nwant:\n%s", got, before)
	}
}

func FuzzPieChart(f *testing.F) {
	f.Add("Go", "TypeScript", 48.0, 27.0, 40, 8, true)
	f.Add("日本語", "\x1b[31mred\x1b[0m", math.NaN(), math.Inf(1), 7, 1, false)
	f.Add("", "\t\n", 1e-300, 1e300, 1, 0, true)

	f.Fuzz(func(t *testing.T, a, b string, x, y float64, width, height int, _ bool) {
		width = min(max(width, 0), 160)
		height = min(height, 40)

		chart := NewPieChart([]DataPoint{{Label: a, Value: x}, {Label: b, Value: y}, {Label: a + b, Value: 1}}).WithHeight(height)

		for _, c := range fuzzCanvases(width) {
			checkView(t, c, chart.View(c))
		}
	})
}

func TestPieChartCleansCallerText(t *testing.T) {
	for _, c := range fuzzCanvases(80) {
		for _, width := range []int{0, 80, 12} {
			checkView(t, c.WithWidth(width), NewPieChart([]DataPoint{{Label: hostileText, Value: 1}, {Label: "b", Value: 2}}).View(c.WithWidth(width)))
		}
	}
}

func TestPieChartHugeArguments(t *testing.T) {
	c := pinned(io.Discard).WithColorLevel(color.LevelTrueColor).Canvas()

	for _, n := range hugeArguments {
		for _, width := range []int{0, 80} {
			bounded(t, fmt.Sprintf("WithHeight(%d) at width %d", n, width), func() string {
				return NewPieChart(languages).WithHeight(n).View(c.WithWidth(width))
			})
		}
	}
}
