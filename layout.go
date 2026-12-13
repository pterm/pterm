//nolint:revive // stub bodies leave their parameters unused; remove with the implementation
package pterm

import (
	"fmt"
	"io"
	"reflect"

	"github.com/pterm/pterm/internal/layout"
)

// An Alignment is a horizontal position: left, center or right.
//
// The zero Alignment is [AlignLeft].
type Alignment int

// The alignments.
const (
	// AlignLeft places content at the left edge. It is the zero value.
	AlignLeft Alignment = iota

	// AlignCenter places content in the middle of the width.
	AlignCenter

	// AlignRight places content at the right edge.
	AlignRight
)

// String returns the name of the constant in lower case, such as "center",
// and a text like Alignment(42) for a value that is none of them.
func (a Alignment) String() string {
	switch a {
	case AlignLeft:
		return "left"
	case AlignCenter:
		return "center"
	case AlignRight:
		return "right"
	}

	return fmt.Sprintf("Alignment(%d)", int(a))
}

// A Border is the line style of a frame.
//
// The zero Border is [BorderNone].
type Border int

// The border styles. Where the output draws ASCII glyphs, every style
// except [BorderNone] is drawn with +, - and |.
const (
	// BorderNone draws no frame. It is the zero value.
	BorderNone Border = iota

	// BorderRounded draws thin lines with round corners. It is the default
	// of a [Box].
	BorderRounded

	// BorderSquare draws thin lines with square corners.
	BorderSquare

	// BorderHeavy draws thick lines.
	BorderHeavy

	// BorderDouble draws double lines.
	BorderDouble
)

// String returns the name of the constant in lower case, such as "rounded",
// and a text like Border(42) for a value that is none of them.
func (b Border) String() string {
	return ""
}

// block returns the content operand v laid out for c: the lines it takes in
// a container, none of them wider than c.Width().
//
// A [Viewer] renders itself for c, and a line it makes too wide is cut with
// an ellipsis, so the frame around it stays whole. Any other value is
// formatted like [fmt.Sprint], cleaned as caller text, and wrapped at word
// boundaries where it is too wide. A value of this package that cannot be
// content, such as a spinner, shows as a text that says so, and a nil
// pointer as <nil>.
func block(c Canvas, v any) string {
	width := c.Width()

	if viewer, ok := viewerOf(v); ok {
		return clip(c, c.Truncate(viewer.View(c), width), width)
	}

	text, ok := notContent(v)
	if ok {
		text = "%!v(" + text + " is not a Viewer)"
	} else {
		text = c.clean(fmt.Sprint(v))
	}

	if width > 0 && c.Cells(text) > width {
		text = c.lk().laid(c.lk().ruler.Wrap(text, width, layout.KeepSpaces))
	}

	return clip(c, text, width)
}

// viewerOf returns v as a [Viewer]. A nil pointer is none: a View method
// with a value receiver panics on it, so it is formatted as fmt formats it,
// as <nil>. Every path that renders a content operand asks here.
func viewerOf(v any) (Viewer, bool) {
	if isNilPointer(v) {
		return nil, false
	}

	viewer, ok := v.(Viewer)

	return viewer, ok
}

// isNilPointer reports whether v is a nil pointer, on which a method with a
// value receiver would panic.
func isNilPointer(v any) bool {
	rv := reflect.ValueOf(v)

	return rv.Kind() == reflect.Pointer && rv.IsNil()
}

// blankAfter reports whether the automatic rule of "Blank lines" in the
// package documentation puts a blank line between the operands prev and
// next: in front of a [Section] and behind a [Header].
func blankAfter(prev, next any) bool {
	switch next.(type) {
	case Section, *Section:
		return true
	}

	switch prev.(type) {
	case Header, *Header:
		return true
	}

	return false
}

// A Box frames content that must stand apart: a panel with a border.
// Frames are loud: for plain facts a [KeyValue] list or a [Callout] is
// usually the better choice.
//
//	╭─ Release 1.4.2 ───────────╮
//	│ 5 of 5 replicas healthy   │
//	╰───────────────────────────╯
//
// A box is as wide as its content and at most as wide as the output. The
// content gets the width that is left inside the frame, so a table or a
// paragraph in a box wraps to fit.
//
// The zero Box is an empty frame.
type Box struct {
	content []any
}

// NewBox returns a box around content, with a [BorderRounded] frame in
// [ToneBorder] and one column of padding left and right.
//
//	pterm.NewBox("5 of 5 replicas healthy").WithTitle("Release 1.4.2").Render()
//
// The operands are content operands: strings and Viewers, and any other
// value formatted like [fmt.Sprint] does. Each operand starts on a new
// line. Options give the box a title and a footer in its edges.
func NewBox(content ...any) Box {
	return Box{content: content}
}

// WithTitle returns a copy of the box with title set into its top edge, in
// bold.
func (b Box) WithTitle(title string) Box {
	return b
}

// WithTitleAlign returns a copy of the box that places the title and the
// footer at the left, the center or the right of their edge. The default is
// [AlignLeft].
func (b Box) WithTitleAlign(alignment Alignment) Box {
	return b
}

// WithFooter returns a copy of the box with footer set into its bottom
// edge.
func (b Box) WithFooter(footer string) Box {
	return b
}

// WithBorder returns a copy of the box framed in the given border style.
// With [BorderNone] only the padding remains.
func (b Box) WithBorder(border Border) Box {
	return b
}

// WithTone returns a copy of the box whose frame is drawn in tone. The
// default is [ToneBorder]. The title stays bold default text and the
// content keeps its own colors.
func (b Box) WithTone(tone Tone) Box {
	return b
}

// WithPadding returns a copy of the box with vertical blank rows above and
// below the content and horizontal blank columns left and right of it. The
// default is 0 rows and the theme's [SpacePadding], 1 column.
func (b Box) WithPadding(vertical, horizontal int) Box {
	return b
}

// WithExpand returns a copy of the box that fills the width it is given
// when on is true: the width of the output, or its cell in [Columns]. The
// default is false: the box is as wide as its content.
func (b Box) WithExpand(on bool) Box {
	return b
}

// WithWidth returns a copy of the box that fits into columns terminal
// columns, frame included, instead of the width it is given. The default
// is 0, the width it is given.
func (b Box) WithWidth(columns int) Box {
	return b
}

// Render prints the box on the default output. See "Printing" in the package doc.
func (b Box) Render() {}

// String returns what Render would print. See "Printing" in the package doc.
func (b Box) String() string {
	return ""
}

// View returns the box laid out for c. It makes Box a [Viewer].
func (b Box) View(c Canvas) string {
	return ""
}

// WriteTo writes the box to w. See "Printing" in the package doc.
func (b Box) WriteTo(w io.Writer) (int64, error) {
	return 0, nil
}

// Columns places content side by side, top aligned and four columns apart:
// a row of a grid. Each cell is as wide as its content, and content that
// is a [Viewer] is rendered to fit the share its cell gets.
//
//	pterm.NewColumns(
//		pterm.NewBox(left).WithTitle("Before"),
//		pterm.NewBox(right).WithTitle("After"),
//	).Render()
//
// The lines of a cell are padded to the width of the cell, so a cell may
// have ragged lines and cells of different heights line up. Cells that do
// not fit side by side, even narrowed, are stacked instead, one blank line
// apart. For a grid, render one Columns value per row and give all of
// them the same [Columns.WithWidths].
//
// The zero Columns has no cells and prints nothing.
type Columns struct {
	cells []any
}

// NewColumns returns a layout with one column for each cell, from left to
// right.
//
// The operands are content operands: strings and Viewers, and any other
// value formatted like [fmt.Sprint] does. To put several things into one
// cell, wrap them in a [Stack] or a [Box]. Options set the gap and the
// widths of the cells.
func NewColumns(cells ...any) Columns {
	return Columns{cells: cells}
}

// WithGap returns a copy of the layout with gap blank terminal columns
// between cells. The default is the theme's [SpaceBlockGap], 4.
func (cs Columns) WithGap(gap int) Columns {
	return cs
}

// WithEqualWidth returns a copy of the layout that gives every cell the
// same width when on is true. By default a cell is as wide as its content
// needs, and only cells that do not fit are narrowed.
func (cs Columns) WithEqualWidth(on bool) Columns {
	return cs
}

// WithWidths returns a copy of the layout whose cells have the given
// widths in terminal columns, from left to right. A width of 0, and every
// cell past the end of the list, stays as wide as its content needs.
// Fixed widths win over [Columns.WithEqualWidth].
//
//	pterm.NewColumns(sidebar, body).WithWidths(24) // sidebar 24, body the rest
func (cs Columns) WithWidths(columns ...int) Columns {
	return cs
}

// WithWidth returns a copy of the layout that fits into columns terminal
// columns instead of the width it is given. The default is 0, the width it
// is given.
func (cs Columns) WithWidth(columns int) Columns {
	return cs
}

// Render prints the columns on the default output. See "Printing" in the package doc.
func (cs Columns) Render() {}

// String returns what Render would print. See "Printing" in the package doc.
func (cs Columns) String() string {
	return ""
}

// View returns the columns laid out for c. It makes Columns a [Viewer].
func (cs Columns) View(c Canvas) string {
	return ""
}

// WriteTo writes the columns to w. See "Printing" in the package doc.
func (cs Columns) WriteTo(w io.Writer) (int64, error) {
	return 0, nil
}
