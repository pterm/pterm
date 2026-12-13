package pterm

import (
	"io"
	"math"
	"strings"
	"testing"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/layout"
)

// requests is the heatmap of the style guide: requests per second by day
// and time of day.
func requests() Heatmap {
	return NewHeatmap([][]float64{
		{2, 3, 2, 4, 3, 5, 9},
		{18, 20, 19, 17, 11, 4, 5},
		{31, 44, 46, 48, 35, 12, 6},
		{10, 12, 11, 22, 25, 33, 14},
	}).
		WithAxes([]string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}, []string{"00-06", "06-12", "12-18", "18-24"}).
		WithUnit("requests/s")
}

func TestHeatmapSnapshots(t *testing.T) {
	snapshotView(t, "requests", requests())
	snapshotView(t, "values", requests().WithValues(true).WithLegend(false))
	snapshotView(t, "gradient", requests().WithGradient(ToneSuccess, ToneWarning, ToneDanger))
}

func TestHeatmapLayout(t *testing.T) {
	nan := math.NaN()

	tests := []struct {
		name  string
		h     Heatmap
		width int
		want  string
	}{
		{"zero heatmap", Heatmap{}, 0, ""},
		{"rows without cells", NewHeatmap([][]float64{{}, {}}), 0, ""},
		{"heights carry the value without colors", NewHeatmap([][]float64{{0, 1, 2, 3, 4}}).WithLegend(false), 0, "▁▁▁ ▂▂▂ ▄▄▄ ▆▆▆ ███"},
		{"a legend from the lowest to the highest value", NewHeatmap([][]float64{{0, 48}}), 0, "▁▁▁ ███\n\n0 ▁▁▁▂▂▂▄▄▄▆▆▆███ 48"},
		{"the unit stands behind the highest value", NewHeatmap([][]float64{{1, 2}}).WithUnit("req/s"), 0, "▁▁▁ ███\n\n1 ▁▁▁▂▂▂▄▄▄▆▆▆███ 2 req/s"},
		{"all values equal take the middle step", NewHeatmap([][]float64{{5, 5}}).WithLegend(false), 0, "▄▄▄ ▄▄▄"},
		{"missing cells and no numbers stay empty", NewHeatmap([][]float64{{1, nan, 3}, {2}}).WithLegend(false), 0, "▁▁▁     ███\n▄▄▄"},
		{"only cells that are no number", NewHeatmap([][]float64{{nan, math.Inf(1)}}), 0, ""},
		{
			"axes", NewHeatmap([][]float64{{1, 2}, {3, 4}}).WithAxes([]string{"a", "b"}, []string{"one", "two"}).WithLegend(false), 0,
			"      a   b\none   ▁▁▁ ▂▂▂\ntwo   ▆▆▆ ███",
		},
		{
			"labels past the data are ignored", NewHeatmap([][]float64{{1}}).WithAxes([]string{"a", "b"}, []string{"one", "two"}).WithLegend(false), 0,
			"      a\none   ▄▄▄",
		},
		{
			"fewer labels than rows", NewHeatmap([][]float64{{1}, {2}}).WithAxes(nil, []string{"one"}).WithLegend(false), 0,
			"one   ▁▁▁\n      ███",
		},
		{
			"a wide column label widens the tiles", NewHeatmap([][]float64{{1, 2}}).WithAxes([]string{"00-06", "06-12"}, nil).WithLegend(false), 0,
			"00-06 06-12\n▁▁▁▁▁ █████",
		},
		{"numbers in place of tiles", NewHeatmap([][]float64{{1, 1284}}).WithValues(true).WithLegend(false), 0, "    1 1,284"},
		{"rows of no number take no line", NewHeatmap([][]float64{{nan}, {nan}}), 0, ""},
		{"nor lead or end the heatmap", NewHeatmap([][]float64{{nan}, {1}, {nan}}).WithLegend(false), 0, "▄▄▄"},
		{
			"column labels wider than their tiles thin out, whole",
			NewHeatmap([][]float64{{1, 2, 3}}).WithAxes([]string{"Mon", "Tue", "Wed"}, []string{"00-06"}).WithLegend(false), 14,
			"        Mon\n00-06   ▁ ▄ █",
		},
		{
			"every second column label stands where it fits",
			NewHeatmap([][]float64{{1, 2, 3, 4, 5, 6}}).WithAxes([]string{"10", "11", "12", "13", "14", "15"}, []string{"x"}).WithLegend(false), 15,
			"    10  12  14\nx   ▁ ▂ ▄ ▆ █ █",
		},
		{
			"a column label that the cut grid would cut goes",
			NewHeatmap([][]float64{{1, 2, 3, 4, 5, 6}}).WithAxes([]string{"10", "11", "12", "13", "14", "15"}, nil).WithLegend(false), 9,
			"10  12\n▁ ▂ ▄ ▆ █",
		},
		{
			"no column label wider than the grid",
			NewHeatmap([][]float64{{1, 2}}).WithAxes([]string{"October"}, nil).WithLegend(false), 3,
			"▁ █",
		},
		{"labels are cleaned", NewHeatmap([][]float64{{1}}).WithAxes([]string{"a\nb"}, []string{"x\x1b[2Ky"}).WithLegend(false), 0, "     a b\nxy   ▄▄▄"},
		{
			"narrow: the tiles narrow", NewHeatmap([][]float64{{1, 2, 3, 4}}).WithAxes(nil, []string{"label"}).WithLegend(false), 15,
			"label   ▁ ▂ ▆ █",
		},
		{
			"then the labels are cut, without an ellipsis", NewHeatmap([][]float64{{1, 2, 3, 4}}).WithAxes(nil, []string{"label"}).WithLegend(false), 12,
			"la   ▁ ▂ ▆ █",
		},
		{
			"numbers give way to tiles", NewHeatmap([][]float64{{1000, 2000}}).WithValues(true).WithLegend(false), 7,
			"▁▁▁ ███",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.h.View(Canvas{}.WithWidth(tt.width)); got != tt.want {
				t.Errorf("View at width %d:\n%s\nwant:\n%s", tt.width, got, tt.want)
			}
		})
	}

	ascii := pinned(io.Discard).WithGlyphs(GlyphsASCII()).Canvas()
	if got, want := NewHeatmap([][]float64{{0, 1, 2, 3, 4}}).WithLegend(false).View(ascii), "... ::: === *** ###"; got != want {
		t.Errorf("heights in ASCII = %q; want %q", got, want)
	}
}

// The ramp of the default heatmap follows the primary tone of the theme,
// five steps from near the background to beyond the primary color.
func TestHeatmapRamp(t *testing.T) {
	steps := func(c Canvas) []string {
		row := NewHeatmap([][]float64{{0, 1, 2, 3, 4}}).WithLegend(false).View(c)

		var out []string

		for tile := range strings.SplitSeq(layout.Strip(row), " ") {
			if tile != "" {
				out = append(out, tile)
			}
		}

		return out
	}

	out := pinned(io.Discard).WithColorLevel(color.LevelTrueColor)

	for _, theme := range []Theme{ThemeDark(), ThemeLight()} {
		c := out.WithTheme(theme).Canvas()
		ramp := primaryRamp(c)

		// The 256-color entry of the step is its own.
		if got, want := color.RGB(ramp[3].fixed.RGB()), color.RGB(toneColor(c, TonePrimary).RGB()); got != want {
			t.Errorf("step 4 of the ramp = %v; want the primary color %v", got, want)
		}

		row := NewHeatmap([][]float64{{0, 1, 2, 3, 4}}).WithLegend(false).View(c)
		for i, tone := range ramp {
			if want := c.Sprint(tone, "▄▄▄"); !strings.Contains(row, want) {
				t.Errorf("step %d of the ramp is missing from %q; want %q", i, row, want)
			}
		}

		if got := len(steps(c)); got != heatSteps {
			t.Errorf("tiles = %d; want %d", got, heatSteps)
		}
	}

	brand := out.WithTheme(ThemeDark().WithColor(TonePrimary, color.Hex(0xFF5F00))).Canvas()
	if got := primaryRamp(brand)[3]; got != FixedTone(color.Hex(0xFF5F00)) {
		t.Errorf("the ramp of a theme with another primary color = %v; want it built on that color", got)
	}

	// At 256 colors the built-in primary color takes the entries that
	// were checked by eye, and another primary color the nearest ones.
	for _, tt := range []struct {
		theme Theme
		want  [heatSteps]color.Color
	}{
		{ThemeDark(), [heatSteps]color.Color{color.Index(237), color.Index(60), color.Index(61), color.Index(105), color.Index(147)}},
		{ThemeLight(), [heatSteps]color.Color{color.Index(189), color.Index(147), color.Index(105), color.Index(63), color.Index(56)}},
	} {
		c := out.WithColorLevel(color.Level256).WithTheme(tt.theme).Canvas()

		var got [heatSteps]color.Color
		for i, tone := range primaryRamp(c) {
			got[i] = tone.fixed.Convert(color.Level256)
		}

		if got != tt.want {
			t.Errorf("the ramp at 256 colors on %v = %v; want %v", tt.theme.base, got, tt.want)
		}
	}

	if got := primaryRamp(brand)[0].fixed.Convert(color.Level256); got == color.Index(237) {
		t.Errorf("the darkest step of the ramp of another primary color at 256 colors = %v; want the nearest entry, not the checked one", got)
	}

	// At 16 colors the ramp is the primary tone, and heights carry the
	// value.
	sixteen := out.WithColorLevel(color.Level16).Canvas()
	if got, want := NewHeatmap([][]float64{{0, 4}}).WithLegend(false).View(sixteen), sixteen.Sprint(TonePrimary, "▁▁▁"); !strings.HasPrefix(got, want) {
		t.Errorf("a heatmap at 16 colors = %q; want it to start with %q", got, want)
	}
}

func TestHeatmapGradient(t *testing.T) {
	out := pinned(io.Discard)
	truecolor := out.WithColorLevel(color.LevelTrueColor).Canvas()
	sixteen := out.WithColorLevel(color.Level16).Canvas()

	h := NewHeatmap([][]float64{{0, 1, 2, 3, 4}}).WithLegend(false).WithGradient(ToneSuccess, ToneWarning, ToneDanger)

	got := h.View(truecolor)
	for _, end := range []Tone{ToneSuccess, ToneWarning, ToneDanger} {
		if want := truecolor.Sprint(FixedTone(toneColor(truecolor, end)), "▄▄▄"); !strings.Contains(got, want) {
			t.Errorf("a gradient in true color = %q; want a stop in %v, %q", got, end, want)
		}
	}

	// With 16 colors there is nothing between the stops: each tile takes
	// the nearest one.
	want := sixteen.Sprint(ToneSuccess, "▁▁▁") + " " + sixteen.Sprint(ToneSuccess, "▂▂▂") + " " +
		sixteen.Sprint(ToneWarning, "▄▄▄") + " " + sixteen.Sprint(ToneDanger, "▆▆▆") + " " + sixteen.Sprint(ToneDanger, "███")

	if got := layout.Strip(h.View(sixteen)); got != layout.Strip(want) {
		t.Errorf("a gradient at 16 colors = %q; want %q", got, want)
	}

	if got := h.View(sixteen); !strings.Contains(got, sixteen.Sprint(ToneWarning, "▄▄▄")) {
		t.Errorf("a gradient at 16 colors = %q; want the middle tile in the middle stop", got)
	}

	// A value prints in the color of its tile; the two lowest steps of the
	// ramp of the theme are too faint for text and use the muted tone.
	numbers := NewHeatmap([][]float64{{0, 4}}).WithValues(true).WithLegend(false).View(truecolor)
	if want := truecolor.Sprint(ToneMuted, "0"); !strings.Contains(numbers, want) {
		t.Errorf("the lowest number = %q; want it muted, %q", numbers, want)
	}
}

func TestHeatmapIsImmutable(t *testing.T) {
	base := requests()
	before := base.String()

	_ = base.WithAxes(nil, nil).WithGradient(ToneDanger, ToneInfo).WithValues(true).WithLegend(false).WithUnit("x")

	if got := base.String(); got != before {
		t.Errorf("an option changed the heatmap it was called on:\n%s\nwant:\n%s", got, before)
	}
}

func FuzzHeatmap(f *testing.F) {
	f.Add("Mon", "00-06", "req/s", 1.0, 48.0, math.NaN(), 40, true)
	f.Add("日本語", "\x1b[31mred\x1b[0m", "\t\n", math.Inf(1), -3.0, 0.0, 7, false)
	f.Add("", "", "", 1e300, -1e300, 5e-324, 1, true)

	f.Fuzz(func(t *testing.T, x, y, unit string, a, b, d float64, width int, values bool) {
		width = min(max(width, 0), 160)

		h := NewHeatmap([][]float64{{a, b, d}, {d}, {b, a}}).
			WithAxes([]string{x, y}, []string{y, x, x + y}).WithUnit(unit).WithValues(values)

		for _, c := range fuzzCanvases(width) {
			checkView(t, c, h.View(c))
		}
	})
}

func TestHeatmapCleansCallerText(t *testing.T) {
	for _, c := range fuzzCanvases(80) {
		h := NewHeatmap([][]float64{{1, 2}}).WithAxes([]string{hostileText}, []string{hostileText}).WithUnit(hostileText)
		checkView(t, c, h.View(c))
		checkView(t, c, h.WithValues(true).View(c))
	}
}

// A value is printed whole or not at all: the legend gives way as a whole.
func TestHeatmapLegend(t *testing.T) {
	h := NewHeatmap([][]float64{{1, 2, 3}, {4, 5, 48}}).
		WithAxes([]string{"Mon", "Tue", "Wed"}, []string{"00-06", "06-12"}).WithUnit("requests/s")

	tests := []struct {
		width int
		want  string
	}{
		{40, "        1 ▁▁▁▂▂▂▄▄▄▆▆▆███ 48 requests/s"},
		{30, "        1 ▁▁▁▂▂▂▄▄▄▆▆▆███ 48"},
		{25, "        1 ▁▁▂▂▄▄▆▆██ 48"},
		{20, "        1 ▁▂▄▆█ 48"},
		{14, "1 ▁▂▄▆█ 48"},
		{6, ""},
	}

	for _, tt := range tests {
		got := h.View(Canvas{}.WithWidth(tt.width))

		legend := ""
		if _, after, ok := strings.Cut(got, "\n\n"); ok {
			legend = after
		}

		if legend != tt.want {
			t.Errorf("the legend at width %d = %q; want %q\n%s", tt.width, legend, tt.want, got)
		}
	}
}
