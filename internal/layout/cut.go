package layout

import (
	"iter"
	"strings"
)

// Align positions text inside a wider space: horizontally for [Ruler.Pad]
// and [Ruler.JoinVertical], vertically for [Ruler.JoinHorizontal], and the
// cut for [Ruler.Truncate].
type Align int

// Alignments. Start is left or top, End is right or bottom. The zero value
// is Start.
const (
	Start Align = iota
	Center
	End
)

// Slice returns the columns [start, end) of every line of s. A grapheme
// cluster that crosses either boundary is left out, so a line of the result
// can be narrower than end-start. Each line opens the styles and hyperlink
// active where it starts and closes them where it ends. Escape sequences
// other than SGR and OSC 8 outside the range are dropped.
func (r Ruler) Slice(s string, start, end int) string {
	start = max(start, 0)

	var (
		b     strings.Builder
		st    style
		first = true
		guard = hasEscape(s)
	)

	for line := range strings.SplitSeq(s, "\n") {
		if !first {
			b.WriteByte('\n')
		}

		first = false
		st, _ = r.slice(&b, line, start, end, st, guard)
	}

	return b.String()
}

// slice writes the columns [start, end) of line to b. st is the state before
// line. It returns the state after the whole line and the number of columns
// written. guard says whether the line may get join guards, see
// [lineWriter].
func (r Ruler) slice(b *strings.Builder, line string, start, end int, st style, guard bool) (style, int) {
	w := lineWriter{b: b, st: st, guard: guard}
	col, written, done := 0, 0, false
	sc := r.scan(line)

	for t, ok := sc.next(); ok; t, ok = sc.next() {
		switch {
		case t.esc && (done || col < start):
			w.st.apply(t.s)
		case t.esc:
			w.escape(t.s)
		case done:
		case col+t.width > end:
			done = true

			w.endLine()

		case col >= start:
			w.text(t.s)

			written += t.width
		}

		col += t.width
	}

	w.endLine()

	return w.st, written
}

// normalize makes every line of s self-contained: each line opens the
// styles it inherits from the lines before and closes what it leaves open.
// guard says whether the lines may get join guards, see [lineWriter]: a
// function that writes s among other text passes whether any of that text
// came with escape sequences.
func (r Ruler) normalize(s string, guard bool) string {
	if isASCII(s) {
		return s
	}

	var (
		b     strings.Builder
		st    style
		first = true
	)

	b.Grow(len(s))

	for line := range strings.SplitSeq(s, "\n") {
		if !first {
			b.WriteByte('\n')
		}

		first = false
		st, _ = r.slice(&b, line, 0, r.lineWidth(line), st, guard)
	}

	return b.String()
}

// Truncate cuts every line of s that is wider than width down to width
// columns, including tail, which marks the cut. at says where the cut goes:
// Start keeps the end of the line, End keeps the start, and Center keeps both
// ends and cuts the middle. Grapheme clusters and escape sequences are never
// split, styles and hyperlinks are closed at the cut and re-opened after it,
// and tail is written outside of them. A tail wider than width is cut itself.
// Lines that fit are kept, made self-contained like the cut ones. A width
// below 1 returns s unchanged.
func (r Ruler) Truncate(s string, width int, tail string, at Align) string {
	if width < 1 {
		return s
	}

	guard := hasEscape(s, tail)

	var tb strings.Builder
	r.slice(&tb, strings.ReplaceAll(tail, "\n", ""), 0, width, style{}, guard)
	tail = tb.String()
	budget := width - r.lineWidth(tail)

	var (
		b     strings.Builder
		st    style
		first = true
	)

	b.Grow(len(s))

	for line := range strings.SplitSeq(s, "\n") {
		if !first {
			b.WriteByte('\n')
		}

		first = false
		lw := r.lineWidth(line)

		switch {
		case lw <= width && st.plain() && strings.IndexByte(line, esc) < 0:
			b.WriteString(line)
		case lw <= width:
			st, _ = r.slice(&b, line, 0, lw, st, guard)
		case at == Start:
			b.WriteString(tail)
			st, _ = r.slice(&b, line, lw-budget, lw, st, guard)
		case at == Center:
			head := (budget + 1) / 2
			r.slice(&b, line, 0, head, st, guard)
			b.WriteString(tail)
			st, _ = r.slice(&b, line, lw-(budget-head), lw, st, guard)

		default:
			st, _ = r.slice(&b, line, 0, budget, st, guard)
			b.WriteString(tail)
		}
	}

	return b.String()
}

// isASCII reports whether s is printable ASCII and newlines only, which no
// function here needs to rewrite.
func isASCII(s string) bool {
	for i := range len(s) {
		if c := s[i]; (c < 0x20 && c != '\n') || c >= 0x7f {
			return false
		}
	}

	return true
}

// A Cluster is one grapheme cluster of a line in the style it has there.
type Cluster struct {
	// Text is the grapheme cluster and Width the columns it takes.
	Text  string
	Width int

	// Open holds the escape sequences that restore the styles and the
	// hyperlink active at the cluster, and Close those that end them
	// again. Both are empty where the cluster is plain.
	Open, Close string

	// Paints says whether a space in this style shows on the screen, as a
	// colored or a lined cell.
	Paints bool
}

// Clusters calls yield for each grapheme cluster of line, in order, with
// the style that the escape sequences before it leave active. Escape
// sequences other than SGR and OSC 8 change no style.
func (r Ruler) Clusters(line string) iter.Seq[Cluster] {
	return func(yield func(Cluster) bool) {
		var st style

		sc := r.scan(line)

		for t, ok := sc.next(); ok; t, ok = sc.next() {
			if t.esc {
				st.apply(t.s)

				continue
			}

			cl := Cluster{Text: t.s, Width: t.width, Paints: st.paintsSpaces()}

			if !st.plain() {
				var open, end strings.Builder

				open.WriteString(st.link)
				st.writeSGR(&open)

				if st.n > 0 {
					end.WriteString(sgrReset)
				}

				if st.link != "" {
					end.WriteString(linkClose)
				}

				cl.Open, cl.Close = open.String(), end.String()
			}

			if !yield(cl) {
				return
			}
		}
	}
}
