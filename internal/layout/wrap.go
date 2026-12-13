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

	w := wrapper{r: r, width: width, collapse: sp == CollapseSpaces}
	w.toks = make([]token, 0, min(len(s), 1024))
	w.lw.b = &w.b
	w.b.Grow(len(s) + len(s)/width)

	first := true
	for line := range strings.SplitSeq(s, "\n") {
		if !first {
			w.newline()
		}

		first = false

		w.line(line)
	}

	w.lw.endLine()

	return w.b.String()
}

// wrapper holds the state of one Wrap call.
type wrapper struct {
	r        Ruler
	width    int
	collapse bool
	b        strings.Builder
	lw       lineWriter
	col      int
	toks     []token
}

// line wraps one line of the input. It splits the line into space runs and
// words; escape sequences belong to the run or word they appear in. Every
// wide grapheme cluster is a word of its own, so CJK text and emoji can break
// on either side of them, as UAX #14 allows for ideographs.
func (w *wrapper) line(line string) {
	w.toks = w.r.tokens(w.toks[:0], line)
	toks := w.toks

	for i := 0; i < len(toks); {
		j := i
		for j < len(toks) && (toks[j].esc || toks[j].s == " ") {
			j++
		}

		if j == len(toks) {
			w.trailing(toks[i:j])

			return
		}

		k := j + 1
		for wide := toks[j].width > 1; k < len(toks) && toks[k].s != " "; k++ {
			if !toks[k].esc && (wide || toks[k].width > 1) {
				break
			}
		}

		w.word(toks[i:j], toks[j:k])
		i = k
	}
}

// word places a word and the space run before it.
func (w *wrapper) word(space, word []token) {
	sw := countSpaces(space)
	if w.collapse {
		sw = min(sw, 1)
		if w.col == 0 {
			sw = 0
		}
	}

	ww := 0
	for _, t := range word {
		ww += t.width
	}

	switch {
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
func (w *wrapper) trailing(space []token) {
	n := 0
	if !w.collapse {
		n = min(countSpaces(space), w.width-w.col)
	}

	w.spaces(space, n)
}

// spaces writes the first n spaces and every escape sequence of a run.
func (w *wrapper) spaces(space []token, n int) {
	for _, t := range space {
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
func (w *wrapper) emit(word []token) {
	for _, t := range word {
		if t.esc {
			w.lw.escape(t.s)

			continue
		}

		if t.width > 0 && w.col > 0 && w.col+t.width > w.width {
			w.newline()
		}

		w.lw.text(t.s)
		w.col += t.width
	}
}

func (w *wrapper) newline() {
	w.lw.endLine()
	w.b.WriteByte('\n')
	w.col = 0
}

func countSpaces(run []token) int {
	n := 0

	for _, t := range run {
		if !t.esc {
			n++
		}
	}

	return n
}
