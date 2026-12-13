package pterm

import (
	"io"
	"strings"

	"github.com/pterm/pterm/internal/layout"
)

// Columns places content side by side, top aligned and four columns apart:
// a row of a grid. Each cell is as wide as its content, and content that
// is a [Viewer] is rendered to fit the share its cell gets. Content that
// aligns itself, such as a centered [Stack], counts as wide as it is
// without the move and aligns within its cell.
//
//	pterm.NewColumns(
//		pterm.NewBox(left).WithTitle("Before"),
//		pterm.NewBox(right).WithTitle("After"),
//	).Render()
//
// The lines of a cell are padded to the width of the cell, so a cell may
// have ragged lines and cells of different heights line up. When the
// cells are too wide together, the widest give way first, each down to 12
// columns or its content if that is narrower. Cells that do not fit side
// by side even then are stacked instead, one blank line apart. For a grid,
// render one Columns value per row and give all of them the same
// [Columns.WithWidths].
//
// The zero Columns has no cells and prints nothing.
type Columns struct {
	cells []any

	gap    int
	hasGap bool

	equal  bool
	widths []int
	width  int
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
// between cells. The default is the theme's [SpaceBlockGap], 4. A gap
// above 4096 columns counts as 4096.
func (cs Columns) WithGap(gap int) Columns {
	cs.gap, cs.hasGap = capped(gap), true

	return cs
}

// WithEqualWidth returns a copy of the layout that gives every cell the
// same width when on is true. By default a cell is as wide as its content
// needs, and only cells that do not fit are narrowed.
func (cs Columns) WithEqualWidth(on bool) Columns {
	cs.equal = on

	return cs
}

// WithWidths returns a copy of the layout whose cells have the given
// widths in terminal columns, from left to right. A width of 0, and every
// cell past the end of the list, stays as wide as its content needs.
// Fixed widths win over [Columns.WithEqualWidth]. A width above 4096
// columns counts as 4096.
//
//	pterm.NewColumns(sidebar, body).WithWidths(24) // sidebar 24, body the rest
func (cs Columns) WithWidths(columns ...int) Columns {
	cs.widths = make([]int, len(columns))
	for i, w := range columns {
		cs.widths[i] = capped(w)
	}

	return cs
}

// WithWidth returns a copy of the layout that fits into columns terminal
// columns instead of the width it is given. It holds where that width is
// unknown and never makes the layout wider than a known width. The
// default is 0, the width it is given. A width above 4096 columns counts
// as 4096.
func (cs Columns) WithWidth(columns int) Columns {
	cs.width = capped(columns)

	return cs
}

// Render prints the columns on the default output. See "Printing" in the package doc.
func (cs Columns) Render() {
	render(cs)
}

// String returns what Render would print. See "Printing" in the package doc.
func (cs Columns) String() string {
	return sprint(cs)
}

// View returns the columns laid out for c. It makes Columns a [Viewer].
func (cs Columns) View(c Canvas) string {
	avail := ownWidth(c, cs.width)
	inner := c.WithWidth(avail)

	gap := c.Space(SpaceBlockGap)
	if cs.hasGap {
		gap = cs.gap
	}

	// Every cell is rendered once at the whole width: that measures it,
	// and the rendering is kept where it fits its share, so nested columns
	// do not double the work at every level. A Viewer that renders nothing
	// is left out, as in a [Stack].
	var cells []columnCell

	for i, v := range cs.cells {
		text := block(inner, v)

		if _, viewer := viewerOf(v); viewer && text == "" {
			continue
		}

		cell := columnCell{content: v, text: text, width: c.Cells(text), fixed: cs.fixed(i)}

		// A cell that aligns itself, such as a centered stack, is as wide
		// as it is without the move, and aligns within its share.
		if a, ok := v.(aligner); ok {
			cell.width, cell.aligned = c.Cells(block(inner, a.unaligned())), true
		}

		cells = append(cells, cell)
	}

	if len(cells) == 0 {
		return ""
	}

	widths, ok := cs.split(avail, cells, gap)
	if !ok {
		// Stacked, every cell gets the whole width.
		blocks := make([]string, len(cells))
		for i, cell := range cells {
			blocks[i] = cell.text
		}

		return strings.Join(blocks, "\n\n")
	}

	blocks := make([]string, len(cells))
	ruler := c.lk().ruler

	for i, cell := range cells {
		// On an unknown width a cell stays unknown too, unless its width
		// is fixed. On a known one it keeps a column, since 0 would make
		// it unknown.
		room := max(widths[i], 1)
		if avail <= 0 && cell.fixed == 0 {
			room = 0
		}

		text := cell.text
		if room != avail && (avail <= 0 || cell.width > room || cell.aligned) {
			text = block(inner.WithWidth(room), cell.content)
		}

		// A cell of a fixed or an equal width is as wide as that width,
		// whatever its content needs.
		if cell.fixed > 0 || cs.equal {
			text = ruler.Pad(text, widths[i], layout.Start)
		}

		blocks[i] = text
	}

	return clip(c, c.lk().laid(layout.TrimRight(ruler.JoinHorizontal(layout.Start, gap, blocks...))), avail)
}

// WriteTo writes the columns to w. See "Printing" in the package doc.
func (cs Columns) WriteTo(w io.Writer) (int64, error) {
	return writeTo(cs, w)
}

// fixed returns the width that [Columns.WithWidths] set for cell i, or 0.
func (cs Columns) fixed(i int) int {
	if i < len(cs.widths) {
		return cs.widths[i]
	}

	return 0
}

// A columnCell is one cell of [Columns] that renders something: its
// content, the content rendered at the whole width and the width of that
// rendering, and the width that [Columns.WithWidths] set for it, or 0.
type columnCell struct {
	content any
	text    string
	width   int
	fixed   int

	// aligned says that the content is an [aligner], whose text at the
	// whole width is wider than the cell.
	aligned bool
}

// split returns the width of every cell on a width of avail, and false
// when the cells do not fit side by side and stack instead. On an unknown
// width nothing is fitted: a cell is as wide as its content or its fixed
// width, and cells of equal width are as wide as the widest.
func (cs Columns) split(avail int, cells []columnCell, gap int) (widths []int, ok bool) {
	n := len(cells)
	cols := make([]layout.Column, n)
	open := 0

	// free counts down from the width, and stops below zero, where the
	// cells cannot fit, so the sum of many wide cells cannot overflow.
	free := avail

	for i, cell := range cells {
		if i > 0 && free >= 0 {
			free -= gap
		}

		if cell.fixed > 0 {
			cols[i].Width = cell.fixed

			if free >= 0 {
				free -= cell.fixed
			}

			continue
		}

		cols[i] = layout.Column{Width: cell.width, Fit: true}
		open++
	}

	if avail <= 0 {
		widths = make([]int, n)
		widest := 0

		for i, col := range cols {
			widths[i] = col.Width
			if col.Fit {
				widest = max(widest, col.Width)
			}
		}

		if cs.equal {
			for i, col := range cols {
				if col.Fit {
					widths[i] = widest
				}
			}
		}

		return widths, true
	}

	if free < 0 {
		return nil, false
	}

	if cs.equal && open > 0 {
		widths = make([]int, n)
		share := free / open

		for i, col := range cols {
			widths[i] = col.Width
			if !col.Fit {
				continue
			}

			if share < 1 || share < min(col.Width, layout.FitFloor) {
				return nil, false
			}

			widths[i] = share
		}

		return widths, true
	}

	widths, _, ok = layout.FitColumns(cols, gap, avail)
	if !ok {
		return nil, false
	}

	// A cell that would give way below its floor is unreadable, so the
	// cells stack instead.
	for i, col := range cols {
		if col.Fit && widths[i] < min(col.Width, layout.FitFloor) {
			return nil, false
		}
	}

	return widths, true
}
