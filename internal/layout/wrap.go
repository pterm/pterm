package layout

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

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

// Wrap breaks every line of s into lines of at most width columns. Line
// breaks in s are kept. A line may break:
//
//   - at spaces, of which only U+0020 counts;
//   - before and after every cluster that is two columns wide, such as CJK
//     ideographs and emoji, as UAX #14 allows;
//   - after hyphens and slashes inside a word ("state-of-the-art",
//     "/usr/local/bin"), where a letter or digit stands before them and a
//     letter after them, so the hyphen or slash ends its line. A word that
//     contains "://" is taken for a URL and has no such breaks.
//
// A word that is wider than width breaks between grapheme clusters and
// starts on the current line when part of it fits there.
//
// Every output line is self-contained: it re-opens the styles and hyperlink
// that are active where it starts and closes them at its end. A line is wider
// than width only when it holds a single grapheme cluster wider than width.
// A width below 1 returns s unchanged.
func (r Ruler) Wrap(s string, width int, sp Spaces) string {
	if width < 1 {
		return s
	}

	return r.wrap(s, sp, margin{width: width}, margin{width: width})
}

// WrapPrefix wraps s like [Ruler.Wrap] and starts every line with a prefix:
// the first line with first, all lines after it with rest, whether a line
// break in s or the wrapping started them. A list item takes its bullet as
// first and spaces of the same width as rest; a rail takes the same prefix
// twice.
//
// The prefixes count against width, so a line and its prefix together are at
// most width columns wide. The text keeps at least one column, even behind a
// prefix that leaves none. A prefix may be styled. It is closed before the
// text starts, and the styles of the text do not reach the prefix of the next
// line. A line without text gets its prefix without the trailing spaces.
//
// A width below 1 means the width is unknown: the lines of s are prefixed
// but not wrapped.
func (r Ruler) WrapPrefix(s string, width int, sp Spaces, first, rest string) string {
	return r.wrap(s, sp, r.margin(first, width), r.margin(rest, width))
}

// margin is the start of a wrapped line and the room it leaves.
type margin struct {
	prefix string // written before the text of a line
	tail   string // the last cluster of prefix, "" if an escape sequence follows it
	blank  string // written on a line without text: prefix without its trailing spaces
	width  int    // the columns left for the text
	styled bool   // the prefix came with escape sequences
}

// margin returns the margin that prefix makes on a line of width columns.
func (r Ruler) margin(prefix string, width int) margin {
	styled := hasEscape(prefix)
	prefix = r.normalize(strings.ReplaceAll(prefix, "\n", " "), styled)
	m := margin{prefix: prefix, blank: TrimRight(prefix), width: math.MaxInt, styled: styled}

	if width > 0 {
		m.width = max(width-r.lineWidth(prefix), 1)
	}

	if last := r.lastToken(prefix); !last.esc {
		m.tail = last.s
	}

	return m
}

// wrap wraps s into lines that start as first and rest say.
func (r Ruler) wrap(s string, sp Spaces, first, rest margin) string {
	w := wrapper{margin: first, rest: rest, collapse: sp == CollapseSpaces}
	w.lw.b = &w.b
	w.lw.guard = hasEscape(s) || first.styled || rest.styled
	w.lw.prefix, w.lw.tail = first.prefix, first.tail
	w.b.Grow(len(s) + len(s)/min(first.width, rest.width))

	start := true
	for line := range strings.SplitSeq(s, "\n") {
		if !start {
			w.newline()
		}

		start = false

		w.line(r.scan(line))
	}

	w.endLine()

	return w.b.String()
}

// wrapper holds the state of one Wrap call. It reads a line word by word and
// keeps no more of it than the tokens of one short word.
type wrapper struct {
	margin          // of the line that is being written
	rest     margin // of the lines after it
	collapse bool
	b        strings.Builder
	lw       lineWriter
	col      int

	sc   scanner // the line that is being wrapped
	tok  token   // the next token of the line
	more bool    // tok is valid: the line has not ended

	wordStart  int  // where the text between two spaces starts that is being read
	urlChecked bool // isURL is known for that text
	isURL      bool // that text contains "://"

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
// words; escape sequences belong to the run or word they appear in.
func (w *wrapper) line(sc scanner) {
	w.sc = sc
	w.advance()

	for first := true; ; first = false {
		space := w.spaceRun()
		if !w.more {
			w.trailing(space)

			return
		}

		if first || space.width > 0 {
			w.wordStart, w.urlChecked = w.offset(), false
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
// start with a space or an escape sequence. A word is what a line keeps
// together: the clusters up to the next space or break opportunity, with the
// escape sequences among and after them. The text between two spaces is
// several words when it has break opportunities.
//
// A wide cluster is a word of its own, so CJK text and emoji can break on
// either side of them, as UAX #14 allows for ideographs. Hyphens and slashes
// after it stay with it, so they do not start a line.
func (w *wrapper) word() span {
	word := span{start: w.offset(), ascii: true}
	wide := w.tok.width > 1

	var (
		before rune // the cluster before the hyphens and slashes read last
		last   rune // the cluster read last
	)

	for first := true; w.more && w.tok.s != " "; first = false {
		t := w.tok
		c, _ := utf8.DecodeRuneInString(t.s)

		switch {
		case first || t.esc:
		case wide && !breaksAfter(c), !wide && t.width > 1:
			word.end = w.offset()

			return word

		case breaksAfter(last) && !breaksAfter(c) && alphanumeric(before) && unicode.IsLetter(c) && !w.inURL():
			word.end = w.offset()

			return word
		}

		word.width += t.width

		if !t.esc {
			if breaksAfter(c) && !breaksAfter(last) {
				before = last
			}

			last = c
		}

		if !t.esc && len(t.s) == 1 && t.s[0] < 0x80 {
			// The printable ASCII that follows needs no scanner: each
			// byte is a narrow cluster. The bytes are not held, because a
			// word made of them alone is written as one piece. After a
			// hyphen or slash the next cluster decides about a break, so
			// it is read as a token.
			if n := asciiWord(w.sc.s[w.sc.pos:]); n > 0 && !breaksAfter(c) {
				word.width += n
				w.sc.pos += n
				word.held = -1
				last = rune(w.sc.s[w.sc.pos-1])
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

// breaksAfter reports whether a line may break after the cluster c inside a
// word: after a hyphen-minus and after a slash.
func breaksAfter(c rune) bool {
	return c == '-' || c == '/'
}

// alphanumeric reports whether c is a letter or a digit.
func alphanumeric(c rune) bool {
	return unicode.IsLetter(c) || unicode.IsDigit(c)
}

// inURL reports whether the text between two spaces that is being read
// contains "://". Breaking a URL after its slashes and hyphens would make it
// hard to read and to copy.
func (w *wrapper) inURL() bool {
	if w.urlChecked {
		return w.isURL
	}

	w.urlChecked, w.isURL = true, false
	seen := 0 // how many bytes of "://" the clusters read last have matched

	sc := scanner{s: w.sc.s, pos: w.wordStart, opts: w.sc.opts}
	for t, ok := sc.next(); ok && t.s != " " && !w.isURL; t, ok = sc.next() {
		switch {
		case t.esc:
		case t.s == ":":
			seen = 1
		case t.s == "/" && seen > 0:
			seen++
		default:
			seen = 0
		}

		w.isURL = seen == 3
	}

	return w.isURL
}

// asciiWord returns the length of the printable ASCII at the start of s that
// is no space, hyphen or slash, and not the last byte before a byte at 0x80
// or above, which may be a combining mark that belongs to it.
func asciiWord(s string) int {
	n := 0
	for n < len(s) && s[n] > ' ' && s[n] < 0x7f && s[n] != '-' && s[n] != '/' {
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

	case ww > w.rest.width && w.col+sw < w.width:
		// A word too long for the next line starts on this one.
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

// emit writes a word. A word that does not fit the rest of the line breaks
// between clusters where it reaches width.
func (w *wrapper) emit(word span) {
	if w.col+word.width > w.width {
		w.split(word)

		return
	}

	if word.ascii {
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

// split writes a word that does not fit the rest of the line and breaks it
// between clusters. A cluster moves to the next line together with the
// hyphens and slashes after it, so they do not start a line.
func (w *wrapper) split(word span) {
	sc := scanner{s: w.sc.s, pos: word.start, opts: w.sc.opts}
	for sc.pos < word.end {
		t, _ := sc.next()
		if t.esc {
			w.lw.escape(t.s)

			continue
		}

		need := t.width
		if c, _ := utf8.DecodeRuneInString(t.s); !breaksAfter(c) {
			need += trailing(sc, word.end)
		}

		if w.col > 0 && need > 0 && (w.col+t.width > w.width || (w.col+need > w.width && need <= w.width)) {
			w.newline()
		}

		w.lw.text(t.s)
		w.col += t.width
	}
}

// trailing returns the width of the hyphens and slashes that sc is at, up to
// end.
func trailing(sc scanner, end int) int {
	n := 0

	for sc.pos < end {
		t, _ := sc.next()
		if t.esc {
			continue
		}

		if c, _ := utf8.DecodeRuneInString(t.s); !breaksAfter(c) || len(t.s) > 1 {
			break
		}

		n += t.width
	}

	return n
}

// token writes one token of a word that fits the line.
func (w *wrapper) token(t token) {
	if t.esc {
		w.lw.escape(t.s)

		return
	}

	w.lw.text(t.s)
	w.col += t.width
}

// newline ends the line and starts the next one.
func (w *wrapper) newline() {
	w.endLine()
	w.b.WriteByte('\n')
	w.col = 0
}

// endLine ends the line. The lines after the first one share a margin.
func (w *wrapper) endLine() {
	if !w.lw.begun {
		w.b.WriteString(w.blank)
	}

	w.lw.endLine()
	w.margin = w.rest
	w.lw.prefix, w.lw.tail = w.rest.prefix, w.rest.tail
}
