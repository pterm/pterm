package pterm

import (
	"errors"
	"io"
	"strings"
	"testing"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/vttest"
)

// fillViewer is a Viewer that fills the width it is given, and says so
// on an unknown one.
type fillViewer struct{}

func (fillViewer) View(c Canvas) string {
	if c.Width() == 0 {
		return "unknown"
	}

	return strings.Repeat("#", c.Width())
}

// levelViewer is a Viewer that shows the heading level of its canvas.
type levelViewer struct{}

func (levelViewer) View(c Canvas) string { return strings.Repeat("L", c.Level()) }

func TestSectionSnapshots(t *testing.T) {
	snapshot(t, "runtime", func(out *Output) {
		c := out.Canvas()

		out.Println(NewSection("Runtime",
			NewTable([][]string{{"Go", "1.27.4"}, {"Platform", "linux/amd64"}}),
		).WithHint("where this run happens"))
		out.Println()
		out.Println(NewSection("Services",
			NewSection("api", Success.WithOutput(out).Sprint("5 of 5 replicas ready")),
			NewSection("scheduler", c.Sprint(ToneWarning, "1 of 3 replicas ready")).WithHint("degraded"),
		))
	})
}

func TestSectionLayout(t *testing.T) {
	tests := []struct {
		name    string
		section Section
		width   int
		want    string
	}{
		{"a heading alone", NewSection("Runtime"), 80, "Runtime"},
		{"a hint", NewSection("Runtime").WithHint("where"), 80, "Runtime  where"},
		{"content two columns in", NewSection("R", "a", "b"), 80, "R\n  a\n  b"},
		{"lines of an operand", NewSection("R", "a\nb\n\nc"), 80, "R\n  a\n  b\n\n  c"},
		{"other values", NewSection("R", 42, errors.New("boom"), nil), 80, "R\n  42\n  boom\n  <nil>"},
		{"a Viewer that renders nothing takes no line", NewSection("R", "a", NewKeyHints(nil), "b"), 80, "R\n  a\n  b"},
		{"a live printer is no content", NewSection("R", Spinner{}), 80, "R\n  %!v(pterm.Spinner is not a Viewer)"},
		{"a string wraps to the room", NewSection("R", "one two three"), 9, "R\n  one two\n  three"},
		{"a Viewer gets the room", NewSection("R", fillViewer{}), 6, "R\n  ####"},
		{"a Viewer gets an unknown width", NewSection("R", fillViewer{}), 0, "R\n  unknown"},
		{"a Viewer that is too wide is cut", NewSection("R", fixedViewer("abcdef")), 6, "R\n  abc…"},
		{"an unknown width wraps nothing", NewSection("R", strings.Repeat("w ", 50)), 0, "R\n  " + strings.TrimSpace(strings.Repeat("w ", 50))},
		{"a long heading wraps", NewSection("one two three").WithHint("hint"), 9, "one two\nthree\nhint"},
		{
			"a nested section is one level deeper and two columns further in",
			NewSection("A", "x", NewSection("B", "y", NewSection("C", levelViewer{}))), 80,
			"A\n  x\n\n  B\n    y\n\n    C\n      LLLL",
		},
		{"a first nested section has no blank line before it", NewSection("A", NewSection("B", "y")), 80, "A\n  B\n    y"},
		{
			"a header is followed by a blank line", NewSection("A", NewHeader("h").WithBadge(""), "x").WithLevel(1), 6,
			"A\n  h\n  ────\n\n  x",
		},
		{"but not twice before a section", NewSection("A", NewHeader("h"), NewSection("B")), 6, "A\n  h\n  ────\n\n  B"},
		{"the level of the canvas", NewSection("A", levelViewer{}), 80, "A\n  LL"},
		{"an own level", NewSection("A", levelViewer{}).WithLevel(3), 80, "A\n  LLLL"},
		{"text is cleaned", NewSection("a\tb", "c\x1b[2K\rd"), 80, "a       b\n  cd"},
		{"a hint of control characters is none", NewSection("T").WithHint("\a"), 80, "T"},
		{"a hint without a heading has no gap", NewSection("").WithHint("h"), 80, "h"},
		{"no line ends in the indent on a canvas of one cell", NewSection("ab", "cd"), 1, "a\nb"},
		{"the zero Section", Section{}, 80, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := pinned(io.Discard).WithWidth(tt.width).Canvas()

			if got := tt.section.View(c); got != tt.want {
				t.Errorf("View at width %d = %q; want %q", tt.width, got, tt.want)
			}
		})
	}
}

func TestSectionCleansCallerText(t *testing.T) {
	tests := map[string]Section{
		"title and hint": NewSection(hostile).WithHint(hostile),
		"a hint alone":   NewSection("").WithHint(hostile),
		"content":        NewSection("T", hostile, errors.New(hostile)),
	}

	for name, s := range tests {
		noControls(t, name, s.View(Canvas{}))
		noControls(t, name+" at width 20", s.View(Canvas{}.WithWidth(20)))
	}
}

func TestSectionLevels(t *testing.T) {
	c := pinned(io.Discard).WithColorLevel(color.Level16).Canvas()

	tests := []struct {
		name    string
		section Section
		canvas  Canvas
		want    string
	}{
		{"level 1 is bold primary", NewSection("A"), c, "\x1b[1;94mA\x1b[22;39m"},
		{"level 2 is bold", NewSection("A"), c.WithLevel(2), "\x1b[1mA\x1b[22m"},
		{"an own level", NewSection("A").WithLevel(1), c.WithLevel(3), "\x1b[1;94mA\x1b[22;39m"},
		{"a faint hint", NewSection("A").WithLevel(2).WithHint("h"), c, "\x1b[1mA\x1b[22m  \x1b[2mh\x1b[22m"},
	}

	for _, tt := range tests {
		if got := tt.section.View(tt.canvas); got != tt.want {
			t.Errorf("%s: View on 16 colors = %q; want %q", tt.name, got, tt.want)
		}
	}
}

// The indent comes from the theme, which is how a rail sets it to 0.
func TestSectionIndent(t *testing.T) {
	c := pinned(io.Discard).WithTheme(ThemeDark().WithSpace(SpaceIndent, 0)).Canvas()

	if got, want := NewSection("A", "x").View(c), "A\nx"; got != want {
		t.Errorf("View with an indent of 0 = %q; want %q", got, want)
	}
}

func FuzzSection(f *testing.F) {
	f.Add("Runtime", "where", "Go 1.27.4", 40)
	f.Add("日本語", "\x1b[31mred\x1b[0m\t", "x\ny", 3)
	f.Add("", "", "", 0)

	f.Fuzz(func(t *testing.T, title, hint, content string, width int) {
		width = min(max(width, 0), 120)

		got := NewSection(title, content, NewSection(title, content).WithHint(hint), NewParagraph(content)).
			WithHint(hint).View(Canvas{}.WithWidth(width))
		vttest.NoEscapes(t, got)

		noControls(t, "fuzz", got)
		fits(t, got, width)
	})
}

// In a box, a section measures a centered stack in it without the move.
func TestSectionAlignsInABox(t *testing.T) {
	box := NewBox(NewSection("S", NewStack("abcde", "a").WithAlign(AlignCenter)))

	want := "╭─────────╮\n│ S       │\n│   abcde │\n│     a   │\n╰─────────╯"
	if got := box.View(Canvas{}.WithWidth(40)); got != want {
		t.Errorf("box around a section with a centered stack:\n%s\nwant:\n%s", got, want)
	}
}
