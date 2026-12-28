package pterm

import (
	"fmt"
	"io"
	"math"
	"strings"
	"testing"

	"atomicgo.dev/color"
)

func TestMeterSnapshots(t *testing.T) {
	snapshot(t, "meters", func(out *Output) {
		out.Println(NewMeter(2.1, 6.2).WithLabel("Disk").WithHint("2.1 of 6.2 GB"))
		out.Println(NewMeter(13, 16).WithLabel("Memory").WithHint("13.0 of 16 GB"))
		out.Println(NewMeter(0, 8).WithLabel("Swap").WithHint("unused"))
	})

	snapshot(t, "thresholds", func(out *Output) {
		for _, used := range []float64{0.34, 0.81, 0.96} {
			out.Println(NewMeter(used, 1).WithWarningAt(0.75).WithDangerAt(0.9).WithHint("of the budget"))
		}
	})
}

func TestMeterLayout(t *testing.T) {
	disk := NewMeter(2.1, 6.2).WithLabel("Disk").WithHint("2.1 of 6.2 GB")

	tests := []struct {
		name  string
		meter Meter
		width int
		want  string
	}{
		{"zero meter", Meter{}, 0, "▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁    0%"},
		{"label, bar, percentage and hint", disk, 0, "Disk   ▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁   34%  2.1 of 6.2 GB"},
		{"full", NewMeter(6, 6).WithBarWidth(4), 0, "▄▄▄▄  100%"},
		{"almost full stays below 100%", NewMeter(0.999, 1).WithBarWidth(4), 0, "▄▄▄▄   99%"},
		{"a little shows 1%", NewMeter(0.001, 1).WithBarWidth(4), 0, "▁▁▁▁    1%"},
		{"above the total is full", NewMeter(9, 6).WithBarWidth(4), 0, "▄▄▄▄  100%"},
		{"below zero is empty", NewMeter(-2, 6).WithBarWidth(4), 0, "▁▁▁▁    0%"},
		{"a total of zero is empty", NewMeter(2, 0).WithBarWidth(4), 0, "▁▁▁▁    0%"},
		{"a negative total is empty", NewMeter(2, -1).WithBarWidth(4), 0, "▁▁▁▁    0%"},
		{"NaN is empty", NewMeter(math.NaN(), 1).WithBarWidth(4), 0, "▁▁▁▁    0%"},
		{"an infinite value is full", NewMeter(math.Inf(1), 1).WithBarWidth(4), 0, "▄▄▄▄  100%"},
		{"an infinite total is empty", NewMeter(1, math.Inf(1)).WithBarWidth(4), 0, "▁▁▁▁    0%"},
		{"a bar width of zero is the default", NewMeter(1, 2).WithBarWidth(0), 0, "▄▄▄▄▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁   50%"},
		{"a negative bar width is the default", NewMeter(1, 2).WithBarWidth(-3), 0, "▄▄▄▄▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁   50%"},
		{"label and hint are cleaned", NewMeter(1, 2).WithBarWidth(2).WithLabel("a\tb\nc").WithHint("x\x1b[2Ky"), 0, "a       b c   ▄▁   50%  xy"},
		{"wide characters", NewMeter(1, 2).WithBarWidth(2).WithLabel("日本"), 0, "日本   ▄▁   50%"},
		{"fits at its full width", disk, 52, "Disk   ▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁   34%  2.1 of 6.2 GB"},
		{"the bar shrinks first", disk, 40, "Disk   ▄▄▄▄▁▁▁▁▁▁▁▁   34%  2.1 of 6.2 GB"},
		{"down to eight cells, then the hint goes", disk, 30, "Disk   ▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁   34%"},
		{"then the label is cut", NewMeter(1, 2).WithLabel("Memory usage"), 20, "Me…   ▄▄▄▄▁▁▁▁   50%"},
		{"then the label goes", NewMeter(1, 2).WithLabel("Memory usage"), 14, "▄▄▄▄▁▁▁▁   50%"},
		{"then the bar shrinks", NewMeter(1, 2).WithLabel("Memory usage"), 9, "▄▄▁   50%"},
		{"the percentage stays", NewMeter(1, 2).WithLabel("Memory"), 4, "50%"},
		{"the label goes before the percentage", NewMeter(1, 2).WithLabel("M"), 5, "50%"},
		{"a percentage without room goes as a whole", NewMeter(1, 2), 2, "▄▁"},
		{"for as much bar as fits", NewMeter(1, 2).WithLabel("Memory").WithHint("h"), 1, "▄"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.meter.View(Canvas{}.WithWidth(tt.width)); got != tt.want {
				t.Errorf("View at width %d:\n%q\nwant:\n%q", tt.width, got, tt.want)
			}
		})
	}
}

func TestMeterTones(t *testing.T) {
	c := pinned(io.Discard).WithColorLevel(color.LevelTrueColor).Canvas()
	// The opening sequence of tone, followed by the first cell of fill.
	fill := func(tone Tone) string { return strings.Split(c.Sprint(tone, "▄"), "▄")[0] + "▄" }

	tests := []struct {
		name  string
		meter Meter
		want  Tone
	}{
		{"accent by default", NewMeter(1, 2), ToneAccent},
		{"an own tone", NewMeter(1, 2).WithTone(ToneInfo), ToneInfo},
		{"success below a threshold", NewMeter(1, 2).WithWarningAt(0.75), ToneSuccess},
		{"an own tone below a threshold", NewMeter(1, 2).WithDangerAt(0.9).WithTone(ToneInfo), ToneInfo},
		{"warning at the warning ratio", NewMeter(3, 4).WithWarningAt(0.75).WithDangerAt(0.9), ToneWarning},
		{"danger at the danger ratio", NewMeter(9, 10).WithWarningAt(0.75).WithDangerAt(0.9), ToneDanger},
		{"danger is checked first, in any order", NewMeter(9, 10).WithDangerAt(0.9).WithWarningAt(0.75), ToneDanger},
		{"danger without a warning", NewMeter(1, 1).WithDangerAt(0.5), ToneDanger},
		{"a ratio that is NaN removes the threshold", NewMeter(1, 1).WithWarningAt(0.5).WithWarningAt(math.NaN()), ToneAccent},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.meter.WithBarWidth(2).View(c)
			if want := fill(tt.want); !strings.HasPrefix(got, want) {
				t.Errorf("View = %q; want the fill in %v, %q", got, tt.want, want)
			}
		})
	}
}

// The meter and the bar it shares hold the shape of the style guide: a
// half-height fill on a hairline track, in ASCII a fill of = on a track of
// -.
func TestDrawBar(t *testing.T) {
	ascii := pinned(io.Discard).WithGlyphs(GlyphsASCII()).Canvas()

	tests := []struct {
		name     string
		c        Canvas
		fraction float64
		width    int
		want     string
	}{
		{"unicode", Canvas{}, 0.34, 24, "▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁"},
		{"ascii", ascii, 0.5, 6, "===---"},
		{"no width", Canvas{}, 0.5, 0, ""},
		{"negative width", Canvas{}, 0.5, -2, ""},
		{"a fraction above one", Canvas{}, 3, 4, "▄▄▄▄"},
	}

	for _, tt := range tests {
		if got := drawBar(tt.c, tt.fraction, tt.width, ToneAccent); got != tt.want {
			t.Errorf("drawBar(%s, %v, %d) = %q; want %q", tt.name, tt.fraction, tt.width, got, tt.want)
		}
	}

	c := pinned(io.Discard).WithColorLevel(color.LevelTrueColor).Canvas()
	want := c.Sprint(ToneWarning, "▄") + c.Sprint(ToneBorder, "▁")

	if got := drawBar(c, 0.5, 2, ToneWarning); got != want {
		t.Errorf("drawBar in color = %q; want the fill in its tone and the track in the border tone, %q", got, want)
	}
}

func TestMeterIsImmutable(t *testing.T) {
	base := NewMeter(1, 2)
	before := base.String()

	_ = base.WithLabel("x").WithHint("y").WithTone(ToneDanger).WithWarningAt(0.1).WithDangerAt(0.2).WithBarWidth(3)

	if got := base.String(); got != before {
		t.Errorf("an option changed the meter it was called on: %q; want %q", got, before)
	}
}

func FuzzMeter(f *testing.F) {
	f.Add("Disk", "2.1 of 6.2 GB", 2.1, 6.2, 24, 40)
	f.Add("日本語", "\x1b[31mred\x1b[0m", -1.0, 0.0, 0, 7)
	f.Add("\t\x00", "line\nbreak", math.NaN(), math.Inf(1), -5, 1)

	f.Fuzz(func(t *testing.T, label, hint string, value, total float64, bar, width int) {
		width = min(max(width, 0), 200)
		bar = min(bar, 200)

		meter := NewMeter(value, total).WithLabel(label).WithHint(hint).WithBarWidth(bar).WithWarningAt(0.5)

		for _, c := range fuzzCanvases(width) {
			got := meter.View(c)
			checkView(t, c, got)

			if strings.Contains(got, "\n") {
				t.Fatalf("a meter of more than one line: %q", got)
			}
		}
	})
}

func TestMeterCleansCallerText(t *testing.T) {
	for _, c := range fuzzCanvases(80) {
		checkView(t, c, NewMeter(1, 2).WithLabel(hostileText).WithHint(hostileText).View(c))
	}
}

func TestMeterHugeArguments(t *testing.T) {
	for _, n := range hugeArguments {
		for _, width := range []int{0, 80} {
			bounded(t, fmt.Sprintf("WithBarWidth(%d) at width %d", n, width), func() string {
				return NewMeter(1, 2).WithBarWidth(n).View(Canvas{}.WithWidth(width))
			})
		}
	}
}

// A number is printed whole or not at all, at every width.
func TestMeterNeverCutsItsPercentage(t *testing.T) {
	for _, meter := range []Meter{NewMeter(1, 3), NewMeter(1, 3).WithLabel("Disk").WithHint("one of three")} {
		for width := 1; width <= 40; width++ {
			got := meter.View(Canvas{}.WithWidth(width))
			if strings.ContainsAny(strings.ReplaceAll(got, "33%", ""), "0123456789%") {
				t.Errorf("View at width %d = %q; want the percentage whole or not at all", width, got)
			}
		}
	}
}
