package pterm

import (
	"io"
	"strings"

	"github.com/pterm/pterm/internal/layout"
)

// A Stack places content one below the other: a vertical layout, a group.
// It also positions that content at the left, the center or the right of
// the width.
//
// Use it to make one unit of several printers: as one cell of [Columns],
// as a value to return from a function, or to write several printers to a
// file in one call. A [Section] is a stack with a heading and a [Box] one
// with a frame.
//
// The zero Stack is empty and prints nothing.
type Stack struct {
	content []any

	gap    int
	hasGap bool

	align    Alignment
	eachLine bool
	width    int
}

// NewStack returns content stacked from top to bottom, at the left edge.
//
//	report := pterm.NewStack(
//		pterm.NewKeyValue(facts),
//		pterm.NewTable(rows).WithHeader(true),
//	).WithGap(1)
//	report.Render()
//
// The operands are content operands: strings and Viewers, and any other
// value formatted like [fmt.Sprint] does. Each operand starts on a new
// line; a Viewer that renders nothing takes no line. Blank lines between
// them follow "Blank lines" in the package documentation; [Stack.WithGap]
// sets a fixed number. Center or right-align the content with
// [Stack.WithAlign].
func NewStack(content ...any) Stack {
	return Stack{content: content}
}

// WithGap returns a copy of the stack with gap blank lines between every
// two operands, in place of the automatic ones. The default is the
// automatic rule: none, except in front of a [Section]. A gap above 4096
// lines counts as 4096.
func (s Stack) WithGap(gap int) Stack {
	s.gap, s.hasGap = capped(gap), true

	return s
}

// WithAlign returns a copy of the stack that places its content at the
// left, the center or the right of the width. The default is [AlignLeft].
// The content keeps its shape and moves as one block, see
// [Stack.WithEachLine]. On an output of unknown width nothing moves.
//
//	pterm.NewStack(logo, "v1.4.2").WithAlign(pterm.AlignCenter).Render()
func (s Stack) WithAlign(alignment Alignment) Stack {
	if alignment < AlignLeft || alignment > AlignRight {
		return s
	}

	s.align = alignment

	return s
}

// WithEachLine returns a copy that aligns every line by itself when on is
// true, which gives centered text a ragged left edge. The default is false:
// the content moves as one block.
func (s Stack) WithEachLine(on bool) Stack {
	s.eachLine = on

	return s
}

// WithWidth returns a copy of the stack that fits into, and aligns within,
// columns terminal columns instead of the width it is given. It holds
// where that width is unknown, which makes a stack the way to write
// anything into a file at a fixed width:
//
//	_, err := pterm.NewStack(report).WithWidth(80).WriteTo(file)
//
// It never makes the stack wider than a known width. The default is 0,
// the width it is given. A width above 4096 columns counts as 4096.
func (s Stack) WithWidth(columns int) Stack {
	s.width = capped(columns)

	return s
}

// Render prints the stack on the default output. See "Printing" in the package doc.
func (s Stack) Render() {
	render(s)
}

// String returns what Render would print. See "Printing" in the package doc.
func (s Stack) String() string {
	return sprint(s)
}

// View returns the stack laid out for c. It makes Stack a [Viewer].
func (s Stack) View(c Canvas) string {
	width := ownWidth(c, s.width)
	inner := c.WithWidth(width)

	return s.place(inner, stacked(inner, s.content, s.gap, s.hasGap))
}

// WriteTo writes the stack to w. See "Printing" in the package doc.
func (s Stack) WriteTo(w io.Writer) (int64, error) {
	return writeTo(s, w)
}

// place returns text moved to the alignment of the stack within the width
// of c. Lines are indented, never padded on the right.
func (s Stack) place(c Canvas, text string) string {
	width := c.Width()
	if width <= 0 || s.align == AlignLeft || text == "" {
		return text
	}

	if !s.eachLine {
		return layout.Indent(text, offset(width-c.Cells(text), s.align))
	}

	parts := strings.Split(text, "\n")
	for i, line := range parts {
		parts[i] = layout.Indent(line, offset(width-c.Cells(line), s.align))
	}

	return strings.Join(parts, "\n")
}

// sizeCap is the largest number of columns or rows that a size option of
// a printer takes, such as a width, a gap or a padding; a larger argument
// counts as sizeCap. No terminal is that large, and the cap keeps the sums
// of a layout from overflowing and every line it makes finite.
const sizeCap = 4096

// capped returns n clamped to the range from 0 to [sizeCap].
func capped(n int) int {
	return min(max(n, 0), sizeCap)
}

// offset returns how many of free columns go in front of content that is
// aligned as a says.
func offset(free int, a Alignment) int {
	switch a {
	case AlignCenter:
		return max(free/2, 0)
	case AlignRight:
		return max(free, 0)
	}

	return 0
}

// stacked returns the content operands laid out for c, one below the
// other. With fixed set, gap blank lines stand between every two of them;
// without it, the automatic rule of [blankAfter] decides. A Viewer that
// renders nothing is left out together with its blank lines.
func stacked(c Canvas, content []any, gap int, fixed bool) string {
	var (
		out  []string
		prev any
	)

	for _, v := range content {
		text := block(c, v)

		if _, viewer := viewerOf(v); viewer && text == "" {
			continue
		}

		if len(out) > 0 {
			n := gap
			if !fixed {
				n = 0
				if blankAfter(prev, v) {
					n = 1
				}
			}

			for range n {
				out = append(out, "")
			}
		}

		out = append(out, text)
		prev = v
	}

	return strings.Join(out, "\n")
}
