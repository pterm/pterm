package layout

import "strings"

// Spaces says what [Ruler.Wrap] does with spaces inside a line. The zero
// value is KeepSpaces.
type Spaces int

const (
	// KeepSpaces keeps runs of spaces and the indentation of each line.
	// Spaces at a soft line break are dropped.
	KeepSpaces Spaces = iota
	// CollapseSpaces turns every run of spaces into one space and drops
	// spaces at the start and end of each line.
	CollapseSpaces
)

// Wrap breaks every line of s into lines of at most width columns. It breaks
// at spaces, and breaks a word that is wider than width between grapheme
// clusters, starting it on the current line when part of it fits there. Line
// breaks in s are kept. Only U+0020 counts as a space. A line may also break
// before and after every cluster that is two columns wide, such as CJK
// ideographs and emoji, as UAX #14 allows.
//
// Every output line is self-contained: it re-opens the styles and hyperlink
// that are active where it starts and closes them at its end. A line is wider
// than width only when it holds a single grapheme cluster wider than width.
// A width below 1 returns s unchanged.
func (r Ruler) Wrap(s string, width int, sp Spaces) string {
	if width < 1 {
		return s
	}

	w := wrapper{width: width, collapse: sp == CollapseSpaces}
	w.lw.b = &w.b
	w.b.Grow(len(s) + len(s)/width)

	first := true
	for line := range strings.SplitSeq(s, "\n") {
		if !first {
			w.newline()
		}

		first = false

		w.line(r.scan(line))
	}

	w.lw.endLine()

	return w.b.String()
}

// wrapper holds the state of one Wrap call. It reads a line word by word and
// keeps no more of it than the tokens of one short word.
type wrapper struct {
	width    int
	collapse bool
	b        strings.Builder
	lw       lineWriter
	col      int

	sc   scanner // the line that is being wrapped
	tok  token   // the next token of the line
	more bool    // tok is valid: the line has not ended

	held [8]token // the tokens of the current word, if they fit
}

// span is a part of a line that has been measured: a run of spaces or a
// word.
type span struct {
	start, end int  // the byte offsets of the part in the line
	width      int  // the columns the part takes
	ascii      bool // the part is ASCII without escape sequences
	held       int  // how many tokens wrapper.held has of the part, -1 if not all
}

// advance reads the next token of the line.
func (w *wrapper) advance() {
	w.tok, w.more = w.sc.next()
}

// offset returns the byte offset at which the next token starts.
func (w *wrapper) offset() int {
	return w.sc.pos - len(w.tok.s)
}

// line wraps one line of the input. It splits the line into space runs and
// words; escape sequences belong to the run or word they appear in. Every
// wide grapheme cluster is a word of its own, so CJK text and emoji can break
// on either side of them, as UAX #14 allows for ideographs.
func (w *wrapper) line(sc scanner) {
	w.sc = sc
	w.advance()

	for {
		space := w.spaceRun()
		if !w.more {
			w.trailing(space)

			return
		}

		w.place(space, w.word())
	}
}

// spaceRun reads the spaces and escape sequences at the start of the rest of
// the line. The width of the run is the number of its spaces.
func (w *wrapper) spaceRun() span {
	run := span{start: w.offset()}

	for ; w.more && (w.tok.esc || w.tok.s == " "); w.advance() {
		if !w.tok.esc {
			run.width++
		}
	}

	run.end = w.offset()
	run.ascii = run.end-run.start == run.width

	return run
}

// word reads the word at the start of the rest of the line, which must not
// start with a space or an escape sequence: the clusters up to the next
// space or wide cluster, with the escape sequences among and after them. A
// wide cluster is a word of its own.
func (w *wrapper) word() span {
	word := span{start: w.offset(), ascii: true}
	wide := w.tok.width > 1

	for first := true; w.more && w.tok.s != " "; first = false {
		t := w.tok
		if !first && !t.esc && (wide || t.width > 1) {
			break
		}

		word.width += t.width

		if !t.esc && len(t.s) == 1 && t.s[0] < 0x80 {
			// The printable ASCII that follows needs no scanner: each
			// byte is a narrow cluster. The bytes are not held, because a
			// word made of them alone is written as one piece.
			n := asciiWord(w.sc.s[w.sc.pos:])
			word.width += n
			w.sc.pos += n

			if n > 0 {
				word.held = -1
			}
		} else {
			word.ascii = false
		}

		if word.held >= 0 && word.held < len(w.held) {
			w.held[word.held] = t
			word.held++
		} else {
			word.held = -1
		}

		w.advance()
	}

	word.end = w.offset()

	return word
}

// asciiWord returns the length of the printable ASCII at the start of s that
// is neither a space nor the last byte before a byte at 0x80 or above, which
// may be a combining mark that belongs to it.
func asciiWord(s string) int {
	n := 0
	for n < len(s) && s[n] > ' ' && s[n] < 0x7f {
		n++
	}

	if n > 0 && n < len(s) && s[n] >= 0x80 {
		n--
	}

	return n
}

// place writes a word and the space run before it, on a new line when the
// word does not fit the current one.
func (w *wrapper) place(space, word span) {
	sw := space.width
	if w.collapse {
		sw = min(sw, 1)
		if w.col == 0 {
			sw = 0
		}
	}

	switch ww := word.width; {
	case w.col+sw+ww <= w.width:
	case w.col == 0:
		// The spaces are the indentation of the line. A word that fits a
		// line of its own goes there without them; a longer word keeps them
		// as long as one column is left for it.
		if ww <= w.width || sw >= w.width {
			sw = 0
		}

	case ww > w.width && w.col+sw < w.width:
		// A word too long for any line starts on this one.
	default:
		// Escape sequences in the dropped spaces apply to what follows, so
		// they go to the new line.
		w.newline()

		sw = 0
	}

	w.spaces(space, sw)
	w.emit(word)
}

// trailing handles the space run at the end of a line.
func (w *wrapper) trailing(space span) {
	n := 0
	if !w.collapse {
		n = min(space.width, w.width-w.col)
	}

	w.spaces(space, n)
}

// spaces writes the first n spaces and every escape sequence of a run.
func (w *wrapper) spaces(space span, n int) {
	if space.ascii {
		for range n {
			w.lw.text(" ")
		}

		w.col += n

		return
	}

	sc := scanner{s: w.sc.s, pos: space.start, opts: w.sc.opts}
	for sc.pos < space.end {
		t, _ := sc.next()

		switch {
		case t.esc:
			w.lw.escape(t.s)
		case n > 0:
			w.lw.text(t.s)
			w.col++
			n--
		}
	}
}

// emit writes a word, breaking it between clusters where it reaches width.
func (w *wrapper) emit(word span) {
	if word.ascii && w.col+word.width <= w.width {
		w.lw.run(w.sc.s[word.start:word.end])
		w.col += word.width

		return
	}

	for _, t := range w.held[:max(word.held, 0)] {
		w.token(t)
	}

	if word.held >= 0 {
		return
	}

	// The word is too long to be held, so it is scanned once more.
	sc := scanner{s: w.sc.s, pos: word.start, opts: w.sc.opts}
	for sc.pos < word.end {
		t, _ := sc.next()
		w.token(t)
	}
}

// token writes one token of a word, on a new line when it does not fit.
func (w *wrapper) token(t token) {
	if t.esc {
		w.lw.escape(t.s)

		return
	}

	if t.width > 0 && w.col > 0 && w.col+t.width > w.width {
		w.newline()
	}

	w.lw.text(t.s)
	w.col += t.width
}

func (w *wrapper) newline() {
	w.lw.endLine()
	w.b.WriteByte('\n')
	w.col = 0
}
