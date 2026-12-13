package pterm

import (
	"encoding/csv"
	"fmt"
	"io"
	"maps"
	"reflect"
	"strings"

	"github.com/pterm/pterm/internal/layout"
)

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

	header   bool
	border   Border
	rowLines bool
	stripes  bool
	width    int

	// columns holds the options of single columns by index. A Table never
	// writes into the map it shares with its copies.
	columns map[int]tableColumn
}

// tableColumn is what the column options of a [Table] set for one column.
type tableColumn struct {
	align    Alignment
	hasAlign bool

	minWidth, maxWidth int

	shrink   Shrink
	optional bool
}

// withColumn returns a copy of the table with change applied to the options
// of one column.
func (t Table) withColumn(column int, change func(col *tableColumn)) Table {
	if column < 0 {
		return t
	}

	columns := make(map[int]tableColumn, len(t.columns)+1)
	maps.Copy(columns, t.columns)

	col := columns[column]
	change(&col)
	columns[column] = col
	t.columns = columns

	return t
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
	switch s {
	case ShrinkNever:
		return "never"
	case ShrinkEnd:
		return "end"
	case ShrinkStart:
		return "start"
	}

	return fmt.Sprintf("Shrink(%d)", int(s))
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
	if r == nil {
		return Table{}, nil
	}

	reader := csv.NewReader(r)
	// Rows of a table may differ in length, so records may too.
	reader.FieldsPerRecord = -1

	rows, err := reader.ReadAll()
	if err != nil {
		return Table{}, fmt.Errorf("pterm: read table from CSV: %w", err)
	}

	return Table{rows: rows}, nil
}

// NewTableFromStructs returns a table with one row for each element of
// rows and one column for each exported field of T, and switches the
// header row on.
//
// T is a struct or a pointer to a struct; a nil pointer gives a row of
// empty cells, and any other T a single column named Value. The header of a column is
// the field name, or the name in the field's pterm tag. A field tagged
// `pterm:"-"` gets no column. Values are formatted like [fmt.Sprint] does,
// except a [time.Duration], which reads 4d, 12h or 1m 12s.
//
//	type service struct {
//		Name   string
//		Uptime time.Duration `pterm:"Up for"`
//		secret string        // not exported: no column
//	}
//
//	pterm.NewTableFromStructs(services).Render()
func NewTableFromStructs[T any](rows []T) Table {
	return Table{rows: structRows(reflect.TypeFor[T](), reflect.ValueOf(rows)), header: true}
}

// WithHeader returns a copy of the table that treats its first row as the
// header when on is true: printed in faint capitals with a rule below. The
// default is false; a table without a header has no rule.
func (t Table) WithHeader(on bool) Table {
	t.header = on

	return t
}

// WithBorder returns a copy of the table framed and ruled in the given
// border style. The default is [BorderNone].
func (t Table) WithBorder(border Border) Table {
	if border < BorderNone || border > BorderDouble {
		return t
	}

	t.border = border

	return t
}

// WithRowLines returns a copy of the table that draws a line between rows
// when on is true. Use it for cells of several lines. The default is false.
func (t Table) WithRowLines(on bool) Table {
	t.rowLines = on

	return t
}

// WithStripes returns a copy of the table that prints every second row in
// [ToneMuted] when on is true, which helps the eye follow long rows. The
// default is false.
func (t Table) WithStripes(on bool) Table {
	t.stripes = on

	return t
}

// WithColumnAlign returns a copy of the table that aligns the cells and the
// header of one column. Columns count from 0; a column the table does not
// have is ignored, here and in the other column options. Without it, a
// column of numbers aligns right and any other column left.
func (t Table) WithColumnAlign(column int, alignment Alignment) Table {
	if alignment < AlignLeft || alignment > AlignRight {
		return t
	}

	return t.withColumn(column, func(col *tableColumn) { col.align, col.hasAlign = alignment, true })
}

// WithColumnMinWidth returns a copy of the table that keeps one column at
// least columns terminal columns wide, also when [Table.WithColumnShrink]
// narrows it. The default is 0: as wide as the content. Columns count
// from 0.
func (t Table) WithColumnMinWidth(column, columns int) Table {
	return t.withColumn(column, func(col *tableColumn) { col.minWidth = max(columns, 0) })
}

// WithColumnMaxWidth returns a copy of the table that keeps one column at
// most columns terminal columns wide. Wider cells wrap onto more lines.
// The default is 0: no limit. Columns count from 0.
func (t Table) WithColumnMaxWidth(column, columns int) Table {
	return t.withColumn(column, func(col *tableColumn) { col.maxWidth = max(columns, 0) })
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
	if shrink < ShrinkNever || shrink > ShrinkStart {
		return t
	}

	return t.withColumn(column, func(col *tableColumn) { col.shrink = shrink })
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
	return t.withColumn(column, func(col *tableColumn) { col.optional = on })
}

// WithWidth returns a copy of the table that fits into columns terminal
// columns instead of the width it is given. It holds where that width is
// unknown, as in a file, and never makes the table wider than a known
// width. The default is 0, the width it is given.
func (t Table) WithWidth(columns int) Table {
	t.width = max(columns, 0)

	return t
}

// Render prints the table on the default output. See "Printing" in the package doc.
func (t Table) Render() {
	render(t)
}

// String returns what Render would print. See "Printing" in the package doc.
func (t Table) String() string {
	return sprint(t)
}

// View returns the table laid out for c. It makes Table a [Viewer].
func (t Table) View(c Canvas) string {
	columns := 0
	for _, row := range t.rows {
		columns = max(columns, len(row))
	}

	if columns == 0 {
		return ""
	}

	ruler := c.lk().ruler

	// Every cell is cleaned here, once, and ragged rows are filled up.
	cells := make([][]string, len(t.rows))
	for i, row := range t.rows {
		cells[i] = make([]string, columns)

		for j, cell := range row {
			cell = c.clean(cell)
			if t.header && i == 0 {
				cell = upper(cell)
			}

			cells[i][j] = cell
		}
	}

	body := cells
	if t.header {
		body = cells[1:]
	}

	cols := make([]layout.Column, columns)
	opts := make([]tableColumn, columns)
	aligns := make([]layout.Align, columns)

	for j := range columns {
		opts[j] = t.columns[j]

		for _, row := range cells {
			cols[j].Width = max(cols[j].Width, ruler.Width(row[j]))
		}

		cols[j].Min, cols[j].Max = opts[j].minWidth, opts[j].maxWidth
		cols[j].Optional = opts[j].optional
		cols[j].Fit = opts[j].shrink != ShrinkNever

		switch {
		case opts[j].hasAlign:
			aligns[j] = layoutAlign(opts[j].align)
		case numeric(body, j):
			aligns[j] = layout.End
		}
	}

	frame := gridOf(c, t.border)
	gap, edges := c.Space(SpaceColumnGap), 0

	if frame.v != "" {
		// A separator is a line with a space on each side, and the frame
		// costs a line and a space at both ends.
		side := c.Cells(frame.v) + 1
		gap, edges = side+1, 2*side
	}

	budget := ownWidth(c, t.width)
	if budget > 0 {
		budget = max(budget-edges, 1)
	}

	widths, shown := fitTable(cols, gap, budget, 1+c.Cells(c.Glyph(GlyphEllipsis)))

	draw := tableDraw{
		c: c, t: t, frame: frame, gap: gap,
		widths: widths, shown: shown, aligns: aligns, opts: opts,
	}

	// A row of empty cells at the end is an empty last line, and a view
	// never ends in a line break.
	return clip(c, strings.TrimRight(draw.lines(cells), "\n"), ownWidth(c, t.width))
}

// WriteTo writes the table to w. See "Printing" in the package doc.
func (t Table) WriteTo(w io.Writer) (int64, error) {
	return writeTo(t, w)
}

// layoutAlign returns the alignment a as the layout package names it.
func layoutAlign(a Alignment) layout.Align {
	switch a {
	case AlignCenter:
		return layout.Center
	case AlignRight:
		return layout.End
	}

	return layout.Start
}

// numeric reports whether column j of rows holds only numbers. Empty cells
// do not count, and a column without any number is no number column.
func numeric(rows [][]string, j int) bool {
	found := false

	for _, row := range rows {
		cell := strings.TrimSpace(layout.Strip(row[j]))
		if cell == "" {
			continue
		}

		if !isNumber(cell) {
			return false
		}

		found = true
	}

	return found
}

// maxUnit is the longest unit a number may carry, in bytes: long enough for
// "req/s" and "items", too short for a word that follows a count.
const maxUnit = 5

// isNumber reports whether s reads as a number: digits with an optional
// sign, separators, decimal point and unit, such as 5, -3.2, 1,284, 41%,
// 12h and 1.2 GB.
func isNumber(s string) bool {
	for _, sign := range []string{"+", "-", "−"} {
		if rest, ok := strings.CutPrefix(s, sign); ok {
			s = rest

			break
		}
	}

	digits := 0
	for digits < len(s) && (isDigit(s[digits]) || strings.IndexByte(",._", s[digits]) >= 0) {
		digits++
	}

	// The number starts and ends with a digit: ".5" and "1." are none.
	if digits == 0 || !isDigit(s[0]) || !isDigit(s[digits-1]) {
		return false
	}

	unit := strings.TrimPrefix(s[digits:], " ")
	if len(unit) > maxUnit {
		return false
	}

	for _, r := range unit {
		if !isUnitRune(r) {
			return false
		}
	}

	return true
}

func isDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

// isUnitRune reports whether r can be part of the unit behind a number.
func isUnitRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '%' || r == '/' || r == '°' || r == 'µ'
}

// fitTable chooses the width of every column of a table that must fit into
// budget cells, gap cells between two columns, and says which columns are
// shown. A budget below 1 means the width is unknown: nothing is fitted.
//
// A table that is too wide gives width up in a fixed order, and stops as
// soon as it fits:
//
//  1. Optional columns go, the rightmost first.
//  2. Columns marked to shrink narrow to their minimum, which is
//     [layout.FitFloor] unless the column sets one.
//  3. Every other column narrows, the widest first, down to floor cells:
//     one character and the ellipsis.
//  4. Columns leave from the right. The first column always stays, and
//     narrows as far as it must.
//
// Within a step the layout package takes width from the widest columns
// first. This function runs the steps one after the other, because the
// order between the kinds of column is a rule of the table.
func fitTable(cols []layout.Column, gap, budget, floor int) (widths []int, shown []bool) {
	n := len(cols)
	natural := make([]int, n)
	shown = make([]bool, n)

	for j, col := range cols {
		natural[j] = max(col.Width, col.Min)
		if col.Max > 0 {
			natural[j] = min(natural[j], col.Max)
		}

		shown[j] = true
	}

	if budget < 1 {
		return natural, shown
	}

	fits := func(widths []int) bool {
		total, count := 0, 0

		for j, w := range widths {
			if shown[j] {
				total += w
				count++
			}
		}

		return total+gap*max(count-1, 0) <= budget
	}

	for j := n - 1; j > 0 && !fits(natural); j-- {
		if cols[j].Optional {
			shown[j] = false
		}
	}

	for last := n - 1; ; last-- {
		if fitted, ok := narrow(cols, natural, shown, gap, budget, floor); ok {
			return fitted, shown
		}

		for last > 0 && !shown[last] {
			last--
		}

		if last <= 0 {
			break
		}

		shown[last] = false
	}

	// Only the first column is left, and it takes what there is.
	widths = make([]int, n)
	widths[0] = max(min(natural[0], budget), 1)

	return widths, shown
}

// narrow runs steps 2 and 3 of [fitTable] on the columns that are shown and
// reports whether the table fits without a column narrower than it may be.
func narrow(cols []layout.Column, natural []int, shown []bool, gap, budget, floor int) (widths []int, ok bool) {
	var (
		index []int
		part  []layout.Column
		least []int
	)

	for j, col := range cols {
		if !shown[j] {
			continue
		}

		low := min(natural[j], floor)
		if col.Fit {
			low = layout.FitFloor
			if col.Min > 0 {
				low = col.Min
			}

			low = min(natural[j], low)
		}

		index = append(index, j)
		least = append(least, low)
		part = append(part, layout.Column{Width: natural[j], Min: low, Fit: col.Fit})
	}

	spread := func(fitted []int) []int {
		widths := make([]int, len(cols))
		for i, j := range index {
			widths[j] = fitted[i]
		}

		return widths
	}

	// Step 2: only the columns marked to shrink give way.
	fitted, _, fit := layout.FitColumns(part, gap, budget)
	if fit && atLeast(fitted, least) {
		return spread(fitted), true
	}

	// Step 3: they stay at their minimum and every other column narrows.
	for i := range part {
		if part[i].Fit {
			part[i] = layout.Column{Width: least[i]}
		} else {
			part[i].Fit = true
		}
	}

	fitted, _, fit = layout.FitColumns(part, gap, budget)

	return spread(fitted), fit && atLeast(fitted, least)
}

// atLeast reports whether no width is below its minimum.
func atLeast(widths, least []int) bool {
	for i, w := range widths {
		if w < least[i] {
			return false
		}
	}

	return true
}

// A grid is the set of glyphs that frames and rules a table.
type grid struct {
	h, v                      string
	topLeft, top, topRight    string
	left, cross, right        string
	botLeft, bottom, botRight string
}

// gridOf returns the glyphs of the border style b as c draws them. The zero
// grid draws no frame.
func gridOf(c Canvas, b Border) grid {
	if b == BorderNone {
		return grid{}
	}

	if c.lk().ascii {
		return grid{"-", "|", "+", "+", "+", "+", "+", "+", "+", "+", "+"}
	}

	switch b {
	case BorderSquare:
		return grid{"─", "│", "┌", "┬", "┐", "├", "┼", "┤", "└", "┴", "┘"}
	case BorderHeavy:
		return grid{"━", "┃", "┏", "┳", "┓", "┣", "╋", "┫", "┗", "┻", "┛"}
	case BorderDouble:
		return grid{"═", "║", "╔", "╦", "╗", "╠", "╬", "╣", "╚", "╩", "╝"}
	}

	return grid{"─", "│", "╭", "┬", "╮", "├", "┼", "┤", "╰", "┴", "╯"}
}

// tableDraw is a table that has its widths: what is left is drawing lines.
type tableDraw struct {
	c     Canvas
	t     Table
	frame grid
	gap   int

	widths []int
	shown  []bool
	aligns []layout.Align
	opts   []tableColumn
}

// lines returns the table as lines joined by newlines. cells holds the
// cleaned cells, the header row first if the table has one.
func (d tableDraw) lines(cells [][]string) string {
	var out []string

	framed := d.frame.v != ""
	if framed {
		out = append(out, d.rule(d.frame.topLeft, d.frame.top, d.frame.topRight))
	}

	for i, row := range cells {
		head := d.t.header && i == 0

		data := i
		if d.t.header {
			data--
		}

		if d.t.rowLines && data > 0 {
			out = append(out, d.rule(d.frame.left, d.frame.cross, d.frame.right))
		}

		tone := ToneDefault

		switch {
		case head:
			tone = ToneFaint
		case d.t.stripes && data%2 == 1:
			tone = ToneMuted
		}

		out = append(out, d.row(row, tone)...)

		if head {
			out = append(out, d.rule(d.frame.left, d.frame.cross, d.frame.right))
		}
	}

	if framed {
		out = append(out, d.rule(d.frame.botLeft, d.frame.bottom, d.frame.botRight))
	}

	return strings.Join(out, "\n")
}

// row returns the lines of one row: as many as its tallest cell has.
func (d tableDraw) row(row []string, tone Tone) []string {
	var (
		fitted [][]string
		height int
	)

	for j, cell := range row {
		if !d.shown[j] {
			continue
		}

		lines := strings.Split(d.fit(cell, j), "\n")
		fitted = append(fitted, lines)
		height = max(height, len(lines))
	}

	out := make([]string, height)
	framed := d.frame.v != ""

	for k := range height {
		line := runs{c: d.c}
		i := 0

		if framed {
			line.add(ToneBorder, d.frame.v)
			line.space(1)
		}

		for j := range row {
			if !d.shown[j] {
				continue
			}

			switch {
			case i > 0 && framed:
				line.space(1)
				line.add(ToneBorder, d.frame.v)
				line.space(1)

			case i > 0:
				line.space(d.gap)
			}

			text := ""
			if k < len(fitted[i]) {
				text = fitted[i][k]
			}

			d.cell(&line, tone, text, j)

			i++
		}

		if !framed {
			// The last cell of a line is not padded.
			out[k] = layout.TrimRight(line.String())

			continue
		}

		line.space(1)
		line.add(ToneBorder, d.frame.v)
		out[k] = line.String()
	}

	return out
}

// cell adds text in tone to line, padded to the width of column j.
func (d tableDraw) cell(line *runs, tone Tone, text string, j int) {
	ruler := d.c.lk().ruler
	width := d.widths[j]

	// Colors of the caller's own need the layout to stay balanced inside the
	// cell, which closes them with a reset of its own.
	if strings.IndexByte(text, esc) >= 0 {
		line.raw(ruler.Pad(d.c.Sprint(tone, text), width, d.aligns[j]))

		return
	}

	if ruler.Width(text) > width {
		text = ruler.Pad(text, width, layout.Start)
	}

	free := width - ruler.Width(text)
	left := 0

	switch d.aligns[j] {
	case layout.End:
		left = free
	case layout.Center:
		left = free / 2
	}

	line.space(left)
	line.add(tone, text)
	line.space(free - left)
}

// runs builds one line of a table from parts in tones, and writes each
// change of style once: neighbors that look the same share one style, and
// so do the spaces between them. A table tone only sets the color of the
// text, which spaces do not show, so a run may span them.
type runs struct {
	c     Canvas
	parts []runPart
}

// runPart is a part of a line: text in a tone, spaces, or text that comes
// styled and is written as it is.
type runPart struct {
	tone   Tone
	text   string
	look   string // the tone on a sample, which tells tones apart that look the same
	spaces bool
	raw    bool
}

// add adds text in tone.
func (r *runs) add(tone Tone, text string) {
	r.parts = append(r.parts, runPart{tone: tone, text: text, look: r.c.Sprint(tone, "x")})
}

// space adds n spaces.
func (r *runs) space(n int) {
	if n > 0 {
		r.parts = append(r.parts, runPart{text: strings.Repeat(" ", n), spaces: true})
	}
}

// raw adds styled text as it is.
func (r *runs) raw(text string) {
	r.parts = append(r.parts, runPart{text: text, raw: true})
}

// String returns the line.
func (r *runs) String() string {
	var b strings.Builder

	for i := 0; i < len(r.parts); {
		p := r.parts[i]
		if p.raw || p.spaces || p.text == "" || p.look == "x" {
			b.WriteString(p.text)

			i++

			continue
		}

		// The run ends at the last part in the same look before anything
		// else that is neither spaces nor empty.
		end := i

		for j := i + 1; j < len(r.parts); j++ {
			q := r.parts[j]

			if q.spaces || (!q.raw && q.text == "") {
				continue
			}

			if q.raw || q.look != p.look {
				break
			}

			end = j
		}

		var text strings.Builder
		for _, q := range r.parts[i : end+1] {
			text.WriteString(q.text)
		}

		b.WriteString(r.c.Sprint(p.tone, text.String()))

		i = end + 1
	}

	return b.String()
}

// fit returns cell made to fit the width of column j: wrapped in a column
// with a maximum width, cut with an ellipsis in every other one.
func (d tableDraw) fit(cell string, j int) string {
	ruler := d.c.lk().ruler
	width := d.widths[j]

	if ruler.Width(cell) <= width {
		return cell
	}

	if d.opts[j].maxWidth > 0 {
		return ruler.Wrap(cell, width, layout.KeepSpaces)
	}

	at := layout.End
	if d.opts[j].shrink == ShrinkStart {
		at = layout.Start
	}

	return ruler.Truncate(cell, width, d.c.Glyph(GlyphEllipsis), at)
}

// rule returns a horizontal line of the table. Without a frame it is the
// hairline under the header, exactly as wide as the table. With one, left,
// mid and right are the glyphs where the line meets the vertical ones.
func (d tableDraw) rule(left, mid, right string) string {
	c := d.c

	if d.frame.v == "" {
		total, count := 0, 0

		for j, w := range d.widths {
			if d.shown[j] {
				total += w
				count++
			}
		}

		total += d.gap * max(count-1, 0)
		hair := c.line(lineRule)

		return c.Sprint(ToneBorder, strings.Repeat(hair, max(total/max(c.Cells(hair), 1), 1)))
	}

	each := max(c.Cells(d.frame.h), 1)

	var b strings.Builder

	b.WriteString(left)

	first := true

	for j, w := range d.widths {
		if !d.shown[j] {
			continue
		}

		if !first {
			b.WriteString(mid)
		}

		first = false

		b.WriteString(strings.Repeat(d.frame.h, (w+2)/each))
	}

	b.WriteString(right)

	return c.Sprint(ToneBorder, b.String())
}

// structRows returns the rows of a table for the slice rows, whose elements
// have the type elem: a header row with the names of the exported fields,
// then one row for each element.
func structRows(elem reflect.Type, rows reflect.Value) [][]string {
	pointer := elem.Kind() == reflect.Pointer
	if pointer {
		elem = elem.Elem()
	}

	if elem.Kind() != reflect.Struct {
		out := make([][]string, 0, 1+rows.Len())
		out = append(out, []string{"Value"})

		for i := range rows.Len() {
			out = append(out, []string{valueText(rows.Index(i).Interface())})
		}

		return out
	}

	var (
		fields []int
		header []string
	)

	for i := range elem.NumField() {
		field := elem.Field(i)
		if !field.IsExported() {
			continue
		}

		name := field.Name

		if tag, ok := field.Tag.Lookup("pterm"); ok {
			if tag == "-" {
				continue
			}

			if tag != "" {
				name = tag
			}
		}

		fields = append(fields, i)
		header = append(header, name)
	}

	out := make([][]string, 0, 1+rows.Len())
	out = append(out, header)

	for i := range rows.Len() {
		value := rows.Index(i)
		row := make([]string, len(fields))

		if pointer {
			if value.IsNil() {
				out = append(out, row)

				continue
			}

			value = value.Elem()
		}

		for k, f := range fields {
			row[k] = valueText(value.Field(f).Interface())
		}

		out = append(out, row)
	}

	return out
}
