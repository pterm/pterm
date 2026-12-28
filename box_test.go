package pterm

import (
	"fmt"
	"io"
	"strings"
	"testing"

	"atomicgo.dev/color"
)

func TestBoxSnapshots(t *testing.T) {
	snapshotView(t, "release", NewBox("5 of 5 replicas healthy").WithTitle("Release 1.4.2"))

	snapshot(t, "table", func(out *Output) {
		out.Println(NewBox(NewTable(services(out.Canvas())).WithHeader(true)).
			WithTitle("Services").
			WithFooter("4 services").
			WithTitleAlign(AlignRight).
			WithPadding(1, 2))
	})

	snapshot(t, "tones", func(out *Output) {
		out.Println(NewBox(
			"Rolled out to 5 of 5 replicas. The old image stays cached for one hour, so a rollback is fast.",
		).WithTitle("Deployed").WithTone(ToneSuccess).WithBorder(BorderHeavy).WithExpand(true))
	})
}

func TestBoxLayout(t *testing.T) {
	tests := []struct {
		name  string
		box   Box
		width int
		want  string
	}{
		{"the zero box is an empty frame", Box{}, 80, "╭──╮\n│  │\n╰──╯"},
		{"a box without content", NewBox(), 0, "╭──╮\n│  │\n╰──╯"},
		{"as wide as its content", NewBox("a", "bcd"), 80, "╭─────╮\n│ a   │\n│ bcd │\n╰─────╯"},
		{
			"as wide as a centered stack, which centers in it", NewBox(NewStack("abcde", "a").WithAlign(AlignCenter)), 40,
			"╭───────╮\n│ abcde │\n│   a   │\n╰───────╯",
		},
		{
			"a title widens a centered stack", NewBox(NewStack("abc").WithAlign(AlignCenter)).WithTitle("Title"), 40,
			"╭─ Title ─╮\n│   abc   │\n╰─────────╯",
		},
		{
			"a centered stack in an expanded box", NewBox(NewStack("abc").WithAlign(AlignCenter)).WithExpand(true), 11,
			"╭─────────╮\n│   abc   │\n╰─────────╯",
		},
		{
			"a box of its own width is that wide around a centered stack", NewBox(NewStack("abc").WithAlign(AlignCenter)).WithWidth(11), 40,
			"╭─────────╮\n│   abc   │\n╰─────────╯",
		},
		{"a Viewer that renders nothing takes no line", NewBox("a", NewTable(nil), "b"), 80, "╭───╮\n│ a │\n│ b │\n╰───╯"},
		{"a title", NewBox("abc").WithTitle("T"), 80, "╭─ T ─╮\n│ abc │\n╰─────╯"},
		{"a title wider than the content widens the box", NewBox("a").WithTitle("Title"), 80, "╭─ Title ─╮\n│ a       │\n╰─────────╯"},
		{"a title is cut with an ellipsis", NewBox("abc").WithTitle("Title"), 8, "╭─ T… ─╮\n│ abc  │\n╰──────╯"},
		{"a title with no room is left out", NewBox("abc").WithTitle("Title"), 7, "╭─────╮\n│ abc │\n╰─────╯"},
		{"a title is one line", NewBox("abcdefgh").WithTitle("a\nb"), 80, "╭─ a b ────╮\n│ abcdefgh │\n╰──────────╯"},
		{"a footer", NewBox("abcdefgh").WithFooter("f"), 80, "╭──────────╮\n│ abcdefgh │\n╰─ f ──────╯"},
		{
			"title and footer centered", NewBox("abcdefgh").WithTitle("t").WithFooter("f").WithTitleAlign(AlignCenter), 80,
			"╭─── t ────╮\n│ abcdefgh │\n╰─── f ────╯",
		},
		{
			"title and footer right", NewBox("abcdefgh").WithTitle("t").WithFooter("f").WithTitleAlign(AlignRight).WithTitleAlign(Alignment(5)), 80,
			"╭────── t ─╮\n│ abcdefgh │\n╰────── f ─╯",
		},
		{"square", NewBox("a").WithBorder(BorderSquare), 80, "┌───┐\n│ a │\n└───┘"},
		{"heavy", NewBox("a").WithBorder(BorderHeavy), 80, "┏━━━┓\n┃ a ┃\n┗━━━┛"},
		{"double", NewBox("a").WithBorder(BorderDouble).WithBorder(Border(9)), 80, "╔═══╗\n║ a ║\n╚═══╝"},
		{"no border keeps the padding", NewBox("a", "b").WithBorder(BorderNone), 80, " a \n b "},
		{
			"no border puts title and footer where the content is",
			NewBox("abc").WithBorder(BorderNone).WithTitle("T").WithFooter("f").WithTitleAlign(AlignRight), 80,
			"   T\n abc \n   f",
		},
		{"padding", NewBox("a").WithPadding(1, 3), 80, "╭───────╮\n│       │\n│   a   │\n│       │\n╰───────╯"},
		{"no padding", NewBox("a").WithPadding(0, 0), 80, "╭─╮\n│a│\n╰─╯"},
		{"a negative padding is none", NewBox("a").WithPadding(-1, -1), 80, "╭─╮\n│a│\n╰─╯"},
		{"padding shrinks in a narrow width", NewBox("abc").WithPadding(0, 4), 7, "╭─────╮\n│ abc │\n╰─────╯"},
		{"expand fills the width", NewBox("a").WithExpand(true), 9, "╭───────╮\n│ a     │\n╰───────╯"},
		{"expand on an unknown width stays at the content", NewBox("a").WithExpand(true), 0, "╭───╮\n│ a │\n╰───╯"},
		{"content wider than the box wraps", NewBox("one two three"), 11, "╭─────────╮\n│ one two │\n│ three   │\n╰─────────╯"},
		{"an unknown width wraps nothing", NewBox("one two three"), 0, "╭───────────────╮\n│ one two three │\n╰───────────────╯"},
		{"an own width holds where the canvas has none", NewBox("one two three").WithWidth(11), 0, "╭─────────╮\n│ one two │\n│ three   │\n╰─────────╯"},
		{"an own width never passes the canvas", NewBox("a").WithWidth(40).WithExpand(true), 7, "╭─────╮\n│ a   │\n╰─────╯"},
		{"an own width with expand", NewBox("a").WithWidth(7).WithExpand(true), 80, "╭─────╮\n│ a   │\n╰─────╯"},
		{"wide characters", NewBox("日本語のテキスト"), 10, "╭────────╮\n│ 日本語 │\n│ のテキ │\n│ スト   │\n╰────────╯"},
		{"a narrow width cuts the frame last", NewBox("abc"), 3, "╭─╮\n│a│\n│b│\n│c│\n╰─╯"},
		{"one cell", NewBox("abc").WithTitle("T").WithFooter("F"), 1, "╭\n│\n│\n│\n╰"},
		{"caller text is cleaned", NewBox("a\tb\x1b[2J").WithTitle("t\x1b[2Ki"), 80, "╭─ ti ──────╮\n│ a       b │\n╰───────────╯"},
		{"a table gets the width inside", NewBox(NewTable([][]string{{"alpha", "beta"}})), 13, "╭───────────╮\n│ al…   be… │\n╰───────────╯"},
		{"a Viewer that breaks its promise is cut", NewBox(wideViewer{"abcdefghij"}), 8, "╭──────╮\n│ abc… │\n╰──────╯"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.box.View(Canvas{}.WithWidth(tt.width)); got != tt.want {
				t.Errorf("View at width %d:\n%s\nwant:\n%s", tt.width, got, tt.want)
			}
		})
	}
}

// wideViewer renders its text whatever the width of the canvas, which
// breaks the promise of a Viewer.
type wideViewer struct{ text string }

func (v wideViewer) View(Canvas) string { return v.text }

func TestBoxASCII(t *testing.T) {
	c := pinned(io.Discard).WithGlyphs(GlyphsASCII()).Canvas()

	for _, border := range []Border{BorderRounded, BorderSquare, BorderHeavy, BorderDouble} {
		want := "+- T -+\n| abc |\n+-----+"
		if got := NewBox("abc").WithTitle("T").WithBorder(border).View(c); got != want {
			t.Errorf("a %s border in ASCII:\n%s\nwant:\n%s", border, got, want)
		}
	}

	if got, want := NewBox("abc").WithTitle("Title").View(c.WithWidth(10)), "+- T... -+\n| abc    |\n+--------+"; got != want {
		t.Errorf("a cut title in ASCII:\n%s\nwant:\n%s", got, want)
	}
}

// The frame is drawn in its tone, the title in bold, and the styles of the
// content end at the inner edge of the frame on every line.
func TestBoxStyles(t *testing.T) {
	c := pinned(io.Discard).WithColorLevel(color.Level16).Canvas()

	tests := []struct {
		name string
		box  Box
		want string
	}{
		{
			"a frame in the border tone, a bold title", NewBox("x").WithTitle("T"),
			"\x1b[2m╭─\x1b[0m \x1b[1mT\x1b[22m\x1b[0m \x1b[2m─╮\x1b[0m\n\x1b[2m│\x1b[0m x   \x1b[2m│\x1b[0m\n\x1b[2m╰─────╯\x1b[0m",
		},
		{
			"a frame in a tone", NewBox("x").WithTone(ToneSuccess),
			"\x1b[32m╭───╮\x1b[0m\n\x1b[32m│\x1b[0m x \x1b[32m│\x1b[0m\n\x1b[32m╰───╯\x1b[0m",
		},
		{
			"styled content that wraps stays inside the frame", NewBox("\x1b[31mred text that wraps\x1b[0m").WithWidth(12),
			"\x1b[2m╭──────────╮\x1b[0m\n" +
				"\x1b[2m│\x1b[0m \x1b[31mred text\x1b[0m \x1b[2m│\x1b[0m\n" +
				"\x1b[2m│\x1b[0m \x1b[31mthat\x1b[0m     \x1b[2m│\x1b[0m\n" +
				"\x1b[2m│\x1b[0m \x1b[31mwraps\x1b[0m    \x1b[2m│\x1b[0m\n" +
				"\x1b[2m╰──────────╯\x1b[0m",
		},
		{
			"a footer in a tone", NewBox("abcdefg").WithFooter("f").WithTone(ToneDanger),
			"\x1b[91m╭─────────╮\x1b[0m\n\x1b[91m│\x1b[0m abcdefg \x1b[91m│\x1b[0m\n\x1b[91m╰─\x1b[0m f \x1b[91m─────╯\x1b[0m",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.box.View(c); got != tt.want {
				t.Errorf("View on 16 colors:\n%q\nwant:\n%q", got, tt.want)
			}
		})
	}
}

// The zero Box is an empty frame for every verb, not nothing, which keeps
// it out of the zero values of the contract tests.
func TestBoxZero(t *testing.T) {
	var buf strings.Builder

	if _, err := (Box{}).WriteTo(&buf); err != nil || buf.String() != "╭──╮\n│  │\n╰──╯\n" {
		t.Errorf("zero Box.WriteTo(buffer) wrote %q, %v; want an empty frame and nil", buf.String(), err)
	}

	if got := (Box{}).String(); got != "╭──╮\n│  │\n╰──╯" {
		t.Errorf("zero Box.String() = %q; want an empty frame", got)
	}
}

func TestBoxIsImmutable(t *testing.T) {
	base := NewBox("a")
	_ = base.WithTitle("t").WithFooter("f").WithBorder(BorderDouble).WithTone(ToneDanger).
		WithPadding(2, 2).WithExpand(true).WithWidth(3).WithTitleAlign(AlignRight)

	if got, want := base.View(Canvas{}.WithWidth(20)), "╭───╮\n│ a │\n╰───╯"; got != want {
		t.Errorf("the base box after options on copies:\n%s\nwant:\n%s", got, want)
	}
}

func TestBorderString(t *testing.T) {
	tests := map[Border]string{
		BorderNone: "none", BorderRounded: "rounded", BorderSquare: "square", BorderHeavy: "heavy", BorderDouble: "double",
		Border(42): "Border(42)",
	}

	for b, want := range tests {
		if got := b.String(); got != want {
			t.Errorf("Border(%d).String() = %q; want %q", int(b), got, want)
		}
	}
}

func FuzzBox(f *testing.F) {
	f.Add("5 of 5 replicas healthy", "Release", "footer", 30, 1, 1)
	f.Add("日本語のテキスト\n\x1b[31mred\x1b[0m", "日本", "\x1b[1m", 5, 4, 0)
	f.Add("\t\x00\xff", "\n", "", 1, 0, 2)

	f.Fuzz(func(t *testing.T, content, title, footer string, width, border, padding int) {
		width = min(max(width, 0), 120)
		box := NewBox(content, NewTable([][]string{{title, content}})).
			WithTitle(title).WithFooter(footer).WithBorder(Border(border%5)).
			WithPadding(padding%4, padding%5).WithExpand(padding%2 == 0)

		for _, c := range fuzzCanvases(width) {
			checkView(t, c, box.View(c))
		}
	})
}

func TestBoxCleansCallerText(t *testing.T) {
	for _, c := range fuzzCanvases(80) {
		for _, border := range []Border{BorderRounded, BorderNone} {
			box := NewBox(hostileText).WithTitle(hostileText).WithFooter(hostileText).WithBorder(border)
			checkView(t, c, box.View(c))
		}
	}
}

func TestBoxHugeArguments(t *testing.T) {
	for _, n := range hugeArguments {
		for _, width := range []int{0, 80} {
			c := Canvas{}.WithWidth(width)

			bounded(t, fmt.Sprintf("WithWidth(%d).WithExpand(true) at width %d", n, width), func() string {
				return NewBox("a").WithWidth(n).WithExpand(true).View(c)
			})
			bounded(t, fmt.Sprintf("WithPadding(%d, 0) at width %d", n, width), func() string {
				return NewBox("a").WithPadding(n, 0).View(c)
			})
			bounded(t, fmt.Sprintf("WithPadding(0, %d) at width %d", n, width), func() string {
				return NewBox("a").WithPadding(0, n).WithTitle("t").View(c)
			})
			bounded(t, fmt.Sprintf("WithPadding(%d, %d) without a border at width %d", n, n, width), func() string {
				return NewBox("a").WithPadding(n, n).WithBorder(BorderNone).WithTitle("t").View(c)
			})
		}
	}
}

// A box renders its content once where the content fits, so nested boxes
// cost the same at every level.
func TestBoxRendersContentOnce(t *testing.T) {
	for _, width := range []int{0, 120} {
		calls := 0

		var v Viewer = countingViewer{text: "abc", calls: &calls}
		for range 12 {
			v = NewBox(v)
		}

		_ = v.View(Canvas{}.WithWidth(width))

		if calls != 1 {
			t.Errorf("12 nested boxes at width %d rendered their content %d times; want 1", width, calls)
		}
	}
}

// countingViewer renders its text and counts how often it is asked to.
type countingViewer struct {
	text  string
	calls *int
}

func (v countingViewer) View(c Canvas) string {
	*v.calls++

	return c.Truncate(v.text, c.Width())
}
