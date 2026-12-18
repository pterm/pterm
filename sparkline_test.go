package pterm

import (
	"io"
	"math"
	"strings"
	"testing"

	"atomicgo.dev/color"
)

// latency is the series of the style guide.
var latency = []float64{2, 3, 3, 4, 5, 6, 7, 8, 7, 6, 5, 4, 3, 2, 2, 1, 2, 3, 5, 4, 3, 2, 2, 3}

func TestSparklineSnapshots(t *testing.T) {
	snapshot(t, "sparklines", func(out *Output) {
		out.Println(NewSparkline(latency).WithLabel("Latency").WithValue("42 ms").WithHint("p95, last 24 hours"))
		out.Println(NewSparkline([]float64{1, 1, 1, 8, 1, 1, 2, 2, 1, 1, 6, 1, 7.2, 1, 1, 1}).
			WithLabel("CPU cores").WithWarningAt(0.75).WithDangerAt(0.9).WithHint("each column toned by its own level"))
	})
}

func TestSparklineLayout(t *testing.T) {
	nan := math.NaN()

	tests := []struct {
		name  string
		spark Sparkline
		width int
		want  string
	}{
		{"zero sparkline", Sparkline{}, 0, ""},
		{"only a label", Sparkline{}.WithLabel("Load"), 0, "Load"},
		{"one value", NewSparkline([]float64{3}), 0, "█"},
		{"zero draws the smallest column", NewSparkline([]float64{0, 4, 8}), 0, "▁▅█"},
		{"all equal", NewSparkline([]float64{5, 5, 5}), 0, "███"},
		{"all zero", NewSparkline([]float64{0, 0}), 0, "▁▁"},
		{"negative values scale from the smallest", NewSparkline([]float64{-4, 0, 4}), 0, "▁▅█"},
		{"only negative values", NewSparkline([]float64{-4, -2}), 0, "▁▅"},
		{"values that are no number leave a gap", NewSparkline([]float64{1, nan, math.Inf(1), math.Inf(-1), 2}), 0, "▅   █"},
		{"a gap at the end is trimmed", NewSparkline([]float64{1, nan}), 0, "█"},
		{"a fixed scale", NewSparkline([]float64{0, 5, 10, 20}).WithScale(0, 20), 0, "▁▃▅█"},
		{"values outside the scale", NewSparkline([]float64{-5, 30}).WithScale(0, 20), 0, "▁█"},
		{"a scale that is no scale", NewSparkline([]float64{0, 4, 8}).WithScale(5, 5), 0, "▁▅█"},
		{"a scale with NaN", NewSparkline([]float64{0, 4, 8}).WithScale(nan, 5), 0, "▁▅█"},
		{"label, value and hint", NewSparkline([]float64{1, 2}).WithLabel("Load").WithValue("2.0").WithHint("1 min"), 0, "Load   ▅█  2.0  1 min"},
		{"values that span more than a float64", NewSparkline([]float64{1e308, -1e308, 0, 5}), 0, "█▁▅▅"},
		{"without values the value stands at the label", NewSparkline(nil).WithLabel("L").WithValue("v"), 0, "L   v"},
		{"only a value", NewSparkline(nil).WithValue("v"), 0, "v"},
		{"text is cleaned", NewSparkline([]float64{1}).WithLabel("a\nb").WithValue("c\x1b[2Kd"), 0, "a b   █  cd"},
		{
			"full width", NewSparkline(latency).WithLabel("Latency").WithValue("42 ms").WithHint("p95"), 0,
			"Latency   ▃▄▄▅▅▆▇█▇▆▅▅▄▃▃▂▃▄▅▅▄▃▃▄  42 ms  p95",
		},
		{
			"the oldest columns go first", NewSparkline(latency).WithLabel("Latency").WithValue("42 ms").WithHint("p95"), 30,
			"Latency   ▃▄▅▅▄▃▃▄  42 ms  p95",
		},
		{
			"down to eight, then the hint", NewSparkline(latency).WithLabel("Latency").WithValue("42 ms").WithHint("p95"), 27,
			"Latency   ▃▂▃▄▅▅▄▃▃▄  42 ms",
		},
		{
			"then the label is cut", NewSparkline(latency).WithLabel("Latency").WithValue("42 ms"), 20,
			"L…   ▃▄▅▅▄▃▃▄  42 ms",
		},
		{"then the line narrows", NewSparkline(latency).WithLabel("Latency").WithValue("42 ms"), 10, "▃▃▄  42 ms"},
		{"the value stays", NewSparkline(latency).WithValue("42 ms"), 5, "42 ms"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.spark.View(Canvas{}.WithWidth(tt.width)); got != tt.want {
				t.Errorf("View at width %d:\n%q\nwant:\n%q", tt.width, got, tt.want)
			}
		})
	}

	ascii := pinned(io.Discard).WithGlyphs(GlyphsASCII()).Canvas()
	if got, want := NewSparkline([]float64{0, 1, 2, 3, 4, 5, 6, 7}).View(ascii), "_.:-=+*#"; got != want {
		t.Errorf("the ramp in ASCII = %q; want %q", got, want)
	}
}

func TestSparklineTones(t *testing.T) {
	c := pinned(io.Discard).WithColorLevel(color.LevelTrueColor).Canvas()
	values := []float64{1, 8, 10}

	tests := []struct {
		name  string
		spark Sparkline
		want  string
	}{
		{"accent", NewSparkline(values), c.Sprint(ToneAccent, "▂▇█")},
		{"an own tone", NewSparkline(values).WithTone(ToneInfo), c.Sprint(ToneInfo, "▂▇█")},
		{
			"thresholds tone each column", NewSparkline(values).WithWarningAt(0.75).WithDangerAt(0.95),
			c.Sprint(ToneSuccess, "▂") + c.Sprint(ToneWarning, "▇") + c.Sprint(ToneDanger, "█"),
		},
		{
			"a threshold of NaN is none", NewSparkline(values).WithDangerAt(0.95).WithDangerAt(math.NaN()),
			c.Sprint(ToneAccent, "▂▇█"),
		},
		{
			"an own tone below the thresholds", NewSparkline(values).WithTone(ToneInfo).WithWarningAt(0.75),
			c.Sprint(ToneInfo, "▂") + c.Sprint(ToneWarning, "▇█"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.spark.View(c); got != tt.want {
				t.Errorf("View = %q; want %q", got, tt.want)
			}
		})
	}
}

func TestSparklineIsImmutable(t *testing.T) {
	values := []float64{1, 2, 3}
	base := NewSparkline(values)
	before := base.String()

	_ = base.WithLabel("x").WithValue("y").WithHint("z").WithTone(ToneDanger).
		WithScale(0, 9).WithWarningAt(0.1).WithDangerAt(0.2)

	if got := base.String(); got != before {
		t.Errorf("an option changed the sparkline it was called on: %q; want %q", got, before)
	}
}

func FuzzSparkline(f *testing.F) {
	f.Add("Latency", "42 ms", "p95", 2.0, -1.0, math.NaN(), 40)
	f.Add("日本語", "\x1b[31mred\x1b[0m", "line\nbreak", math.Inf(1), 0.0, 3.0, 7)
	f.Add("", "", "", 0.0, 0.0, 0.0, 1)

	f.Fuzz(func(t *testing.T, label, value, hint string, a, b, d float64, width int) {
		width = min(max(width, 0), 200)
		values := []float64{a, b, d, a + b, b - d, 0}

		sparkline := NewSparkline(values).WithLabel(label).WithValue(value).WithHint(hint).
			WithScale(a, b).WithWarningAt(d)

		for _, c := range fuzzCanvases(width) {
			got := sparkline.View(c)
			checkView(t, c, got)

			if strings.Contains(got, "\n") {
				t.Fatalf("a sparkline of more than one line: %q", got)
			}
		}
	})
}

func TestSparklineCleansCallerText(t *testing.T) {
	for _, c := range fuzzCanvases(80) {
		checkView(t, c, NewSparkline([]float64{1, 2}).WithLabel(hostileText).WithValue(hostileText).WithHint(hostileText).View(c))
	}
}
