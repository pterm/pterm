package layout

import (
	"strings"
	"unicode/utf8"

	"github.com/clipperhouse/displaywidth"
)

// Ruler measures and arranges text. All width questions go through a Ruler,
// so one setting decides how wide every character is.
//
// The zero value counts East Asian ambiguous characters as one column, which
// matches most terminals.
type Ruler struct {
	// EastAsian counts East Asian ambiguous characters, such as box drawing
	// characters, block elements and some accented Latin letters, as two
	// columns. Terminals in CJK locales often render them that way.
	EastAsian bool
}

func (r Ruler) options() displaywidth.Options {
	return displaywidth.Options{EastAsianWidth: r.EastAsian}
}

// Width returns the number of columns the widest line of s occupies.
// Escape sequences and control characters take no columns.
func (r Ruler) Width(s string) int {
	widest := 0
	for line := range strings.SplitSeq(s, "\n") {
		widest = max(widest, r.lineWidth(line))
	}

	return widest
}

// lineWidth returns the width of one line. It measures the same clusters as
// scanner, so it agrees with the sum of the token widths.
func (r Ruler) lineWidth(line string) int {
	opts := r.options()
	w := 0

	for line != "" {
		switch {
		case line[0] == esc:
			line = line[escapeLen(line):]
		case invalidAt(line):
			w++
			line = line[1:]
		default:
			n := runLen(line)
			w += textWidth(opts, line[:n])
			line = line[n:]
		}
	}

	return w
}

// textWidth returns the width of s, which is valid UTF-8 without escape
// sequences.
func textWidth(opts displaywidth.Options, s string) int {
	w := 0

	for s != "" {
		n := asciiRun(s)
		w += n
		s = s[n:]

		// The segmenter takes the clusters up to the next printable ASCII.
		rest := len(s)
		g := opts.StringGraphemes(s)

		for g.Next() {
			w += clusterWidth(opts, g.Value(), g.Width())
			s = s[len(g.Value()):]

			if s != "" && s[0] >= 0x20 && s[0] < 0x7f {
				break
			}
		}

		if n == 0 && len(s) == rest {
			// The segmenter always makes progress on non-empty input;
			// this guard keeps a broken segmenter from looping forever.
			s = s[1:]
		}
	}

	return w
}

// asciiRun returns the length of the printable ASCII at the start of s in
// which every byte is a grapheme cluster of its own. The last byte of a run
// does not count when a byte at 0x80 or above follows, which may start a
// combining mark that belongs to it.
func asciiRun(s string) int {
	n := 0
	for n < len(s) && s[n] >= 0x20 && s[n] < 0x7f {
		n++
	}

	if n > 0 && n < len(s) && s[n] >= 0x80 {
		n--
	}

	return n
}

// printableASCII reports whether s starts with a printable ASCII byte that
// is a grapheme cluster of its own, as asciiRun counts them.
func printableASCII(s string) bool {
	return s[0] >= 0x20 && s[0] < 0x7f && (len(s) == 1 || s[1] < 0x80)
}

// clusterWidth returns the width of the grapheme cluster g, for which
// displaywidth reports width.
//
// displaywidth takes the width of a cluster from its first code point. In a
// cluster that starts with a prepended concatenation mark of no width, such
// as U+0600 ARABIC NUMBER SIGN, that hides the characters the mark belongs
// to. Such a cluster is as wide as it is without the mark.
func clusterWidth(opts displaywidth.Options, g string, width int) int {
	for width == 0 {
		_, n := utf8.DecodeRuneInString(g)
		if n >= len(g) || !prepends(g[:n]) {
			break
		}

		g = g[n:]
		width = opts.String(g)
	}

	return width
}

// Rows returns the number of terminal rows s occupies when printed at the
// start of a row in a terminal that is width columns wide and wraps long
// lines. A grapheme cluster that does not fit into the rest of a row moves
// to the next row whole, as terminals do with wide characters. Every line
// takes at least one row, and a line that fills a row exactly takes one row.
// A width below 1 counts one row per line.
func (r Ruler) Rows(s string, width int) int {
	rows := 0
	for line := range strings.SplitSeq(s, "\n") {
		rows += r.lineRows(line, width)
	}

	return rows
}

func (r Ruler) lineRows(line string, width int) int {
	if width < 1 || r.lineWidth(line) <= width {
		return 1
	}

	rows, col := 1, 0
	sc := r.scan(line)

	for t, ok := sc.next(); ok; t, ok = sc.next() {
		if t.width > 0 && col > 0 && col+t.width > width {
			rows++
			col = 0
		}

		col += t.width
	}

	return rows
}

// Strip returns s without escape sequences.
func Strip(s string) string {
	i := strings.IndexByte(s, esc)
	if i < 0 {
		return s
	}

	var b strings.Builder
	b.Grow(len(s))

	for i >= 0 {
		b.WriteString(s[:i])
		s = s[i+escapeLen(s[i:]):]
		i = strings.IndexByte(s, esc)
	}

	b.WriteString(s)

	return b.String()
}

// Sanitize makes untrusted text safe to lay out. It expands tabs to spaces up
// to the next multiple of tabWidth (8 when tabWidth is below 1), removes
// carriage returns and all other C0 and C1 controls except '\n', removes the
// bidirectional embedding, override and isolate controls (U+202A to U+202E
// and U+2066 to U+2069), which reorder the text around them, and replaces
// every byte that is not valid UTF-8 with U+FFFD. Of the escape sequences it
// keeps SGR and OSC 8 hyperlinks, and removes a hyperlink whose parameters or
// URI hold a control character or bytes that are not valid UTF-8. Use
// [Ruler.SanitizeLine] where the text must stay on one line.
func (r Ruler) Sanitize(s string, tabWidth int) string {
	if tabWidth < 1 {
		tabWidth = 8
	}

	var b strings.Builder
	b.Grow(len(s))

	first := true
	for line := range strings.SplitSeq(s, "\n") {
		if !first {
			b.WriteByte('\n')
		}

		first = false

		r.sanitizeLine(&b, line, tabWidth)
	}

	return b.String()
}

// SanitizeLine is like [Ruler.Sanitize], and also replaces every '\n' with
// a space.
func (r Ruler) SanitizeLine(s string, tabWidth int) string {
	return r.Sanitize(strings.ReplaceAll(s, "\n", " "), tabWidth)
}

func (r Ruler) sanitizeLine(b *strings.Builder, line string, tabWidth int) {
	col := 0
	sc := r.scan(line)

	for t, ok := sc.next(); ok; t, ok = sc.next() {
		switch {
		case t.esc:
			if safeStyle(t.s) {
				b.WriteString(t.s)
			}

		case t.s == "\t":
			n := tabWidth - col%tabWidth
			b.WriteString(strings.Repeat(" ", n))
			col += n

		case isControl(t.s), isBidiControl(t.s):
		case invalidAt(t.s):
			col += r.lineWidth(replacement)
			b.WriteString(replacement)
		default:
			b.WriteString(t.s)
			col += t.width
		}
	}
}

// Styles says what [ControlPictures] does with SGR sequences and OSC 8
// hyperlinks. The zero value is KeepStyles.
type Styles int

const (
	// KeepStyles leaves SGR sequences and OSC 8 hyperlinks in place, so
	// styled text keeps its styles. It applies to the sequences that
	// [Ruler.Sanitize] keeps: complete ones, and hyperlinks without control
	// characters.
	KeepStyles Styles = iota
	// PictureStyles shows SGR sequences and OSC 8 hyperlinks as text, like
	// every other escape sequence. Use it for text that is no markup, such
	// as the input a user types.
	PictureStyles
)

// ControlPictures makes the control characters of s visible. It replaces
// every C0 control except '\n', and DEL, by its control picture from the
// Unicode block at U+2400: ESC becomes ␛, a tab ␉, a carriage return ␍ and
// DEL ␡. A prompt echoes input this way, so that a pasted escape sequence
// shows up as "␛[2J" and does nothing.
//
// Every picture is one column wide. Line breaks stay, and styles says whether
// SGR sequences and OSC 8 hyperlinks stay as well. C1 controls and bytes that
// are not valid UTF-8 have no pictures and are left alone; [Ruler.Sanitize]
// removes them, and keeps what ControlPictures has written.
func ControlPictures(s string, styles Styles) string {
	if !hasControl(s) {
		return s
	}

	var b strings.Builder
	b.Grow(len(s) + len(s)/4)

	for i := 0; i < len(s); i++ {
		c := s[i]

		if c == esc && styles == KeepStyles {
			if n := escapeLen(s[i:]); safeStyle(s[i : i+n]) {
				b.WriteString(s[i : i+n])
				i += n - 1

				continue
			}
		}

		switch {
		case c == 0x7f:
			b.WriteRune(0x2421)
		case c < 0x20 && c != '\n':
			b.WriteRune(0x2400 + rune(c))
		default:
			b.WriteByte(c)
		}
	}

	return b.String()
}

// hasControl reports whether s holds a C0 control other than '\n', or DEL.
func hasControl(s string) bool {
	for i := range len(s) {
		if c := s[i]; (c < 0x20 && c != '\n') || c == 0x7f {
			return true
		}
	}

	return false
}

// replacement is U+FFFD, which Sanitize writes for each invalid byte.
const replacement = "\uFFFD"

// isControl reports whether the grapheme cluster g starts with a C0 or C1
// control or DEL. Controls form clusters of their own.
func isControl(g string) bool {
	c, _ := utf8.DecodeRuneInString(g)

	return controlRune(c)
}

// isBidiControl reports whether the grapheme cluster g starts with a
// bidirectional embedding, override or isolate control. Like other format
// controls, they form clusters of their own.
func isBidiControl(g string) bool {
	c, _ := utf8.DecodeRuneInString(g)

	return (c >= 0x202a && c <= 0x202e) || (c >= 0x2066 && c <= 0x2069)
}

// controlRune reports whether c is a C0 or C1 control or DEL.
func controlRune(c rune) bool {
	return c < 0x20 || (c >= 0x7f && c < 0xa0)
}

// safeStyle reports whether seq is a sequence that sanitized text keeps: an
// SGR sequence, or an OSC 8 hyperlink that is valid UTF-8 and holds no
// control character. A terminal that reads C1 controls ends the hyperlink at
// U+009C and prints the rest of its URI as text.
func safeStyle(seq string) bool {
	if _, ok := sgrParams(seq); ok {
		return true
	}

	if _, ok := hyperlinkURI(seq); !ok {
		return false
	}

	body := strings.TrimSuffix(strings.TrimSuffix(seq[2:], "\a"), "\x1b\\")
	if !utf8.ValidString(body) {
		return false
	}

	for _, c := range body {
		if controlRune(c) {
			return false
		}
	}

	return true
}
