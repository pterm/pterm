package screen

import (
	"bytes"
	"slices"
	"strings"
	"sync"
)

// Decorator puts a prefix in front of every line that goes through a
// screen: normal output as well as the content of regions. A flow uses one
// to draw its rail. Push one with [Writer.Push].
//
// The prefixes are opaque to the screen and may contain escape sequences
// for styling. They should close every style they open.
type Decorator struct {
	// Prefix goes in front of every line.
	Prefix string

	// Mark returns the prefix for the first line of an entry that carries
	// the given mark, in place of Prefix. A rail puts the glyph of a status
	// line where its own glyph would be. The result must be as wide as
	// Prefix. Without Mark, the mark follows Prefix.
	//
	// Mark is called with a lock of this package held, like the functions
	// of a [Config]. It must not call into the package, [Writer.Width]
	// included, or it waits for that lock forever.
	Mark func(mark string) string
}

// decoration is a pushed Decorator and the display width of its prefix.
type decoration struct {
	Decorator

	width int
}

// Push puts d on top of the decorators of the screen of w. From then on
// every line on that screen starts with the prefixes of all decorators, the
// one pushed first on the left. That includes the lines of other writers on
// the same terminal and of regions that are already open.
//
// Decorated lines are wrapped by the screen at the width that the prefixes
// leave, so every row of the terminal carries them. Decorators work the
// same in static mode.
//
// The returned pop removes d again. It must be called; calling it more than
// once is fine. Decorators may be popped in any order.
//
// Neither Push nor pop runs a view: the views of open regions learn the
// new width with the next frame, as after a resize. So a caller may hold a
// lock of its own that views take.
func (w *Writer) Push(d Decorator) (pop func()) {
	s := w.enter()
	defer s.unlock()

	s.hold()

	dec := &decoration{Decorator: d, width: w.width(d.Prefix)}

	s.decos = append(s.decos, dec)
	s.decoGen++
	s.redecorate()

	return sync.OnceFunc(func() { s.pop(w, dec) })
}

// pop removes dec, which w pushed, from the screen.
func (s *screen) pop(w *Writer, dec *decoration) {
	defer s.release()

	s.lock()
	defer s.unlock()

	if len(s.decos) == 1 && s.lw == nil && len(s.pending) > 0 {
		// Nothing holds the unfinished line back any longer. It was
		// written under the decorator, so it leaves with the prefix.
		before := s.style
		lines, _ := s.layout(w, Text(string(s.pending)), w.cols(), &s.style)
		out := strings.Join(lines, "\n")
		out = before.close() + out + s.style.open()
		s.pending = nil

		if s.mid {
			out = "\n" + out
		}

		// Popping has no error path, so the next Write reports a failure.
		_, err := s.direct(w.dest(), []byte(out))
		s.report(err)

		s.mid = true
	}

	s.decos = slices.DeleteFunc(s.decos, func(d *decoration) bool { return d == dec })
	s.decoGen++
	s.redecorate()
}

// redecorate lets a frame draw the regions with the decorators as they
// are now. The views run with that frame and not here.
func (s *screen) redecorate() {
	if s.lw != nil {
		s.dirty = true
		s.pump(false)
	}
}

// Width returns the width in cells that the decorators leave for a line of
// output through w, or zero if the width of the terminal is unknown.
func (w *Writer) Width() int {
	s := w.enter()
	defer s.unlock()

	return s.usable(w.cols())
}

// usable returns what the prefixes of the decorators leave of cols columns.
func (s *screen) usable(cols int) int {
	if cols <= 0 {
		return 0
	}

	for _, d := range s.decos {
		cols -= d.width
	}

	return max(cols, 1)
}

// gutter returns what goes in front of the first line of an entry with the
// given mark and in front of its other lines.
func (s *screen) gutter(w *Writer, mark string) (first, rest string) {
	first, rest = mark, strings.Repeat(" ", w.width(mark))

	for i, d := range slices.Backward(s.decos) {
		if i == len(s.decos)-1 && mark != "" && d.Mark != nil {
			first, rest = d.Mark(mark), d.Prefix

			continue
		}

		first, rest = d.Prefix+first, d.Prefix+rest
	}

	return first, rest
}

// layout returns the lines to print for c at cols columns: its text with
// the gutter in front. Under decorators it wraps the text so that no line
// is longer than the terminal is wide, because a row that the terminal
// wraps by itself would start without the prefixes.
//
// Every line closes the styles and the hyperlink that it leaves open, and
// the line after it opens them again behind its gutter. st is the style
// that the first line continues, and holds the style behind the last line
// afterwards. A nil st stands for the content of a region or an entry: it
// starts in no style and is sanitized, which normal output is not.
//
// cursor is the place of c.Cursor in the lines, nil if c asks for none.
func (s *screen) layout(w *Writer, c Content, cols int, st *style) (out []string, cursor *spot) {
	if st == nil {
		st = &style{}
		c.Mark, c.Text = w.sanitize(c.Mark), w.sanitize(c.Text)
	}

	if strings.IndexByte(c.Mark, esc) >= 0 {
		// The style of a mark ends with the mark.
		var ms style

		ms.scan(c.Mark)
		c.Mark += ms.close()
	}

	lines := strings.Split(strings.TrimSuffix(c.Text, "\n"), "\n")

	styled := !st.plain() || strings.IndexByte(c.Text, esc) >= 0

	if c.Cursor != nil {
		// A cell outside of the text counts as the nearest one inside.
		line := min(max(c.Cursor.Line, 0), len(lines)-1)
		cursor = &spot{line: line, col: w.clampCol(lines[line], c.Cursor.Col)}
	}

	first, rest := s.gutter(w, c.Mark)
	if first == "" && rest == "" && !styled {
		return lines, cursor
	}

	width := 0
	if len(s.decos) > 0 && cols > 0 && w.cfg.Wrap != nil {
		width = max(cols-w.width(rest), 1)
	}

	out = make([]string, 0, len(lines))

	// place is where the cursor goes, counted in the lines of the result.
	var place *spot

	for i, line := range lines {
		if styled && line != "" {
			open := st.open()
			st.scan(line)
			line = open + line

			// Lines that Wrap returns close their styles themselves.
			if width == 0 {
				line += st.close()
			}
		}

		pieces := []string{line}
		if width > 0 {
			pieces = strings.Split(w.cfg.Wrap(line, width), "\n")
		}

		for j, piece := range pieces {
			g := rest
			if i == 0 && j == 0 {
				g = first
			}

			if cursor != nil && cursor.line == i && place == nil {
				// The cell is in this piece if the piece is long enough
				// for it, or the last one.
				if n := w.width(piece); cursor.col <= n || j == len(pieces)-1 {
					place = &spot{line: len(out), col: w.width(g) + w.clampCol(piece, cursor.col)}
				} else {
					cursor.col -= n
				}
			}

			if piece == "" {
				// An empty line shows the rail and no spaces behind it. The
				// cursor still goes where the text of the line would start.
				g = strings.TrimRight(g, " ")
			}

			out = append(out, g+piece)
		}
	}

	return out, place
}

// spot is a place in laid out lines: a line and a column of it, counted in
// cells from the start of the line.
type spot struct {
	line, col int
}

// decorate returns block, which holds complete lines of normal output, with
// every line laid out for the decorators. The style of the normal output
// carries from line to line.
func (s *screen) decorate(w *Writer, block []byte) []byte {
	if len(s.decos) == 0 {
		return block
	}

	cols := s.colsFor(w)

	var out []byte

	for line := range bytes.Lines(block) {
		rows, _ := s.layout(w, Text(string(bytes.TrimSuffix(line, []byte("\n")))), cols, &s.style)
		for _, row := range rows {
			out = append(out, row...)
			out = append(out, '\n')
		}
	}

	return out
}
