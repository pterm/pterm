package pterm

import (
	"io"
	"testing"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/vttest"
)

// cleanup is the summary of the style guide.
var cleanup = []Pair{
	{Value: 3, Key: "removed"},
	{Value: 1, Key: "skipped"},
	{Value: "12.4 MB", Key: "freed"},
}

func TestSummarySnapshots(t *testing.T) {
	snapshotView(t, "cleanup", NewSummary(cleanup))
	snapshotView(t, "tone", NewSummary(append(cleanup, Pair{Value: "in 4.2s"})).WithTone(ToneSuccess))
}

func TestSummaryLayout(t *testing.T) {
	tests := []struct {
		name    string
		summary Summary
		width   int
		want    string
	}{
		{"figures and what they count", NewSummary(cleanup), 80, "3 removed · 1 skipped · 12.4 MB freed"},
		{"a pair with one field is plain text", NewSummary([]Pair{{Value: 3}, {Key: "done"}}), 80, "3 · done"},
		{"zero pairs are skipped", NewSummary([]Pair{{}, {Value: 1, Key: "x"}}), 80, "1 x"},
		{"a Viewer as the figure", NewSummary([]Pair{{Value: NewChip("3"), Key: "x"}}), 80, "[3] x"},
		{"breaks between facts", NewSummary(cleanup), 24, "3 removed · 1 skipped\n12.4 MB freed"},
		{"an unknown width breaks nothing", NewSummary(cleanup), 0, "3 removed · 1 skipped · 12.4 MB freed"},
		{"a nil pointer Viewer reads <nil>", NewSummary([]Pair{{Value: (*Chip)(nil), Key: "x"}}), 80, "<nil> x"},
		{"the zero Summary", Summary{}, 80, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := pinned(io.Discard).WithWidth(tt.width).Canvas()

			if got := tt.summary.View(c); got != tt.want {
				t.Errorf("View at width %d = %q; want %q", tt.width, got, tt.want)
			}
		})
	}
}

func TestSummaryTones(t *testing.T) {
	c := pinned(io.Discard).WithColorLevel(color.Level16).Canvas()

	tests := []struct {
		name    string
		summary Summary
		want    string
	}{
		{"bold accent figures, muted labels", NewSummary(cleanup[:1]), "\x1b[1;36m3\x1b[22;39m removed"},
		{"a tone", NewSummary(cleanup[:1]).WithTone(ToneDanger), "\x1b[1;91m3\x1b[22;39m removed"},
	}

	for _, tt := range tests {
		if got := tt.summary.View(c); got != tt.want {
			t.Errorf("%s: View on 16 colors = %q; want %q", tt.name, got, tt.want)
		}
	}
}

func TestSummaryCleansCallerText(t *testing.T) {
	tests := map[string]Summary{
		"figure and label": NewSummary([]Pair{{Value: hostile, Key: hostile}}),
		"a label alone":    NewSummary([]Pair{{Key: hostile}}),
		"a figure alone":   NewSummary([]Pair{{Value: hostile}}),
	}

	for name, s := range tests {
		noControls(t, name, s.View(Canvas{}))
		noControls(t, name+" at width 20", s.View(Canvas{}.WithWidth(20)))
	}
}

func FuzzSummary(f *testing.F) {
	f.Add("removed", "3", 40)
	f.Add("日本語", "\x1b[31mred\x1b[0m\t", 3)
	f.Add("", "", 0)

	f.Fuzz(func(t *testing.T, key, value string, width int) {
		width = min(max(width, 0), 120)

		got := NewSummary([]Pair{{Key: key, Value: value}, {Value: value}, {Key: key}}).View(Canvas{}.WithWidth(width))
		vttest.NoEscapes(t, got)

		noControls(t, "fuzz", got)
		fits(t, got, width)
	})
}
