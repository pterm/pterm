package pterm

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/pterm/pterm/internal/layout"
	"github.com/pterm/pterm/internal/vttest"
)

// probe is a Viewer that records the width of every canvas it is rendered
// for and renders text, cut to that width as a Viewer must.
type probe struct {
	text   string
	widths *[]int
}

func newProbe(text string) probe {
	return probe{text: text, widths: new([]int)}
}

func (p probe) View(c Canvas) string {
	*p.widths = append(*p.widths, c.Width())

	return c.Truncate(p.text, c.Width())
}

// last returns the width of the canvas the probe was rendered for last,
// which is the one its lines were laid out for.
func (p probe) last() int {
	if len(*p.widths) == 0 {
		return -1
	}

	return (*p.widths)[len(*p.widths)-1]
}

// The width a container hands to a Viewer inside it is the room it really
// has, at every depth. A new container or printer that takes content joins
// by adding rows.
//
// The probe is wider than every room: a container keeps a rendering for a
// wider canvas where it already fits, so a narrow probe could be laid out
// for the width it was measured at.
func TestComposeWidth(t *testing.T) {
	tests := []struct {
		name  string
		build func(p probe) Viewer
		width int
		want  int
	}{
		{"a stack passes its width on", func(p probe) Viewer { return NewStack(p) }, 40, 40},
		{"a stack passes its own width on", func(p probe) Viewer { return NewStack(p).WithWidth(30) }, 0, 30},
		{"a box takes frame and padding", func(p probe) Viewer { return NewBox(p) }, 40, 36},
		{"a box takes its own padding", func(p probe) Viewer { return NewBox(p).WithPadding(1, 3) }, 40, 32},
		{"a box without a border takes the padding", func(p probe) Viewer { return NewBox(p).WithBorder(BorderNone) }, 40, 38},
		{"a box with an own width", func(p probe) Viewer { return NewBox(p).WithWidth(20) }, 0, 16},
		{"a cell of a fixed width", func(p probe) Viewer { return NewColumns(p, "x").WithWidths(12) }, 40, 12},
		{"a cell of equal width", func(p probe) Viewer { return NewColumns(p, "x").WithEqualWidth(true) }, 40, 18},
		{"a cell is rendered at the width it takes", func(p probe) Viewer { return NewColumns(p, "x") }, 40, 35},
		{"a stacked cell gets the whole width", func(p probe) Viewer { return NewColumns(p, "x").WithWidths(50) }, 40, 40},
		{"a box in a stack", func(p probe) Viewer { return NewStack(NewBox(p)) }, 40, 36},
		{"a box in a box", func(p probe) Viewer { return NewBox(NewBox(p)) }, 40, 32},
		{
			"a box in a cell of equal width in a box",
			func(p probe) Viewer { return NewBox(NewColumns(NewBox(p), "x").WithEqualWidth(true)) }, 40, 12,
		},
		{
			"columns in a box in columns",
			func(p probe) Viewer {
				return NewColumns(NewBox(NewColumns(p, "y").WithWidths(10)), "x").WithEqualWidth(true)
			}, 60, 10,
		},
		{"an unknown width stays unknown at every depth", func(p probe) Viewer { return NewColumns(NewBox(NewStack(p))) }, 0, 0},
		{"a narrow width never becomes unknown", func(p probe) Viewer { return NewBox(NewBox(p)) }, 3, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newProbe(strings.Repeat("abcd", 30))
			tt.build(p).View(Canvas{}.WithWidth(tt.width))

			if got := p.last(); got != tt.want {
				t.Errorf("at width %d the probe was rendered for widths %v; want %d last", tt.width, *p.widths, tt.want)
			}
		})
	}
}

// The look of the output reaches a Viewer at every depth: the glyphs of
// a canvas in ASCII arrive inside a box inside columns inside a stack.
func TestComposeLook(t *testing.T) {
	ascii := pinned(io.Discard).WithGlyphs(GlyphsASCII()).Canvas()
	table := NewTable([][]string{{"Name"}, {"api"}}).WithHeader(true)

	got := NewStack(NewColumns(NewBox(table), "x")).View(ascii)
	want := "+------+    x\n| NAME |\n| ---- |\n| api  |\n+------+"

	if got != want {
		t.Errorf("a table in a box in columns in a stack, in ASCII:\n%s\nwant:\n%s", got, want)
	}
}

// compositions returns nested containers holding printers of every family
// that is implemented, with content that stresses them: styled text, wide
// characters, long words. A new printer joins by adding entries here.
func compositions(out *Output) map[string]Viewer {
	c := out.Canvas()
	table := NewTable(services(c)).WithHeader(true)
	status := Success.WithOutput(out).Sprint("Deployed api 1.4.2")
	failed := Error.WithOutput(out).Sprint(fmt.Errorf("deploy: %w", io.ErrUnexpectedEOF))
	styled := c.Sprint(ToneAccent, "styled text that runs on and on, ") + "日本語のテキスト"
	recorded := newProbe("a custom Viewer that keeps its promise")

	return map[string]Viewer{
		"a table in a box":          NewBox(table).WithTitle("Services"),
		"a table in a box in cells": NewColumns(NewBox(table).WithTitle("Services"), NewBox(table).WithFooter("again")),
		"boxes in a box in a stack": NewStack(NewBox(NewBox(status), NewBox(failed).WithTone(ToneDanger)).WithTitle("Run"), styled).
			WithAlign(AlignCenter),
		"cells in cells": NewColumns(NewColumns(status, styled).WithEqualWidth(true), NewBox(table).WithExpand(true)).
			WithWidths(0, 30),
		"a status block in columns": NewColumns(failed, NewStack(status, table).WithGap(1)),
		"a long word in a box":      NewBox(strings.Repeat("x", 200)).WithTitle(strings.Repeat("title ", 20)),
		"a custom Viewer deep down": NewBox(NewColumns(NewStack(recorded), wideViewer{strings.Repeat("y", 90)})),
		"no color strings nested":   NewColumns(NewStack(c.Sprint(ToneSuccess, "a\nb")), NewBox("\x1b[1mbold\nstill bold")),
	}
}

// Whatever is nested, no line is wider than the canvas, at any width and
// in every output mode, and an output without colors gets no escape.
func TestComposeFits(t *testing.T) {
	for _, variant := range vttest.Variants() {
		for _, width := range []int{variant.Width, 41, 20, 7, 2, 1} {
			out := variantOutput(io.Discard, variant).WithWidth(width)

			for name, v := range compositions(out) {
				got := v.View(out.Canvas())

				for line := range strings.SplitSeq(got, "\n") {
					if w := (layout.Ruler{}).Width(line); w > width {
						t.Errorf("%s, %s at width %d: a line of %d cells: %q", name, variant.Name, width, w, line)
					}
				}

				if variant.Colors == vttest.NoColor {
					vttest.NoEscapes(t, got)
				}
			}
		}
	}

	// An unknown width fits nothing: the long word stays whole.
	for name, v := range compositions(pinned(io.Discard)) {
		got := v.View(Canvas{})

		if strings.Contains(name, "long word") && !strings.Contains(got, strings.Repeat("x", 200)) {
			t.Errorf("%s on an unknown width cut the word:\n%s", name, got)
		}
	}
}

// Columns render a Viewer twice, once to measure and once to lay it out;
// neither render may be wider than its canvas.
func TestComposeMeasures(t *testing.T) {
	p := newProbe(strings.Repeat("z", 50))
	NewColumns(p, strings.Repeat("w", 50)).View(Canvas{}.WithWidth(60))

	if len(*p.widths) < 2 || slices.Contains(*p.widths, 0) {
		t.Errorf("the probe was rendered for widths %v; want two renders on a known width", *p.widths)
	}
}
