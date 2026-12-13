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
func (w *Writer) Push(d Decorator) (pop func()) {
	s := w.enter()
	defer s.unlock()

	s.hold()

	dec := &decoration{Decorator: d, width: w.width(d.Prefix)}

	s.decos = append(s.decos, dec)
	s.decoGen++

	if s.lw != nil {
		s.request()
	}

	return sync.OnceFunc(func() { s.pop(w, dec) })
}

// pop removes dec, which w pushed, from the screen.
func (s *screen) pop(w *Writer, dec *decoration) {
	defer s.release()

	s.mu.Lock()
	defer s.unlock()

	if len(s.decos) == 1 && s.lw == nil && len(s.pending) > 0 {
		// Nothing holds the unfinished line back any longer. It was
		// written under the decorator, so it leaves with the prefix.
		before := s.style
		out := strings.Join(s.layout(w, Text(string(s.pending)), w.cols(), &s.style), "\n")
		out = before.close() + out + s.style.open()
		s.pending = nil

		if s.mid {
			out = "\n" + out
		}

		// Popping has no error path; a broken destination fails the next
		// Write through the writer.
		_, _ = w.dest().Write([]byte(out))

		s.mid = true
	}

	s.decos = slices.DeleteFunc(s.decos, func(d *decoration) bool { return d == dec })
	s.decoGen++

	if s.lw != nil {
		s.request()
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
func (s *screen) layout(w *Writer, c Content, cols int, st *style) []string {
	if st == nil {
		st = &style{}
		c = Content{Mark: w.sanitize(c.Mark), Text: w.sanitize(c.Text)}
	}

	lines := strings.Split(strings.TrimSuffix(c.Text, "\n"), "\n")

	styled := *st != style{} || strings.IndexByte(c.Text, esc) >= 0

	first, rest := s.gutter(w, c.Mark)
	if first == "" && rest == "" && !styled {
		return lines
	}

	width := 0
	if len(s.decos) > 0 && cols > 0 && w.cfg.Wrap != nil {
		width = max(cols-w.width(rest), 1)
	}

	out := make([]string, 0, len(lines))

	for i, line := range lines {
		if styled && line != "" {
			line = st.open() + line
			st.scan(line)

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

			if piece == "" {
				// An empty line shows the rail and no spaces behind it.
				g = strings.TrimRight(g, " ")
			}

			out = append(out, g+piece)
		}
	}

	return out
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
		for _, row := range s.layout(w, Text(string(bytes.TrimSuffix(line, []byte("\n")))), cols, &s.style) {
			out = append(out, row...)
			out = append(out, '\n')
		}
	}

	return out
}
