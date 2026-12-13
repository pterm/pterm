//nolint:revive // stub bodies leave their parameters unused; remove with the implementation
package pterm

import "io"

// A Table prints rows of cells in aligned columns. By default it has no
// borders: a header row in faint capitals, a thin rule, then the rows,
// three spaces between columns.
//
//	NAME        STATUS     REPLICAS   AGE
//	─────────────────────────────────────
//	api         running           5    4d
//	scheduler   degraded          1   12h
//
//	pterm.NewTable(rows).WithHeader(true).Render()
//
// A column that holds only numbers aligns right, header included; every
// other column aligns left. A number is a cell of digits with an optional
// sign, separators, decimal point and unit: 5, -3.2, 1,284, 41%, 12h,
// 1.2 GB. Empty cells and the header do not count. Set the alignment of a
// column yourself with [Table.WithColumnAlign]:
//
//	t = t.WithColumnAlign(2, pterm.AlignRight) // the third column
//
// A table colors no cell itself. Cells may hold styled text and line
// breaks, so a cell gets its color from the caller:
//
//	{"api", pterm.ToneSuccess.Sprint("running"), "5", "4d"}
//
// Columns are as wide as their widest cell. A table never gets wider than
// the width it is given, on a terminal, inside a [Box] or under its own
// [Table.WithWidth]. When it does not fit, it gives width up in this
// order:
//
//  1. Columns marked with [Table.WithColumnOptional] are dropped, the
//     rightmost first.
//  2. Columns marked with [Table.WithColumnShrink] narrow to their
//     minimum, 12 cells or [Table.WithColumnMinWidth]. Their cells are cut
//     with an ellipsis.
//  3. Every other column narrows, the widest first, and its cells are cut
//     at the end with an ellipsis, down to one character and the ellipsis.
//  4. If that is still too wide, columns leave from the right until the
//     table fits. The first column always stays.
//
// So mark what may go, and a value you care about is never cut: steps 3
// and 4 only happen to a table that has nothing left to give. Without a
// known width, as in a pipe or a file, nothing is fitted and every column
// is printed in full.
//
// The zero Table has no rows and prints nothing.
type Table struct {
	rows [][]string
}

// A Shrink says whether a table column may get narrower than its content
// when the table does not fit, and which end of a cell is cut then.
//
// The zero Shrink is [ShrinkNever].
type Shrink int

// The ways a table column shrinks.
const (
	// ShrinkNever keeps the column as wide as its content. It is the zero
	// value.
	ShrinkNever Shrink = iota

	// ShrinkEnd cuts the end of a cell and puts an ellipsis there. It
	// suits text that still reads without its end, like a sentence.
	ShrinkEnd

	// ShrinkStart cuts the start of a cell and puts an ellipsis there. It
	// suits paths, whose end says the most.
	ShrinkStart
)

// String returns the name of the constant in lower case, such as "end",
// and a text like Shrink(42) for a value that is none of them.
func (s Shrink) String() string {
	return ""
}

// NewTable returns a table of rows, each a slice of cells. Rows may differ
// in length; missing cells are empty. The table reads rows when it renders
// and does not copy them.
//
// The first row is data like any other. When it holds the column names,
// say so with [Table.WithHeader]:
//
//	pterm.NewTable([][]string{
//		{"Name", "Status", "Replicas"},
//		{"api", "running", "5"},
//	}).WithHeader(true).Render()
//
// Options also draw borders, stripe the rows and decide what happens when
// the table is wider than the terminal.
func NewTable(rows [][]string) Table {
	return Table{rows: rows}
}

// NewTableFromCSV returns a table of the records that r yields as
// comma-separated values. It reads r to the end and returns the first
// error of the CSV parser. The first record is a row like any other: add
// [Table.WithHeader] when it holds the column names.
//
//	t, err := pterm.NewTableFromCSV(file)
//	if err != nil {
//		return err
//	}
//	t.WithHeader(true).Render()
//
// For other separators, read the records with [encoding/csv] and pass them
// to [NewTable].
func NewTableFromCSV(r io.Reader) (Table, error) {
	return Table{}, nil
}

// NewTableFromStructs returns a table with one row for each element of
// rows and one column for each exported field of T, and switches the
// header row on.
//
// T is a struct or a pointer to a struct; a nil pointer gives a row of
// empty cells, and any other T a single column. The header of a column is
// the field name, or the name in the field's pterm tag. A field tagged
// `pterm:"-"` gets no column. Values are formatted like [fmt.Sprint] does.
//
//	type service struct {
//		Name   string
//		Uptime time.Duration `pterm:"Up for"`
//		secret string        // not exported: no column
//	}
//
//	pterm.NewTableFromStructs(services).Render()
func NewTableFromStructs[T any](rows []T) Table {
	return Table{}
}

// WithHeader returns a copy of the table that treats its first row as the
// header when on is true: printed in faint capitals with a rule below. The
// default is false; a table without a header has no rule.
func (t Table) WithHeader(on bool) Table {
	return t
}

// WithBorder returns a copy of the table framed and ruled in the given
// border style. The default is [BorderNone].
func (t Table) WithBorder(border Border) Table {
	return t
}

// WithRowLines returns a copy of the table that draws a line between rows
// when on is true. Use it for cells of several lines. The default is false.
func (t Table) WithRowLines(on bool) Table {
	return t
}

// WithStripes returns a copy of the table that prints every second row in
// [ToneMuted] when on is true, which helps the eye follow long rows. The
// default is false.
func (t Table) WithStripes(on bool) Table {
	return t
}

// WithColumnAlign returns a copy of the table that aligns the cells and the
// header of one column. Columns count from 0; a column the table does not
// have is ignored, here and in the other column options. Without it, a
// column of numbers aligns right and any other column left.
func (t Table) WithColumnAlign(column int, alignment Alignment) Table {
	return t
}

// WithColumnMinWidth returns a copy of the table that keeps one column at
// least columns terminal columns wide, also when [Table.WithColumnShrink]
// narrows it. The default is 0: as wide as the content. Columns count
// from 0.
func (t Table) WithColumnMinWidth(column, columns int) Table {
	return t
}

// WithColumnMaxWidth returns a copy of the table that keeps one column at
// most columns terminal columns wide. Wider cells wrap onto more lines.
// The default is 0: no limit. Columns count from 0.
func (t Table) WithColumnMaxWidth(column, columns int) Table {
	return t
}

// WithColumnShrink returns a copy of the table that may narrow one column,
// cutting its cells with an ellipsis, when the table is too wide:
// [ShrinkEnd] for text, [ShrinkStart] for paths. A column narrows down to
// 12 terminal columns, or to the minimum set with
// [Table.WithColumnMinWidth]. It narrows after the optional columns are
// gone, see [Table.WithColumnOptional], and before any other column is
// touched; the order is fixed. Columns count from 0. The default is
// [ShrinkNever].
func (t Table) WithColumnShrink(column int, shrink Shrink) Table {
	return t
}

// WithColumnOptional returns a copy of the table that may hide one column
// when the table is too wide: the column has the lowest priority and is
// the first thing the table drops. An optional column is dropped before
// any column is narrowed, also one marked with [Table.WithColumnShrink],
// and of several optional columns the rightmost goes first. Columns count
// from 0. The default is false.
//
//	t = t.WithColumnOptional(3, true) // hide the description when space is short
func (t Table) WithColumnOptional(column int, on bool) Table {
	return t
}

// WithWidth returns a copy of the table that fits into columns terminal
// columns instead of the width it is given. It holds where that width is
// unknown, as in a file, and never makes the table wider than a known
// width. The default is 0, the width it is given.
func (t Table) WithWidth(columns int) Table {
	return t
}

// Render prints the table on the default output. See "Printing" in the package doc.
func (t Table) Render() {}

// String returns what Render would print. See "Printing" in the package doc.
func (t Table) String() string {
	return ""
}

// View returns the table laid out for c. It makes Table a [Viewer].
func (t Table) View(c Canvas) string {
	return ""
}

// WriteTo writes the table to w. See "Printing" in the package doc.
func (t Table) WriteTo(w io.Writer) (int64, error) {
	return 0, nil
}
