package layout

import (
	"strings"
	"unicode/utf8"

	"github.com/clipperhouse/displaywidth"
)

const esc = '\x1b'

// The sequences that close an open style and an open hyperlink.
const (
	sgrReset  = "\x1b[0m"
	linkClose = "\x1b]8;;\x1b\\"
)

// escapeLen returns the length of the escape sequence at the start of s,
// which must start with ESC. The result is at least 1, and a sequence never
// contains '\n'.
func escapeLen(s string) int {
	if len(s) < 2 {
		return len(s)
	}

	switch b := s[1]; {
	case b == '[':
		return csiLen(s)
	case b == ']' || b == 'P' || b == 'X' || b == '^' || b == '_':
		return stringSeqLen(s)
	case b >= 0x20 && b <= 0x2f:
		i := 2
		for i < len(s) && s[i] >= 0x20 && s[i] <= 0x2f {
			i++
		}

		if i < len(s) && s[i] >= 0x30 && s[i] <= 0x7e {
			return i + 1
		}

		return i

	case b >= 0x30 && b <= 0x7e:
		return 2
	default:
		return 1
	}
}

// csiLen returns the length of the CSI sequence at the start of s. A byte that
// cannot continue the sequence ends it early and is left to be read as text.
func csiLen(s string) int {
	i := 2
	for i < len(s) && s[i] >= 0x30 && s[i] <= 0x3f {
		i++
	}

	for i < len(s) && s[i] >= 0x20 && s[i] <= 0x2f {
		i++
	}

	if i < len(s) && s[i] >= 0x40 && s[i] <= 0x7e {
		return i + 1
	}

	return i
}

// stringSeqLen returns the length of the OSC, DCS, SOS, PM or APC string at
// the start of s, including its terminator. An ESC that does not start ST
// begins a new sequence, and the end of the line ends an unterminated string.
func stringSeqLen(s string) int {
	for i := 2; i < len(s); i++ {
		switch s[i] {
		case '\a':
			return i + 1
		case '\n':
			return i
		case esc:
			if i+1 < len(s) && s[i+1] == '\\' {
				return i + 2
			}

			return i
		}
	}

	return len(s)
}

// complete reports whether seq, as split off by escapeLen, has its final byte
// or terminator. An incomplete sequence would take the bytes written after it
// as its own, so output never contains one.
func complete(seq string) bool {
	if len(seq) < 2 {
		return false
	}

	last := seq[len(seq)-1]

	switch seq[1] {
	case '[':
		return len(seq) > 2 && last >= 0x40 && last <= 0x7e
	case ']', 'P', 'X', '^', '_':
		return last == '\a' || (len(seq) > 3 && strings.HasSuffix(seq, "\x1b\\"))
	default:
		return last >= 0x30 && last <= 0x7e
	}
}

// sgrParams returns the parameter bytes of seq if it is an SGR sequence.
func sgrParams(seq string) (string, bool) {
	if len(seq) < 3 || seq[1] != '[' || seq[len(seq)-1] != 'm' {
		return "", false
	}

	params := seq[2 : len(seq)-1]
	for i := range len(params) {
		if c := params[i]; (c < '0' || c > '9') && c != ';' && c != ':' {
			return "", false
		}
	}

	return params, true
}

// sgrEffect says how an SGR sequence changes the active style.
type sgrEffect int

const (
	sgrAdds     sgrEffect = iota // adds attributes to the active style
	sgrReplaces                  // resets, then sets attributes of its own
	sgrClears                    // ends with a reset
)

// effectOf reads the parameters of an SGR sequence. The numbers after 38, 48
// and 58 select a color, so a 0 among them is no reset.
func effectOf(params string) sgrEffect {
	var (
		skip       int
		extended   bool
		resetSeen  bool
		resetsLast bool
	)

	for {
		field, rest, more := strings.Cut(params, ";")

		switch {
		case skip > 0:
			skip--
			resetsLast = false
		case extended:
			extended = false
			resetsLast = false

			switch field {
			case "5":
				skip = 1
			case "2":
				skip = 3
			}

		case field == "38" || field == "48" || field == "58":
			extended = true
			resetsLast = false
		case strings.Trim(field, "0") == "":
			resetSeen = true
			resetsLast = true
		default:
			resetsLast = false
		}

		if !more {
			break
		}

		params = rest
	}

	switch {
	case resetsLast:
		return sgrClears
	case resetSeen:
		return sgrReplaces
	default:
		return sgrAdds
	}
}

// hyperlinkURI returns the URI of seq if it is a terminated OSC 8 sequence.
// An empty URI closes the open hyperlink.
func hyperlinkURI(seq string) (string, bool) {
	body, ok := strings.CutPrefix(seq, "\x1b]8;")
	if !ok {
		return "", false
	}

	switch {
	case strings.HasSuffix(body, "\a"):
		body = body[:len(body)-1]
	case strings.HasSuffix(body, "\x1b\\"):
		body = body[:len(body)-2]
	default:
		return "", false
	}

	_, uri, ok := strings.Cut(body, ";")

	return uri, ok
}

// style is the SGR and hyperlink state at some point of a text. It stores the
// sequences themselves, so replaying open restores the state exactly.
type style struct {
	sgr  string // SGR sequences since the last reset, in order
	link string // the OSC 8 sequence of the open hyperlink
}

// apply updates st with seq and reports whether seq is a sequence that st
// tracks. Other sequences leave st unchanged.
func (st *style) apply(seq string) bool {
	if params, ok := sgrParams(seq); ok {
		switch effectOf(params) {
		case sgrClears:
			st.sgr = ""
		case sgrReplaces:
			st.sgr = seq
		case sgrAdds:
			st.sgr += seq
		}

		return true
	}

	if uri, ok := hyperlinkURI(seq); ok {
		st.link = ""
		if uri != "" {
			st.link = seq
		}

		return true
	}

	return false
}

// open returns the sequences that restore st.
func (st style) open() string {
	return st.link + st.sgr
}

// close returns the sequences that end st.
func (st style) close() string {
	var s string
	if st.sgr != "" {
		s = sgrReset
	}

	if st.link != "" {
		s += linkClose
	}

	return s
}

// token is a grapheme cluster or an escape sequence.
type token struct {
	s     string
	width int
	esc   bool
}

// scanner splits one line into tokens.
type scanner struct {
	s    string
	pos  int
	end  int // end of the text run that pos is in
	opts displaywidth.Options
}

func (r Ruler) scan(line string) scanner {
	return scanner{s: line, opts: r.options()}
}

func (sc *scanner) next() (token, bool) {
	s := sc.s[sc.pos:]
	if s == "" {
		return token{}, false
	}

	if s[0] == esc {
		n := escapeLen(s)
		sc.pos += n

		return token{s: s[:n], esc: true}, true
	}

	// Two printable ASCII bytes never join into one cluster, so the common
	// case skips the segmenter. A byte at 0x80 or above may be a combining
	// mark that belongs to the ASCII byte before it.
	if c := s[0]; c >= 0x20 && c < 0x7f && (len(s) == 1 || s[1] < 0x80) {
		sc.pos++

		return token{s: s[:1], width: 1}, true
	}

	if invalidAt(s) {
		sc.pos++

		return token{s: s[:1], width: 1}, true
	}

	if sc.pos >= sc.end {
		sc.end = sc.pos + runLen(s)
	}

	g := sc.opts.StringGraphemes(sc.s[sc.pos:sc.end])
	if !g.Next() || g.Value() == "" {
		// The segmenter always makes progress on non-empty input; this
		// guard keeps a broken segmenter from looping forever.
		sc.pos++

		return token{s: s[:1]}, true
	}

	sc.pos += len(g.Value())

	return token{s: g.Value(), width: g.Width()}, true
}

// invalidAt reports whether s starts with a byte that is not valid UTF-8.
// Such a byte is a cluster of its own, one column wide, as terminals print
// U+FFFD for it. The segmenter is never shown invalid bytes, because it
// groups them differently at the end of its input than in the middle.
func invalidAt(s string) bool {
	c, n := utf8.DecodeRuneInString(s)

	return c == utf8.RuneError && n == 1
}

// runLen returns the length of the text at the start of s that the
// segmenter can take: up to the next ESC or invalid byte.
func runLen(s string) int {
	if i := strings.IndexByte(s, esc); i >= 0 {
		s = s[:i]
	}

	if utf8.ValidString(s) {
		return len(s)
	}

	for i := 0; i < len(s); {
		if invalidAt(s[i:]) {
			return i
		}

		_, n := utf8.DecodeRuneInString(s[i:])
		i += n
	}

	return len(s)
}

// tokens appends the tokens of line to dst.
func (r Ruler) tokens(dst []token, line string) []token {
	sc := r.scan(line)
	for t, ok := sc.next(); ok; t, ok = sc.next() {
		dst = append(dst, t)
	}

	return dst
}

// lineWriter writes lines that are self-contained: a line opens the styles
// it inherits right before its first grapheme and closes what is still open
// at its end.
//
// In this package an escape sequence separates the clusters on either side
// of it. Where the writer leaves a sequence out, or where callers put other
// text next to a line, two clusters can meet that never met in the input and
// join into one of a different width, such as a lone variation selector that
// makes the character before it wide. The writer then puts a reset between
// them, which changes no style but keeps them apart.
type lineWriter struct {
	b       *strings.Builder
	st      style
	started bool
	last    string // the cluster written last, "" after an escape sequence
	gap     bool   // an escape sequence after last was left out
}

// escape writes seq. Tracked sequences that come before the first grapheme
// only update the state, which text then opens in one go. Incomplete
// sequences are dropped.
func (w *lineWriter) escape(seq string) {
	if (w.st.apply(seq) && !w.started) || !complete(seq) {
		w.gap = w.started

		return
	}

	w.b.WriteString(seq)
	w.last = ""
}

// text writes a grapheme cluster.
func (w *lineWriter) text(s string) {
	switch {
	case !w.started:
		open := w.st.open()
		if open == "" && joinsPrevious(s) {
			open = sgrReset
		}

		w.b.WriteString(open)
		w.started = true

	case w.gap && w.last != "" && (joinsPrevious(s) || joinsNext(w.last)):
		w.b.WriteString(sgrReset + w.st.open())
	}

	w.b.WriteString(s)
	w.last = s
	w.gap = false
}

// endLine closes the open styles. The state carries over to the next line.
func (w *lineWriter) endLine() {
	if !w.started {
		return
	}

	end := w.st.close()
	if end == "" && joinsNext(w.last) {
		end = sgrReset
	}

	w.b.WriteString(end)
	w.started = false
	w.last = ""
	w.gap = false
}

// joinsPrevious reports whether the grapheme cluster g would become part of
// a cluster written right before it, as a combining mark, a joiner or a
// variation selector does. A stray UTF-8 continuation byte would complete
// an incomplete sequence before it.
func joinsPrevious(g string) bool {
	if g == "" || g[0] < utf8.RuneSelf {
		return false
	}

	if g[0] < 0xc0 {
		return true
	}

	it := displaywidth.StringGraphemes("0" + g)
	it.Next()

	return len(it.Value()) > 1
}

// joinsNext reports whether the grapheme cluster g would take a cluster
// written right after it, as prepended concatenation marks like U+0600 do.
// A stray UTF-8 lead byte would take the continuation bytes after it.
func joinsNext(g string) bool {
	if g == "" || g[len(g)-1] < utf8.RuneSelf {
		return false
	}

	if len(g) == 1 && g[0] >= 0xc0 {
		return true
	}

	it := displaywidth.StringGraphemes(g + "0")
	it.Next()

	return len(it.Value()) > len(g)
}
