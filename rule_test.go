package pterm

import (
	"io"
	"strings"
	"testing"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/vttest"
)

func TestRuleSnapshots(t *testing.T) {
	snapshot(t, "rules", func(out *Output) {
		out.Println(NewRule().WithTitle("Results"))
		out.Println(NewRule())
		out.Println(NewRule().WithTitle("Danger zone").WithTone(ToneDanger).WithWidth(40))
	})
}

func TestRuleLayout(t *testing.T) {
	tests := []struct {
		name   string
		rule   Rule
		width  int
		glyphs Glyphs
		want   string
	}{
		{"spans the width", NewRule(), 10, GlyphsUnicode(), "──────────"},
		{"80 on an unknown width", NewRule(), 0, GlyphsUnicode(), strings.Repeat("─", 80)},
		{"ASCII", NewRule(), 5, GlyphsASCII(), "-----"},
		{"a title near the left end", NewRule().WithTitle("Results"), 16, GlyphsUnicode(), "── Results ─────"},
		{"a title that does not fit is cut", NewRule().WithTitle("Results"), 10, GlyphsUnicode(), "── Resu… ─"},
		{"no room for a title", NewRule().WithTitle("Results"), 5, GlyphsUnicode(), "─────"},
		{"no room for more than an ellipsis", NewRule().WithTitle("Results"), 6, GlyphsUnicode(), "──────"},
		{"room for one cell and the ellipsis", NewRule().WithTitle("Results"), 7, GlyphsUnicode(), "── R… ─"},
		{"a long title on an unknown width is not cut", NewRule().WithTitle(strings.Repeat("t", 80)), 0, GlyphsUnicode(), "── " + strings.Repeat("t", 80) + " ─"},
		{"an own width", NewRule().WithWidth(4), 80, GlyphsUnicode(), "────"},
		{"an own width on an unknown width", NewRule().WithWidth(4), 0, GlyphsUnicode(), "────"},
		{"an own width never widens", NewRule().WithWidth(40), 4, GlyphsUnicode(), "────"},
		{"the title is one line", NewRule().WithTitle("a\nb"), 12, GlyphsUnicode(), "── a b ─────"},
		{"width 1", NewRule().WithTitle("x"), 1, GlyphsUnicode(), "─"},
		{"the zero Rule", Rule{}, 3, GlyphsUnicode(), "───"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := pinned(io.Discard).WithGlyphs(tt.glyphs).WithWidth(tt.width).Canvas()

			if got := tt.rule.View(c); got != tt.want {
				t.Errorf("View at width %d = %q; want %q", tt.width, got, tt.want)
			}
		})
	}
}

func TestRuleTones(t *testing.T) {
	c := pinned(io.Discard).WithColorLevel(color.Level16).WithWidth(9).Canvas()

	tests := []struct {
		name string
		rule Rule
		want string
	}{
		{"border", NewRule().WithTitle("a"), "\x1b[2m──\x1b[22m \x1b[1ma\x1b[22m \x1b[2m────\x1b[22m"},
		{"a tone", NewRule().WithTone(ToneDanger).WithWidth(2), "\x1b[91m──\x1b[39m"},
	}

	for _, tt := range tests {
		if got := tt.rule.View(c); got != tt.want {
			t.Errorf("%s: View on 16 colors = %q; want %q", tt.name, got, tt.want)
		}
	}
}

func FuzzRule(f *testing.F) {
	f.Add("Results", 40, 0)
	f.Add("日本語\x1b[31m\t", 3, 7)
	f.Add("", 0, 0)

	f.Fuzz(func(t *testing.T, title string, width, own int) {
		width = min(max(width, 0), 120)

		got := NewRule().WithTitle(title).WithWidth(own % 200).View(Canvas{}.WithWidth(width))
		vttest.NoEscapes(t, got)
		fits(t, got, width)
	})
}
