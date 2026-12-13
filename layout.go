//nolint:revive // stub bodies leave their parameters unused; remove with the implementation
package pterm

import "io"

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
	return ""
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
// line. Blank lines between them follow "Blank lines" in the package
// documentation; [Stack.WithGap] sets a fixed number. Center or
// right-align the content with [Stack.WithAlign].
func NewStack(content ...any) Stack {
	return Stack{content: content}
}

// WithGap returns a copy of the stack with gap blank lines between every
// two operands, in place of the automatic ones. The default is the
// automatic rule: none, except in front of a [Section].
func (s Stack) WithGap(gap int) Stack {
	return s
}

// WithAlign returns a copy of the stack that places its content at the
// left, the center or the right of the width. The default is [AlignLeft].
// The content keeps its shape and moves as one block, see
// [Stack.WithEachLine]. On an output of unknown width nothing moves.
//
//	pterm.NewStack(logo, "v1.4.2").WithAlign(pterm.AlignCenter).Render()
func (s Stack) WithAlign(alignment Alignment) Stack {
	return s
}

// WithEachLine returns a copy that aligns every line by itself when on is
// true, which gives centered text a ragged left edge. The default is false:
// the content moves as one block.
func (s Stack) WithEachLine(on bool) Stack {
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
// the width it is given.
func (s Stack) WithWidth(columns int) Stack {
	return s
}

// Render prints the stack on the default output. See "Printing" in the package doc.
func (s Stack) Render() {}

// String returns what Render would print. See "Printing" in the package doc.
func (s Stack) String() string {
	return ""
}

// View returns the stack laid out for c. It makes Stack a [Viewer].
func (s Stack) View(c Canvas) string {
	return ""
}

// WriteTo writes the stack to w. See "Printing" in the package doc.
func (s Stack) WriteTo(w io.Writer) (int64, error) {
	return 0, nil
}
