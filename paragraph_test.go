package pterm

import (
	"io"
	"strings"
	"testing"

	"github.com/pterm/pterm/internal/layout"
	"github.com/pterm/pterm/internal/vttest"
)

const prose = "PTerm prints body text in the terminal's own foreground color, so it reads on every theme. " +
	"Color is kept for marks, accents, borders and muted text."

func TestParagraphSnapshots(t *testing.T) {
	snapshotView(t, "prose", NewParagraph(prose+"\n\n"+
		"A blank line starts a new paragraph, and \x1b[1mstyled words\x1b[22m keep their style across the line break."))
}

func TestParagraphLayout(t *testing.T) {
	tests := []struct {
		name      string
		paragraph Paragraph
		width     int
		want      string
	}{
		{"empty", NewParagraph(""), 80, ""},
		{"short", NewParagraph("one two"), 80, "one two"},
		{"wraps at word boundaries", NewParagraph("one two three four"), 9, "one two\nthree\nfour"},
		{"wraps at 80 on a wider output", NewParagraph(strings.Repeat("word ", 20)), 200,
			strings.TrimSpace(strings.Repeat("word ", 16)) + "\n" + strings.Repeat("word ", 4)},
		{"an unknown width wraps nothing", NewParagraph(strings.Repeat("word ", 20)), 0, strings.Repeat("word ", 20)},
		{"line breaks and blank lines are kept", NewParagraph("a\nb\n\nc"), 80, "a\nb\n\nc"},
		{"line breaks at the end go", NewParagraph("a\n\n"), 80, "a"},
		{"line breaks at the end go on an unknown width", NewParagraph("a\n"), 0, "a"},
		{"a long word breaks hard", NewParagraph("abcdefgh"), 3, "abc\ndef\ngh"},
		{"wide characters", NewParagraph("日本語のテキスト"), 6, "日本語\nのテキ\nスト"},
		{"an own width", NewParagraph("one two three").WithWidth(7), 80, "one two\nthree"},
		{"an own width holds on an unknown width", NewParagraph("one two three").WithWidth(7), 0, "one two\nthree"},
		{"an own width never widens", NewParagraph("one two three").WithWidth(40), 7, "one two\nthree"},
		{"a negative own width is none", NewParagraph("one two three").WithWidth(-3), 7, "one two\nthree"},
		{"control characters go", NewParagraph("a\tb\x1b[2Kc\x07"), 80, "a       bc"},
		{"the zero Paragraph", Paragraph{}, 80, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := pinned(io.Discard).WithWidth(tt.width).Canvas()

			if got := tt.paragraph.View(c); got != tt.want {
				t.Errorf("View at width %d = %q; want %q", tt.width, got, tt.want)
			}
		})
	}
}

func TestParagraphKeepsStyles(t *testing.T) {
	c := variantOutput(io.Discard, vttest.Variant{Colors: vttest.TrueColor, Width: 8}).Canvas()
	got := NewParagraph(c.Sprint(ToneAccent, "one two three")).View(c)

	for line := range strings.SplitSeq(got, "\n") {
		if !strings.HasPrefix(line, "\x1b[") || !strings.HasSuffix(line, "m") {
			t.Errorf("line %q of a styled paragraph does not open and close its style", line)
		}
	}
}

// fits fails the test when a line of got is wider than width. A width of
// 0 fits everything.
func fits(t *testing.T, got string, width int) {
	t.Helper()

	if width <= 0 {
		return
	}

	for line := range strings.SplitSeq(got, "\n") {
		if w := (layout.Ruler{}).Width(line); w > width {
			t.Fatalf("a line of %d cells at width %d: %q", w, width, line)
		}
	}
}

func FuzzParagraph(f *testing.F) {
	f.Add("one two three", 9, 0)
	f.Add("日本語のテキスト\n\nzwei", 3, 2)
	f.Add("\t\x1b[31mred\x1b[0m\x00\xff", 1, 40)
	f.Add("", 0, 0)

	f.Fuzz(func(t *testing.T, text string, width, own int) {
		width = min(max(width, 0), 120)

		got := NewParagraph(text).WithWidth(own % 200).View(Canvas{}.WithWidth(width))
		vttest.NoEscapes(t, got)

		noControls(t, "fuzz", got)
		fits(t, got, width)
	})
}
