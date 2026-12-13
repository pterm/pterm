package pterm

import (
	"io"
	"strings"
	"testing"

	"github.com/pterm/pterm/internal/layout"
	"github.com/pterm/pterm/internal/vttest"
)

// pipeline is the checklist of the style guide, with a running entry.
var pipeline = []CheckItem{
	{Text: "Lint", State: CheckDone},
	{Text: "Unit tests", State: CheckDone, Hint: "1,204 passed"},
	{Text: "Integration tests", State: CheckFailed, Hint: "2 of 86 failed"},
	{Text: "Publish", State: CheckRunning},
	{Text: "Deploy"},
	{Text: "Smoke tests", State: CheckSkipped, Hint: "skipped"},
	{Text: "Notify the release channel and every subscriber of the changelog", Hint: "after the deploy"},
}

func TestChecklistSnapshots(t *testing.T) {
	snapshotView(t, "pipeline", NewChecklist(pipeline))
}

func TestChecklistLayout(t *testing.T) {
	tests := []struct {
		name  string
		list  Checklist
		width int
		want  string
	}{
		{"no entries", NewChecklist(nil), 80, ""},
		{
			"every state", NewChecklist(pipeline[:6]), 80,
			"✓ Lint\n✓ Unit tests  1,204 passed\n✗ Integration tests  2 of 86 failed\n● Publish\n○ Deploy\n– Smoke tests  skipped",
		},
		{"a state that is none is pending", NewChecklist([]CheckItem{{Text: "a", State: CheckState(42)}}), 80, "○ a"},
		{"an empty entry is its mark", NewChecklist([]CheckItem{{}, {State: CheckDone}}), 80, "○\n✓"},
		{"text wraps under the text", NewChecklist([]CheckItem{{Text: "one two three", State: CheckDone}}), 10, "✓ one two\n  three"},
		{"the hint wraps with its text", NewChecklist([]CheckItem{{Text: "one two", Hint: "three"}}), 10, "○ one two\n  three"},
		{"lines of a text", NewChecklist([]CheckItem{{Text: "a\nb", State: CheckDone}}), 80, "✓ a\n  b"},
		{"an unknown width wraps nothing", NewChecklist([]CheckItem{{Text: strings.Repeat("x ", 50)}}), 0, "○ " + strings.TrimSpace(strings.Repeat("x ", 50))},
		{"text is cleaned", NewChecklist([]CheckItem{{Text: "a\tb\x1b[2K", Hint: "c\nd"}}), 80, "○ a       b  c d"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.list.View(Canvas{}.WithWidth(tt.width)); got != tt.want {
				t.Errorf("View at width %d:\n%q\nwant:\n%q", tt.width, got, tt.want)
			}
		})
	}
}

func TestChecklistLooks(t *testing.T) {
	ascii := pinned(io.Discard).WithGlyphs(GlyphsASCII()).Canvas()
	want := "+ Lint\n+ Unit tests  1,204 passed\nx Integration tests  2 of 86 failed\n* Publish\no Deploy\n- Smoke tests  skipped"

	if got := NewChecklist(pipeline[:6]).View(ascii); got != want {
		t.Errorf("a checklist in ASCII:\n%s\nwant:\n%s", got, want)
	}

	c := variantOutput(nil, vttest.Variant{Colors: vttest.TrueColor, Width: 80}).Canvas()
	bold := func(tone Tone, s string) string { return c.SprintStyle(Style{fg: tone, bold: true}, s) + " " }

	tests := []struct {
		state CheckState
		want  string
	}{
		{CheckDone, bold(ToneSuccess, "✓") + "a"},
		{CheckFailed, bold(ToneDanger, "✗") + "a"},
		{CheckRunning, bold(ToneAccent, "●") + "a"},
		{CheckPending, bold(ToneFaint, "○") + c.Sprint(ToneMuted, "a") + "\x1b[0m"},
		{CheckSkipped, bold(ToneFaint, "–") + c.Sprint(ToneMuted, "a") + "\x1b[0m"},
	}

	for _, tt := range tests {
		if got := NewChecklist([]CheckItem{{Text: "a", State: tt.state}}).View(c); got != tt.want {
			t.Errorf("a %s entry = %q; want %q", tt.state, got, tt.want)
		}
	}
}

func FuzzChecklist(f *testing.F) {
	f.Add("Integration tests", "2 of 86 failed", 40, 2)
	f.Add("日本語のテキスト", "\x1b[31mred\x1b[0m", 12, 3)
	f.Add("\x00\n\t", "\xff", 1, 42)

	f.Fuzz(func(t *testing.T, text, hint string, width, state int) {
		width = min(max(width, 0), 120)
		got := NewChecklist([]CheckItem{{Text: text, Hint: hint, State: CheckState(state)}, {Text: hint}}).View(Canvas{}.WithWidth(width))
		vttest.NoEscapes(t, got)

		if width == 0 {
			return
		}

		for line := range strings.SplitSeq(got, "\n") {
			if w := (layout.Ruler{}).Width(line); w > width {
				t.Fatalf("a line of %d cells at width %d: %q", w, width, line)
			}
		}
	})
}
