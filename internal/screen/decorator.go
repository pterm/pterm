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

	// Margins returns the blank cells that the decorator keeps free in
	// front of every line, ahead of Prefix, and behind it, for a terminal
	// whose decorators pushed before this one and Prefix leave cols
	// columns. The screen asks again whenever the width changes, so an
	// inset that centers its column moves with a resize. Margins are
	// clamped so that one column stays, and there are none while the
	// width of the terminal is unknown. A Mark goes behind the left
	// margin.
	//
	// Margins is called with a lock of this package held, like Mark, and
	// must not call into the package.
	Margins func(cols int) (left, right int)

	// OnInterrupt is called when the process receives a signal that ends
	// programs while the decorator is pushed, or when [Interrupt] is
	// called: after the OnInterrupt callbacks of the regions on its screen,
	// the decorator pushed last first, and before the signal is passed on.
	// A flow closes its rail there. While a decorator with OnInterrupt is
	// pushed, the screen handles these signals as it does for a live
	// region, also when no region is open, and the [Config.NoReraise] of
	// the writer that pushed it counts. The callback runs like that of a
	// region, see [Options.OnInterrupt]; it may print and pop decorators.
	OnInterrupt func()
}

// decoration is a pushed Decorator, the writer that pushed it and the
// display width of its prefix.
type decoration struct {
	Decorator

	w     *Writer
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

	if d.OnInterrupt != nil {
		watchRegion(w.cfg.NoReraise)
	}

	dec := &decoration{Decorator: d, w: w, width: w.width(d.Prefix)}

	s.decos = append(s.decos, dec)
	s.decoGen++
	s.redecorate()

	return sync.OnceFunc(func() { s.pop(dec) })
}

// pop removes dec from the screen.
func (s *screen) pop(dec *decoration) {
	defer s.release()

	s.lock()
	defer s.unlock()

	if quiet := dec.w.cfg.NoReraise; dec.OnInterrupt != nil {
		s.after = append(s.after, func() { unwatchRegion(quiet) })
	}

	s.decos = slices.DeleteFunc(s.decos, func(d *decoration) bool { return d == dec })
	s.decoGen++
	s.redecorate()
}

// redecorate lets a frame draw the regions with the decorators as they
// are now. The views run with that frame and not here.
func (s *screen) redecorate() {
	// A line that the terminal shows unfinished started under the old
	// prefixes, so what follows goes on a row of its own.
	s.cont = false

	if s.lw != nil {
		s.dirty = true
		s.pump(false)
	}
}

// interruptDecorators runs the OnInterrupt callbacks of the decorators,
// the one pushed last first.
func (s *screen) interruptDecorators() {
	s.lock()

	var calls []func()

	for _, d := range slices.Backward(s.decos) {
		if d.OnInterrupt != nil {
			calls = append(calls, d.OnInterrupt)
		}
	}

	if len(calls) > 0 && s.lw == nil && !s.mid {
		// Outside of a live phase the terminal echoes Ctrl+C as ^C where
		// the next line would start. The callbacks print their lines over
		// it.
		if d := s.decos[len(s.decos)-1]; d.w.cfg.Live {
			_, err := s.direct(d.w.dest(), []byte(s.style.close()+seqReturn+seqEraseLine+s.style.open()))
			s.report(err)
		}
	}

	s.unlock()

	for _, call := range calls {
		call()
	}
}

// Width returns the width in cells that the decorators leave for a line of
// output through w, or zero if the width of the terminal is unknown.
func (w *Writer) Width() int {
	s := w.enter()
	defer s.unlock()

	return s.usable(w.cols())
}

// usable returns what the prefixes and margins of the decorators leave of
// cols columns.
func (s *screen) usable(cols int) int {
	if cols <= 0 {
		return 0
	}

	for _, d := range s.decos {
		cols -= d.width

		left, right := d.margins(cols)
		cols -= left + right
	}

	return max(cols, 1)
}

// margins returns the margins of d for cols columns, see
// [Decorator.Margins], clamped so that one column stays.
func (d *decoration) margins(cols int) (left, right int) {
	if d.Margins == nil || cols <= 1 {
		return 0, 0
	}

	left, right = d.Margins(cols)
	left = min(max(left, 0), cols-1)
	right = min(max(right, 0), cols-1-left)

	return left, right
}

// pads returns the left margin of every decorator for a terminal of cols
// columns as blanks, the outermost first, and the cells that the
// decorators keep free behind every line.
func (s *screen) pads(cols int) (pads []string, right int) {
	pads = make([]string, len(s.decos))

	for i, d := range s.decos {
		if cols <= 0 {
			break
		}

		cols -= d.width

		l, r := d.margins(cols)
		pads[i] = strings.Repeat(" ", l)
		cols -= l + r
		right += r
	}

	return pads, right
}

// gutter returns what goes in front of the first line of an entry with the
// given mark and in front of its other lines, on a terminal of cols
// columns, and the cells that stay free behind every line.
func (s *screen) gutter(w *Writer, mark string, cols int) (first, rest string, right int) {
	first, rest = mark, strings.Repeat(" ", w.width(mark))

	pads, right := s.pads(cols)

	for i, d := range slices.Backward(s.decos) {
		if i == len(s.decos)-1 && mark != "" && d.Mark != nil {
			first, rest = pads[i]+d.Mark(mark), pads[i]+d.Prefix

			continue
		}

		first, rest = pads[i]+d.Prefix+first, pads[i]+d.Prefix+rest
	}

	return first, rest, right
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

	first, rest, right := s.gutter(w, c.Mark, cols)
	if first == "" && rest == "" && right == 0 && !styled {
		return lines, cursor
	}

	width := 0
	if len(s.decos) > 0 && cols > 0 && w.cfg.Wrap != nil {
		width = max(cols-w.width(rest)-right, 1)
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
