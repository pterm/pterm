package pterm

import (
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"testing"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/layout"
)

// regions are the bars of the style guide.
var regions = []DataPoint{
	{Label: "eu-central-1", Value: 1284},
	{Label: "us-east-1", Value: 842},
	{Label: "ap-south-1", Value: 366},
	{Label: "sa-east-1", Value: 58},
}

// weekdays are the upright bars of the style guide.
var weekdays = []DataPoint{
	{Label: "Mon", Value: 42}, {Label: "Tue", Value: 61}, {Label: "Wed", Value: 58}, {Label: "Thu", Value: 87},
	{Label: "Fri", Value: 73}, {Label: "Sat", Value: 24}, {Label: "Sun", Value: 12},
}

// weeks is the grouped chart of the style guide.
func weeks() BarChart {
	return NewBarChartFromSeries([]string{"eu-central-1", "us-east-1", "ap-south-1"}, []Series{
		{Label: "last week", Values: []float64{1104, 790.5, 212}},
		{Label: "this week", Values: []float64{1284, 842, 366}},
	})
}

func TestBarChartSnapshots(t *testing.T) {
	snapshotView(t, "bars", NewBarChart(regions))
	snapshotView(t, "grouped", weeks())
	snapshotView(t, "vertical", NewBarChart(weekdays).WithVertical(true).WithHeight(6))
	snapshotView(t, "grouped-vertical", weeks().WithVertical(true).WithHeight(5))
	snapshotView(t, "negative", NewBarChart([]DataPoint{
		{Label: "Jan", Value: 12}, {Label: "Feb", Value: -7}, {Label: "Mar", Value: 4.5}, {Label: "Apr", Value: -2},
	}))
	snapshotView(t, "negative-vertical", NewBarChart([]DataPoint{
		{Label: "Jan", Value: 12}, {Label: "Feb", Value: -7}, {Label: "Mar", Value: 4.5}, {Label: "Apr", Value: -2},
	}).WithVertical(true).WithHeight(6))
	snapshotView(t, "tones", NewBarChart([]DataPoint{
		{Label: "passed", Value: 214, Tone: ToneSuccess},
		{Label: "skipped", Value: 12, Tone: ToneWarning},
		{Label: "failed", Value: 3, Tone: ToneDanger},
	}).WithLegend(true))
}

func TestBarChartLayout(t *testing.T) {
	nan := math.NaN()
	small := []DataPoint{{Label: "a", Value: 4}, {Label: "bb", Value: 2}}

	tests := []struct {
		name  string
		chart BarChart
		width int
		want  string
	}{
		{"zero chart", BarChart{}, 80, ""},
		{"no points", NewBarChart(nil), 80, ""},
		{"no series", NewBarChartFromSeries([]string{"a"}, nil), 80, ""},
		{"own width", NewBarChart(small).WithWidth(14), 0, "a    ▄▄▄▄▄▄  4\nbb   ▄▄▄  2"},
		{"without values", NewBarChart(small).WithValues(false).WithWidth(11), 0, "a    ▄▄▄▄▄▄\nbb   ▄▄▄"},
		{"values on again", NewBarChart(small).WithValues(false).WithValues(true).WithWidth(14), 0, "a    ▄▄▄▄▄▄  4\nbb   ▄▄▄  2"},
		{"no labels", NewBarChart([]DataPoint{{Value: 2}, {Value: 1}}).WithWidth(7), 0, "▄▄▄▄  2\n▄▄  1"},
		{"a small value gets a cell", NewBarChart([]DataPoint{{Label: "a", Value: 1000}, {Label: "b", Value: 1}}).WithWidth(19), 0, "a   ▄▄▄▄▄▄▄▄  1,000\nb   ▄  1"},
		{"zero draws no bar", NewBarChart([]DataPoint{{Label: "a", Value: 2}, {Label: "b", Value: 0}}).WithWidth(9), 0, "a   ▄▄  2\nb     0"},
		{"all zero", NewBarChart([]DataPoint{{Label: "a"}, {Label: "b"}}).WithWidth(9), 0, "a     0\nb     0"},
		{"one bar", NewBarChart([]DataPoint{{Label: "a", Value: 3}}).WithWidth(15), 0, "a   ▄▄▄▄▄▄▄▄  3"},
		{"no number and infinities draw nothing", NewBarChart([]DataPoint{{Label: "a", Value: 1}, {Label: "b", Value: nan}, {Label: "c", Value: math.Inf(1)}}).WithWidth(9), 0, "a   ▄▄  1\nb\nc"},
		{"labels are cleaned", NewBarChart([]DataPoint{{Label: "a\nb\x1b[2K", Value: 1}}).WithWidth(17), 0, "a b   ▄▄▄▄▄▄▄▄  1"},
		{"wide characters", NewBarChart([]DataPoint{{Label: "日本", Value: 1}, {Label: "x", Value: 1}}).WithWidth(18), 0, "日本   ▄▄▄▄▄▄▄▄  1\nx      ▄▄▄▄▄▄▄▄  1"},
		{"negative values grow left of the zero line", NewBarChart([]DataPoint{{Label: "a", Value: 2}, {Label: "b", Value: -2}}).WithWidth(16), 0, "a       ▄▄▄▄  2\nb   ▄▄▄▄  -2"},
		{"only negative values", NewBarChart([]DataPoint{{Label: "a", Value: -1}, {Label: "b", Value: -2}}).WithWidth(16), 0, "a       ▄▄▄▄  -1\nb   ▄▄▄▄▄▄▄▄  -2"},
		{"bars shrink to eight cells first", NewBarChart(regions[:2]), 32, "eu-central-1   ▄▄▄▄▄▄▄▄▄▄  1,284\nus-east-1      ▄▄▄▄▄▄▄  842"},
		{"then the labels are cut", NewBarChart(regions[:2]), 24, "eu-ce…   ▄▄▄▄▄▄▄▄  1,284\nus-ea…   ▄▄▄▄▄  842"},
		{"then the bars shrink", NewBarChart(regions[:2]), 14, "e…   ▄▄  1,284\nu…   ▄  842"},
		{"values that leave no cell of bar go as a whole", NewBarChart(regions[:2]), 12, "e…   ▄▄▄▄▄▄▄\nu…   ▄▄▄▄▄"},
		{"a value is never cut", NewBarChart(regions[:2]), 10, "e…   ▄▄▄▄▄\nu…   ▄▄▄"},
		{"then the labels go", NewBarChart(regions[:2]), 4, "▄▄▄▄\n▄▄▄"},
		{
			"a negative value goes whole too",
			NewBarChart([]DataPoint{{Label: "eu-central-1", Value: 1234567.25}, {Label: "us", Value: -12345.5}}), 16,
			"eu-c…    ▄▄▄▄▄▄▄\nus      ▄",
		},
		{"the width is 80 at most", NewBarChart([]DataPoint{{Label: "a", Value: 1}}), 200, "a   " + strings.Repeat("▄", 73) + "  1"},
		{
			"an unknown width cuts no label", NewBarChart([]DataPoint{{Label: strings.Repeat("x", 78), Value: 1}}), 0,
			strings.Repeat("x", 78) + "   " + strings.Repeat("▄", 8) + "  1",
		},
		{"an own width beyond 80", NewBarChart([]DataPoint{{Label: "a", Value: 1}}).WithWidth(100), 0, "a   " + strings.Repeat("▄", 93) + "  1"},
		{"an own width never passes the canvas", NewBarChart([]DataPoint{{Label: "a", Value: 1}}).WithWidth(100), 10, "a   ▄▄▄  1"},
		{"a legend for a plain chart", NewBarChart(small).WithLegend(true).WithWidth(16), 0, "     ■ a   ■ bb\n\na    ▄▄▄▄▄▄▄▄  4\nbb   ▄▄▄▄  2"},
		{
			"grouped, with a legend and shades", NewBarChartFromSeries([]string{"x", "y"}, []Series{
				{Label: "one", Values: []float64{4, 2}}, {Label: "two", Values: []float64{2}},
			}).WithWidth(17), 0,
			"    █ one   ▓ two\n\nx   ██████████  4\n    ▓▓▓▓▓  2\n\ny   █████  2",
		},
		{
			"grouped without a legend, values past the labels ignored", NewBarChartFromSeries([]string{"x"}, []Series{
				{Label: "one", Values: []float64{4, 9}},
			}).WithLegend(false).WithWidth(11), 0,
			"x   ████  4",
		},
		{
			"a legend breaks between entries", NewBarChartFromSeries([]string{"x"}, []Series{
				{Label: "first", Values: []float64{1}}, {Label: "second", Values: []float64{1}},
			}).WithValues(false), 20,
			"    █ first\n    ▓ second\n\nx   " + strings.Repeat("█", 16) + "\n    " + strings.Repeat("▓", 16),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.chart.View(Canvas{}.WithWidth(tt.width)); got != tt.want {
				t.Errorf("View at width %d:\n%s\nwant:\n%s", tt.width, got, tt.want)
			}
		})
	}
}

func TestBarChartUpright(t *testing.T) {
	tests := []struct {
		name  string
		chart BarChart
		width int
		want  string
	}{
		{
			"eighth blocks on top, value above, label below",
			NewBarChart([]DataPoint{{Label: "a", Value: 8}, {Label: "b", Value: 3}}).WithVertical(true).WithHeight(2), 0,
			"  8\n█████    3\n█████  ▆▆▆▆▆\n  a      b",
		},
		{
			"without values",
			NewBarChart([]DataPoint{{Label: "a", Value: 8}, {Label: "b", Value: 3}}).WithVertical(true).WithHeight(2).WithValues(false), 0,
			"█████\n█████  ▆▆▆▆▆\n  a      b",
		},
		{
			"a height of zero is the default",
			NewBarChart([]DataPoint{{Value: 1}}).WithVertical(true).WithHeight(0).WithValues(false), 0,
			strings.Repeat("█████\n", 8),
		},
		{
			"a value wider than a bar widens its room",
			NewBarChart([]DataPoint{{Label: "a", Value: 123456}}).WithVertical(true).WithHeight(1), 0,
			"123,456\n █████\n   a",
		},
		{
			"negative values hang from the zero line",
			NewBarChart([]DataPoint{{Label: "a", Value: 2}, {Label: "b", Value: -1}}).WithVertical(true).WithHeight(4), 0,
			"  2\n█████\n█████\n█████\n       █████\n        -1\n  a      b",
		},
		{
			"a half cell hangs as an upper half block",
			NewBarChart([]DataPoint{{Label: "a", Value: 2}, {Label: "b", Value: -1}, {Label: "c", Value: -0.25}}).
				WithVertical(true).WithHeight(6).WithValues(false), 0,
			"█████\n█████\n█████\n█████\n       █████  ▀▀▀▀▀\n       █████\n  a      b      c",
		},
		{
			"narrow: the bars narrow, then the gaps",
			NewBarChart(weekdays).WithVertical(true).WithHeight(3), 20,
			"   61    87 73\n42 ▁▁ 58 ██ ▄▄\n▄▄ ██ ██ ██ ██ 24 12\n██ ██ ██ ██ ██ ▇▇ ▃▃\nM… T… W… T… F… S… S…",
		},
		{
			"no value above zero leaves no blank row",
			NewBarChart([]DataPoint{{Label: "a"}, {Label: "b"}}).WithVertical(true).WithHeight(4), 0,
			"  0      0\n  a      b",
		},
		{"no number leaves only the label", NewBarChart([]DataPoint{{Label: "a", Value: math.NaN()}}).WithVertical(true).WithHeight(4), 0, "  a"},
		{
			"only negative values start at the zero line",
			NewBarChart([]DataPoint{{Label: "a", Value: -1}}).WithVertical(true).WithHeight(2), 0,
			"█████\n█████\n -1\n  a",
		},
		{"nothing to draw is nothing", NewBarChart([]DataPoint{{Value: 0}}).WithVertical(true).WithHeight(3).WithValues(false), 0, ""},
		{
			"grouped bars side by side",
			NewBarChartFromSeries([]string{"q1", "q2"}, []Series{{Label: "a", Values: []float64{2, 1}}, {Label: "b", Values: []float64{1, 2}}}).
				WithVertical(true).WithHeight(2).WithValues(false), 0,
			"█ a   ▓ b\n\n█████               ▓▓▓▓▓\n█████ ▓▓▓▓▓   █████ ▓▓▓▓▓\n    q1            q2",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.chart.View(Canvas{}.WithWidth(tt.width))
			if strings.HasSuffix(tt.want, "\n") {
				got += "\n"
			}

			if got != tt.want {
				t.Errorf("View at width %d:\n%s\nwant:\n%s", tt.width, got, tt.want)
			}
		})
	}
}

// Series and bars take their tones from the order of the style guide, and
// where the colors of an output cannot tell series apart, the shades do.
func TestBarChartTones(t *testing.T) {
	truecolor := pinned(io.Discard).WithColorLevel(color.LevelTrueColor).Canvas()
	sixteenLight := pinned(io.Discard).WithColorLevel(color.Level16).WithTheme(ThemeLight()).Canvas()

	series := func(n int) []Series {
		out := make([]Series, n)
		for i := range out {
			out[i] = Series{Label: string(rune('a' + i)), Values: []float64{1}}
		}

		return out
	}

	tests := []struct {
		name   string
		c      Canvas
		n      int
		shaded bool
	}{
		{"two series in true color", truecolor, 2, false},
		{"seven series in true color", truecolor, 7, false},
		{"eight series repeat a tone", truecolor, 8, true},
		{"four series at 16 colors on light", sixteenLight, 4, false},
		{"five series at 16 colors on light share cyan", sixteenLight, 5, true},
		{"no color", Canvas{}, 2, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NewBarChartFromSeries([]string{"x"}, series(tt.n)).View(tt.c)
			if shaded := strings.Contains(got, "▓"); shaded != tt.shaded {
				t.Errorf("View shaded = %v; want %v:\n%s", shaded, tt.shaded, got)
			}
		})
	}

	got := NewBarChart([]DataPoint{{Label: "x", Value: 1}, {Label: "y", Value: 1, Tone: ToneDanger}}).WithWidth(9).View(truecolor)
	if want := truecolor.Sprint(TonePrimary, "▄▄"); !strings.Contains(got, want) {
		t.Errorf("a bar without a tone = %q; want it in the primary tone, %q", got, want)
	}

	if want := truecolor.Sprint(ToneDanger, "▄▄"); !strings.Contains(got, want) {
		t.Errorf("a bar with a tone = %q; want it in its tone, %q", got, want)
	}
}

func TestBarChartIsImmutable(t *testing.T) {
	base := NewBarChart(regions)
	before := base.String()

	_ = base.WithVertical(true).WithValues(false).WithLegend(true).WithHeight(3).WithWidth(20)

	if got := base.String(); got != before {
		t.Errorf("an option changed the chart it was called on:\n%s\nwant:\n%s", got, before)
	}
}

func FuzzBarChart(f *testing.F) {
	f.Add("eu-central-1", "us-east-1", 1284.0, -842.0, 40, 8, false, true)
	f.Add("日本語", "\x1b[31mred\x1b[0m", math.NaN(), math.Inf(1), 7, 1, true, false)
	f.Add("", "\t\n", 0.0, 0.0, 1, 0, true, true)
	f.Add("a", "b", 1e300, -1e-300, 3, 30, false, false)

	f.Fuzz(func(t *testing.T, a, b string, x, y float64, width, height int, vertical, grouped bool) {
		width = min(max(width, 0), 160)
		height = min(height, 30)

		chart := NewBarChart([]DataPoint{{Label: a, Value: x}, {Label: b, Value: y}, {Label: a + b, Value: x + y}})
		if grouped {
			chart = NewBarChartFromSeries([]string{a, b}, []Series{{Label: b, Values: []float64{x, y}}, {Label: a, Values: []float64{y}}})
		}

		chart = chart.WithVertical(vertical).WithHeight(height)

		for _, c := range fuzzCanvases(width) {
			checkView(t, c, chart.View(c))
		}
	})
}

func TestBarChartCleansCallerText(t *testing.T) {
	for _, c := range fuzzCanvases(80) {
		for _, vertical := range []bool{false, true} {
			checkView(t, c, NewBarChart([]DataPoint{{Label: hostileText, Value: 1}}).WithLegend(true).WithVertical(vertical).View(c))
			checkView(t, c, NewBarChartFromSeries([]string{hostileText}, []Series{{Label: hostileText, Values: []float64{1}}}).
				WithVertical(vertical).View(c))
		}
	}
}

func TestBarChartHugeArguments(t *testing.T) {
	for _, n := range hugeArguments {
		for _, width := range []int{0, 80} {
			c := Canvas{}.WithWidth(width)

			bounded(t, fmt.Sprintf("WithWidth(%d) at width %d", n, width), func() string {
				return NewBarChart(regions).WithWidth(n).View(c)
			})
			bounded(t, fmt.Sprintf("WithHeight(%d) upright at width %d", n, width), func() string {
				return NewBarChart(regions).WithVertical(true).WithHeight(n).View(c)
			})
			bounded(t, fmt.Sprintf("WithHeight(%d) and WithWidth(%d) upright at width %d", n, n, width), func() string {
				return weeks().WithVertical(true).WithHeight(n).WithWidth(n).View(c)
			})
		}
	}

	bounded(t, "WithHeight(MaxInt/8+1) upright", func() string {
		return NewBarChart(regions).WithVertical(true).WithHeight(math.MaxInt/8 + 1).View(Canvas{}.WithWidth(80))
	})
}

// A number is printed whole or not at all, at every width.
func TestBarChartNeverCutsAValue(t *testing.T) {
	for _, chart := range []BarChart{NewBarChart(regions), weeks(), NewBarChart(regions).WithVertical(true), weeks().WithVertical(true)} {
		for width := 1; width <= 60; width++ {
			got := layout.Strip(chart.View(Canvas{}.WithWidth(width)))

			for field := range strings.FieldsSeq(got) {
				if strings.ContainsAny(field[:1], "-0123456789") && !slices.Contains([]string{"1,284", "842", "366", "58", "1,104", "790.5", "212"}, field) {
					t.Errorf("View at width %d holds %q, a value cut short:\n%s", width, field, got)
				}
			}
		}
	}
}

// ASCII has no parts of a cell: a column rounds to whole cells, even
// where the output has colors.
func TestBarChartUprightASCII(t *testing.T) {
	c := pinned(io.Discard).WithGlyphs(GlyphsASCII()).WithColorLevel(color.LevelTrueColor).Canvas()
	got := layout.Strip(NewBarChart([]DataPoint{{Value: 8}, {Value: 3}, {Value: -1}}).WithVertical(true).WithHeight(4).WithValues(false).View(c))
	want := "#####\n#####\n#####  #####\n              #####"

	if got != want {
		t.Errorf("upright bars in ASCII:\n%s\nwant:\n%s", got, want)
	}
}
