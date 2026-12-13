package pterm

import (
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/pterm/pterm/internal/layout"
	"github.com/pterm/pterm/internal/vttest"
)

// steps is the nested list of the style guide.
var steps = []Node{
	{Text: "Build the image"},
	{Text: "Run the migrations", Children: []Node{
		{Text: "schema first"},
		{Text: "then data", Children: []Node{{Text: "in batches of 500"}}},
	}},
	{Text: "Replace the replicas one at a time and wait for each to report healthy", Hint: "about 4 minutes"},
}

func TestListSnapshots(t *testing.T) {
	snapshotView(t, "nested", NewListFromNodes(steps))
	snapshotView(t, "ordered", NewListFromNodes(steps).WithOrdered(true))
	snapshotView(t, "custom", NewListFromNodes(steps).WithBullet("→", "->").WithTone(ToneAccent))
}

func TestListLayout(t *testing.T) {
	ten := make([]string, 10)
	for i := range ten {
		ten[i] = fmt.Sprint("item ", i+1)
	}

	tests := []struct {
		name  string
		list  List
		width int
		want  string
	}{
		{"no items", NewList(nil), 80, ""},
		{"no nodes", NewListFromNodes(nil), 80, ""},
		{"one item", NewList([]string{"a"}), 80, "• a"},
		{"bullets by level", NewListFromNodes(steps[:2]), 80, "• Build the image\n• Run the migrations\n  – schema first\n  – then data\n    · in batches of 500"},
		{
			"the third bullet goes deeper",
			NewListFromNodes([]Node{{Text: "1", Children: []Node{{Text: "2", Children: []Node{{Text: "3", Children: []Node{{Text: "4"}}}}}}}}), 80,
			"• 1\n  – 2\n    · 3\n      · 4",
		},
		{"an empty item is its bullet", NewList([]string{"a", "", "b"}), 80, "• a\n•\n• b"},
		{"a hint", NewListFromNodes([]Node{{Text: "a", Hint: "h"}}), 80, "• a  h"},
		{"a hint behind the first line", NewListFromNodes([]Node{{Text: "a\nb", Hint: "h"}}), 80, "• a  h\n  b"},
		{"text wraps under the text", NewList([]string{"one two three four"}), 12, "• one two\n  three four"},
		{"at 80 columns at most", NewList([]string{strings.Repeat("word ", 20)}), 200, "• " + strings.TrimSpace(strings.Repeat("word ", 15)) + "\n  " + strings.TrimSpace(strings.Repeat("word ", 5))},
		{"an unknown width wraps nothing", NewList([]string{strings.Repeat("word ", 20)}), 0, "• " + strings.TrimSpace(strings.Repeat("word ", 20))},
		{
			"deep levels stop moving right on a narrow canvas",
			NewListFromNodes([]Node{{Text: "a", Children: []Node{{Text: "b", Children: []Node{{Text: "c"}}}}}}), 12,
			"• a\n  – b\n  · c",
		},
		{"ordered", NewList([]string{"a", "b"}).WithOrdered(true), 80, "1. a\n2. b"},
		{"numbers line up on their periods", NewList(ten).WithOrdered(true), 80, " 1. item 1\n 2. item 2\n 3. item 3\n 4. item 4\n 5. item 5\n 6. item 6\n 7. item 7\n 8. item 8\n 9. item 9\n10. item 10"},
		{
			"nested numbers start under the text",
			NewListFromNodes([]Node{{Text: "a", Children: []Node{{Text: "b"}, {Text: "c"}}}, {Text: "d"}}).WithOrdered(true), 80,
			"1. a\n   1. b\n   2. c\n2. d",
		},
		{"ordered text wraps under the text", NewList([]string{"one two three"}).WithOrdered(true), 10, "1. one two\n   three"},
		{"a bullet of your own", NewList([]string{"a", "b"}).WithBullet("→", "->"), 80, "→ a\n→ b"},
		{"a bullet of your own on every level", NewListFromNodes(steps[1:2]).WithBullet("*", "*"), 80, "* Run the migrations\n  * schema first\n  * then data\n    * in batches of 500"},
		{"a wide bullet", NewList([]string{"one two"}).WithBullet("-->", "-->"), 8, "--> one\n    two"},
		{"no bullet of your own restores the glyphs", NewList([]string{"a"}).WithBullet("x", "x").WithBullet("", ""), 80, "• a"},
		{"a bullet does not number", NewList([]string{"a"}).WithBullet("x", "x").WithOrdered(true), 80, "1. a"},
		{"text is cleaned", NewList([]string{"a\tb\x1b[2K"}), 80, "• a       b"},
		{"a bullet is cleaned", NewList([]string{"a"}).WithBullet("x\ny", "x"), 80, "x y a"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.list.View(Canvas{}.WithWidth(tt.width)); got != tt.want {
				t.Errorf("View at width %d:\n%q\nwant:\n%q", tt.width, got, tt.want)
			}
		})
	}
}

func TestListLooks(t *testing.T) {
	ascii := pinned(io.Discard).WithGlyphs(GlyphsASCII()).Canvas()

	if got, want := NewListFromNodes(steps[1:2]).View(ascii), "- Run the migrations\n  - schema first\n  - then data\n    - in batches of 500"; got != want {
		t.Errorf("a list in ASCII:\n%s\nwant:\n%s", got, want)
	}

	if got, want := NewList([]string{"a"}).WithBullet("→", "->").View(ascii), "-> a"; got != want {
		t.Errorf("a bullet of your own in ASCII = %q; want %q", got, want)
	}

	// An empty form leaves its mode to the glyph table.
	if got, want := NewList([]string{"a"}).WithBullet("→", "").View(ascii), "- a"; got != want {
		t.Errorf("a bullet without an ASCII form in ASCII = %q; want %q", got, want)
	}

	if got, want := NewList([]string{"a"}).WithBullet("", "->").View(Canvas{}), "• a"; got != want {
		t.Errorf("a bullet without a Unicode form = %q; want %q", got, want)
	}

	c := variantOutput(nil, vttest.Variant{Colors: vttest.TrueColor, Width: 80}).Canvas()

	if got, want := NewList([]string{"a"}).View(c), c.Sprint(ToneFaint, "•")+" \x1b[0ma"; got != want {
		t.Errorf("a colored bullet = %q; want the faint tone, %q", got, want)
	}

	if got, want := NewList([]string{"a"}).WithOrdered(true).WithTone(ToneAccent).View(c), c.Sprint(ToneAccent, "1.")+" \x1b[0ma"; got != want {
		t.Errorf("a number with a tone = %q; want %q", got, want)
	}

	if got, want := NewList([]string{"a"}).WithTone(ToneDefault).View(c), "• a"; got != want {
		t.Errorf("a bullet in the default tone = %q; want %q", got, want)
	}
}

func TestListCleansCallerText(t *testing.T) {
	ascii := pinned(io.Discard).WithGlyphs(GlyphsASCII()).Canvas()
	nodes := []Node{{Text: hostile, Hint: hostile, Children: []Node{{Text: hostile, Hint: hostile}}}}

	tests := map[string]string{
		"text and hint":      NewListFromNodes(nodes).View(Canvas{}),
		"ordered":            NewListFromNodes(nodes).WithOrdered(true).View(Canvas{}.WithWidth(20)),
		"a bullet":           NewListFromNodes(nodes).WithBullet(hostile, hostile).View(Canvas{}),
		"a bullet in ASCII":  NewListFromNodes(nodes).WithBullet(hostile, hostile).View(ascii),
		"from indented text": NewListFromIndented(hostile + "\n  " + hostile).View(Canvas{}),
	}

	for name, got := range tests {
		noControls(t, name, got)
	}
}

// Options return a changed copy and leave the list they are called on.
func TestListIsImmutable(t *testing.T) {
	base := NewList([]string{"a"})
	_ = base.WithOrdered(true).WithBullet("x", "x").WithTone(ToneAccent)

	if got := base.View(Canvas{}); got != "• a" {
		t.Errorf("the base list after options on copies = %q; want %q", got, "• a")
	}
}

func TestNewListFromIndented(t *testing.T) {
	text := "Build\n\tcompile\n\ttest\n\nDeploy\n  staging\n    smoke tests\n  production\n"
	want := "• Build\n  – compile\n  – test\n• Deploy\n  – staging\n    · smoke tests\n  – production"

	if got := NewListFromIndented(text).View(Canvas{}); got != want {
		t.Errorf("NewListFromIndented(%q):\n%s\nwant:\n%s", text, got, want)
	}

	if got := NewListFromIndented("\n \n").View(Canvas{}); got != "" {
		t.Errorf("NewListFromIndented of blank lines = %q; want nothing", got)
	}
}

func TestListMany(t *testing.T) {
	items := make([]string, 10000)
	for i := range items {
		items[i] = "x"
	}

	got := NewList(items).WithOrdered(true).View(Canvas{}.WithWidth(80))
	if lines := strings.Count(got, "\n") + 1; lines != len(items) {
		t.Errorf("an ordered list of %d items has %d lines", len(items), lines)
	}

	if want := "    1. x"; !strings.HasPrefix(got, want) {
		t.Errorf("the first of 10000 numbers = %q; want %q", got[:10], want)
	}

	// A list as deep as it is long still fits its width.
	deep := Node{Text: "leaf"}
	for range 500 {
		deep = Node{Text: "level", Children: []Node{deep}}
	}

	for line := range strings.SplitSeq(NewListFromNodes([]Node{deep}).View(Canvas{}.WithWidth(40)), "\n") {
		if w := (layout.Ruler{}).Width(line); w > 40 {
			t.Fatalf("a line of %d cells in a deep list at width 40: %q", w, line)
		}
	}
}

func FuzzList(f *testing.F) {
	f.Add("Build the image", "schema first", "in batches", "→", 40, false)
	f.Add("日本語のテキスト", "\x1b[31mred\x1b[0m", "line\nbreak", "\t", 12, true)
	f.Add("\x00", "\x1b[2K\r", "\xff", "", 1, true)

	f.Fuzz(func(t *testing.T, a, b, hint, bullet string, width int, ordered bool) {
		width = min(max(width, 0), 120)
		list := NewListFromNodes([]Node{{Text: a, Hint: hint, Children: []Node{{Text: b}, {Text: a, Children: []Node{{Text: b}}}}}, {Text: b}}).
			WithOrdered(ordered).WithBullet(bullet, bullet)

		got := list.View(Canvas{}.WithWidth(width))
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
