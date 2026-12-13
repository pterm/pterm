package layout

import "strings"

// Pad makes every line of s exactly width columns wide. Shorter lines get
// spaces on the side that a says: Start pads on the right, End on the left,
// and Center on both, with the odd space on the right. Longer lines are cut
// at the end, and a wide grapheme cluster that the cut would split is
// replaced by padding. The padding is never styled. A width below 1 returns
// s unchanged.
func (r Ruler) Pad(s string, width int, a Align) string {
	return r.pad(s, width, a, hasEscape(s))
}

// pad is [Ruler.Pad] with the guard of the calling function, see
// [Ruler.normalize].
func (r Ruler) pad(s string, width int, a Align, guard bool) string {
	if width < 1 {
		return s
	}

	var (
		b     strings.Builder
		cut   strings.Builder
		st    style
		first = true
	)

	b.Grow(len(s))

	for line := range strings.SplitSeq(s, "\n") {
		if !first {
			b.WriteByte('\n')
		}

		first = false

		var n int

		cut.Reset()
		st, n = r.slice(&cut, line, 0, width, st, guard)

		left, right := 0, width-n

		switch a {
		case End:
			left, right = right, 0
		case Center:
			left, right = right/2, right-right/2
		}

		writeSpaces(&b, left)
		b.WriteString(cut.String())
		writeSpaces(&b, right)
	}

	return b.String()
}

// Indent puts n spaces in front of every line of s that is not empty.
func Indent(s string, n int) string {
	if n < 1 {
		return s
	}

	prefix := strings.Repeat(" ", n)

	var b strings.Builder
	b.Grow(len(s) + n*(strings.Count(s, "\n")+1))

	first := true
	for line := range strings.SplitSeq(s, "\n") {
		if !first {
			b.WriteByte('\n')
		}

		first = false

		if line != "" {
			b.WriteString(prefix)
			b.WriteString(line)
		}
	}

	return b.String()
}

// TrimRight removes the spaces at the end of every line of s that show
// nothing. A space under a background color, reverse video, an underline, an
// overline or a strike-through shows as a colored or lined cell, so it stays,
// and so do the spaces before it. Escape sequences between and after the
// removed spaces are kept in their order.
func TrimRight(s string) string {
	var (
		b  strings.Builder
		st style
	)

	b.Grow(len(s))

	first := true
	for line := range strings.SplitSeq(s, "\n") {
		if !first {
			b.WriteByte('\n')
		}

		first = false

		trimRightLine(&b, line, &st)
	}

	return b.String()
}

// trimRightLine writes line without its trailing spaces. st is the style
// where the line starts, and is updated to the style where it ends.
func trimRightLine(b *strings.Builder, line string, st *style) {
	// end is the byte offset right after the last byte that is neither a
	// space that shows nothing nor part of an escape sequence. A combining
	// mark after a space counts, so a cluster that starts with a space stays
	// whole.
	end := 0

	for i := 0; i < len(line); {
		switch {
		case line[i] == esc:
			n := escapeLen(line[i:])
			st.apply(line[i : i+n])
			i += n

		case line[i] == ' ' && !st.paintsSpaces():
			i++
		default:
			i++
			end = i
		}
	}

	b.WriteString(line[:end])

	for i := end; i < len(line); {
		if line[i] != esc {
			i++

			continue
		}

		n := escapeLen(line[i:])
		b.WriteString(line[i : i+n])
		i += n
	}
}

// JoinHorizontal places blocks side by side, gap columns apart, and returns
// the joined lines. Every block takes the width of its widest line; a block
// with fewer lines than the tallest one is placed at the top, middle or
// bottom as v says (Start, Center or End). Lines end after the last block
// with content on that row, so the result has no trailing padding.
func (r Ruler) JoinHorizontal(v Align, gap int, blocks ...string) string {
	gap = max(gap, 0)
	guard := hasEscape(blocks...)
	lines := make([][]string, len(blocks))
	widths := make([]int, len(blocks))
	height := 0

	for i, block := range blocks {
		lines[i] = strings.Split(r.normalize(block, guard), "\n")
		widths[i] = r.Width(block)
		height = max(height, len(lines[i]))
	}

	offsets := make([]int, len(blocks))
	for i := range blocks {
		offsets[i] = offset(height-len(lines[i]), v)
	}

	at := func(i, row int) string {
		row -= offsets[i]
		if row < 0 || row >= len(lines[i]) {
			return ""
		}

		return lines[i][row]
	}

	var b strings.Builder

	for row := range height {
		if row > 0 {
			b.WriteByte('\n')
		}

		last := -1

		for i := range blocks {
			if at(i, row) != "" {
				last = i
			}
		}

		// prev is the line that ends where the next one starts, with no
		// padding in between.
		prev := ""

		for i := 0; i <= last; i++ {
			line := at(i, row)
			if line != "" && guard {
				b.WriteString(r.seam(prev, line))
			}

			if line != "" {
				b.WriteString(line)

				prev = line
			}

			if n := widths[i] - r.lineWidth(line) + gap; i < last && n > 0 {
				writeSpaces(&b, n)

				prev = ""
			}
		}
	}

	return b.String()
}

// seam returns what has to stand between the lines left and right when right
// is written right after left: a reset where the last grapheme cluster of
// left and the first of right would join into one, and nothing otherwise.
// Both lines are self-contained, so the reset changes no style. Blocks that
// are all plain get no seam, see [lineWriter].
func (r Ruler) seam(left, right string) string {
	if left == "" || right == "" || (left[len(left)-1] < 0x80 && right[0] < 0x80) {
		return ""
	}

	last := r.lastToken(left)
	sc := r.scan(right)

	if first, _ := sc.next(); !last.esc && !first.esc && joins(last.s, first.s) {
		return sgrReset
	}

	return ""
}

// lastToken returns the last token of line.
func (r Ruler) lastToken(line string) token {
	var last token

	sc := r.scan(line)
	for t, ok := sc.next(); ok; t, ok = sc.next() {
		last = t
	}

	return last
}

// JoinVertical stacks blocks and aligns each block as a whole within the
// widest block, as h says (Start, Center or End). Lines are indented, never
// padded on the right.
func (r Ruler) JoinVertical(h Align, blocks ...string) string {
	guard := hasEscape(blocks...)

	widest := 0
	for _, block := range blocks {
		widest = max(widest, r.Width(block))
	}

	parts := make([]string, len(blocks))
	for i, block := range blocks {
		parts[i] = Indent(r.normalize(block, guard), offset(widest-r.Width(block), h))
	}

	return strings.Join(parts, "\n")
}

// offset returns how much of the free space goes before content aligned
// as a says.
func offset(free int, a Align) int {
	switch a {
	case Center:
		return free / 2
	case End:
		return free
	default:
		return 0
	}
}

func writeSpaces(b *strings.Builder, n int) {
	for range n {
		b.WriteByte(' ')
	}
}
