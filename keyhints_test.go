package pterm

import (
	"io"
	"testing"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/vttest"
)

// footer are the key hints of the style guide.
var footer = []Pair{
	{Key: "up down", Value: "move"},
	{Key: "enter", Value: "select"},
	{Key: "q", Value: "quit"},
	{Value: "every 5s"},
	{Value: "updated 14:03:12"},
}

func TestKeyHintsSnapshots(t *testing.T) {
	snapshotView(t, "footer", NewKeyHints(footer))
}

func TestKeyHintsLayout(t *testing.T) {
	tests := []struct {
		name   string
		hints  KeyHints
		width  int
		glyphs Glyphs
		want   string
	}{
		{"keys and actions", NewKeyHints(footer[:3]), 80, GlyphsUnicode(), "↑↓ move · enter select · q quit"},
		{"ASCII", NewKeyHints(footer[:3]), 80, GlyphsASCII(), "up/down move, enter select, q quit"},
		{"notes", NewKeyHints(footer[3:]), 80, GlyphsUnicode(), "every 5s · updated 14:03:12"},
		{"a key without an action is a note with arrows", NewKeyHints([]Pair{{Key: "up down"}}), 80, GlyphsUnicode(), "↑↓"},
		{"a note in ASCII", NewKeyHints([]Pair{{Key: "down"}}), 80, GlyphsASCII(), "down"},
		{
			"other key names stay", NewKeyHints([]Pair{{Key: "ctrl+c esc", Value: "quit"}, {Key: "down up left", Value: "x"}}), 80, GlyphsUnicode(),
			"ctrl+c esc quit · down up left x",
		},
		{"an arrow name inside another key stays", NewKeyHints([]Pair{{Key: "page  up", Value: "scroll"}}), 80, GlyphsUnicode(), "page  up scroll"},
		{"a nil pointer Viewer reads <nil>", NewKeyHints([]Pair{{Key: "q", Value: (*Chip)(nil)}}), 80, GlyphsUnicode(), "q <nil>"},
		{"a wide arrow joins with a slash", NewKeyHints(footer[:1]), 80, GlyphsUnicode().WithGlyph(GlyphArrowUp, "UP", "up"), "UP/↓ move"},
		{"zero pairs are skipped", NewKeyHints([]Pair{{}, {Key: "q", Value: "quit"}, {}}), 80, GlyphsUnicode(), "q quit"},
		{"a Viewer as the action", NewKeyHints([]Pair{{Key: "q", Value: NewChip("quit")}}), 80, GlyphsUnicode(), "q [quit]"},
		{"any other value", NewKeyHints([]Pair{{Key: "1", Value: 42}}), 80, GlyphsUnicode(), "1 42"},
		{"breaks between hints", NewKeyHints(footer[:3]), 22, GlyphsUnicode(), "↑↓ move · enter select\nq quit"},
		{"a hint wider than the width wraps", NewKeyHints(footer[1:2]), 6, GlyphsUnicode(), "enter\nselect"},
		{"an unknown width breaks nothing", NewKeyHints(footer), 0, GlyphsUnicode(), "↑↓ move · enter select · q quit · every 5s · updated 14:03:12"},
		{"text is cleaned and on one line", NewKeyHints([]Pair{{Key: "a\tb", Value: "c\nd\x1b[2K"}}), 80, GlyphsUnicode(), "a       b c d"},
		{"the zero KeyHints", KeyHints{}, 80, GlyphsUnicode(), ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := pinned(io.Discard).WithGlyphs(tt.glyphs).WithWidth(tt.width).Canvas()

			if got := tt.hints.View(c); got != tt.want {
				t.Errorf("View at width %d = %q; want %q", tt.width, got, tt.want)
			}
		})
	}
}

func TestKeyHintsTones(t *testing.T) {
	c := pinned(io.Discard).WithColorLevel(color.Level16).Canvas()
	got := NewKeyHints([]Pair{{Key: "q", Value: "quit"}, {Value: "note"}}).View(c)

	want := "q \x1b[2mquit\x1b[22m\x1b[2m · \x1b[22m\x1b[2mnote\x1b[22m"
	if got != want {
		t.Errorf("View on 16 colors = %q; want %q", got, want)
	}
}

func TestKeyHintsCleansCallerText(t *testing.T) {
	tests := map[string]KeyHints{
		"key and action": NewKeyHints([]Pair{{Key: hostile, Value: hostile}}),
		"a key alone":    NewKeyHints([]Pair{{Key: hostile}}),
		"a note":         NewKeyHints([]Pair{{Value: hostile}}),
		"a hint":         NewKeyHints([]Pair{{Key: "q", Value: "quit", Hint: hostile}}),
	}

	for name, k := range tests {
		noControls(t, name, k.View(Canvas{}))
		noControls(t, name+" at width 20", k.View(Canvas{}.WithWidth(20)))
	}
}

func FuzzKeyHints(f *testing.F) {
	f.Add("up down", "move", "every 5s", 40)
	f.Add("日本語", "\x1b[31mred\x1b[0m\t", "", 3)
	f.Add("", "", "", 0)

	f.Fuzz(func(t *testing.T, key, action, note string, width int) {
		width = min(max(width, 0), 120)

		got := NewKeyHints([]Pair{{Key: key, Value: action}, {Value: note}, {Key: key}}).View(Canvas{}.WithWidth(width))
		vttest.NoEscapes(t, got)

		noControls(t, "fuzz", got)
		fits(t, got, width)
	})
}
