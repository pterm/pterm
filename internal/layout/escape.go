package layout

import (
	"strings"
	"unicode/utf8"

	"github.com/clipperhouse/displaywidth"
)

const esc = '\x1b'

// hasEscape reports whether any of parts contains an escape sequence. Text
// without one is plain, and the functions of this package keep it plain:
// they write no join guard into it.
func hasEscape(parts ...string) bool {
	for _, p := range parts {
		if strings.IndexByte(p, esc) >= 0 {
			return true
		}
	}

	return false
}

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

// slot is one independent part of the SGR state: an attribute or a color that
// a later parameter sets again or turns off without touching the others.
type slot uint8

const (
	slotForeground slot = iota
	slotBackground
	slotUnderlineColor
	slotBold
	slotFaint
	slotItalic
	slotFraktur
	slotUnderline
	slotBlink
	slotRapidBlink
	slotReverse
	slotConceal
	slotStrike
	slotFont
	slotProportional
	slotFrame
	slotOverline
	slotIdeogram
	slotScript
	// slotOther is the first of otherSlots slots that hold parameters this
	// package cannot assign. Only a full reset turns those off.
	slotOther
)

const (
	otherSlots = 4
	numSlots   = int(slotOther) + otherSlots
)

// setter returns the slot that the SGR parameter code sets.
func setter(code int) (slot, bool) {
	switch {
	case code == 1:
		return slotBold, true
	case code == 2:
		return slotFaint, true
	case code == 3:
		return slotItalic, true
	case code == 4, code == 21:
		return slotUnderline, true
	case code == 5:
		return slotBlink, true
	case code == 6:
		return slotRapidBlink, true
	case code == 7:
		return slotReverse, true
	case code == 8:
		return slotConceal, true
	case code == 9:
		return slotStrike, true
	case code >= 11 && code <= 19:
		return slotFont, true
	case code == 20:
		return slotFraktur, true
	case code == 26:
		return slotProportional, true
	case code >= 30 && code <= 37, code >= 90 && code <= 97:
		return slotForeground, true
	case code >= 40 && code <= 47, code >= 100 && code <= 107:
		return slotBackground, true
	case code == 51, code == 52:
		return slotFrame, true
	case code == 53:
		return slotOverline, true
	case code >= 60 && code <= 64:
		return slotIdeogram, true
	case code == 73, code == 74:
		return slotScript, true
	}

	return 0, false
}

// closer returns the two slots that the SGR parameter code turns off. They
// are the same slot when code turns off only one.
func closer(code int) (a, b slot, ok bool) {
	switch code {
	case 10:
		return slotFont, slotFont, true
	case 22:
		return slotBold, slotFaint, true
	case 23:
		return slotItalic, slotFraktur, true
	case 24:
		return slotUnderline, slotUnderline, true
	case 25:
		return slotBlink, slotRapidBlink, true
	case 27:
		return slotReverse, slotReverse, true
	case 28:
		return slotConceal, slotConceal, true
	case 29:
		return slotStrike, slotStrike, true
	case 39:
		return slotForeground, slotForeground, true
	case 49:
		return slotBackground, slotBackground, true
	case 50:
		return slotProportional, slotProportional, true
	case 54:
		return slotFrame, slotFrame, true
	case 55:
		return slotOverline, slotOverline, true
	case 59:
		return slotUnderlineColor, slotUnderlineColor, true
	case 65:
		return slotIdeogram, slotIdeogram, true
	case 75:
		return slotScript, slotScript, true
	}

	return 0, 0, false
}

// extended returns the slot of an SGR parameter that takes a color as
// arguments: 38, 48 and 58.
func extended(code int) (slot, bool) {
	switch code {
	case 38:
		return slotForeground, true
	case 48:
		return slotBackground, true
	case 58:
		return slotUnderlineColor, true
	}

	return 0, false
}

// sgrCode splits one SGR parameter into its number and the sub-parameters
// that follow the number after a colon. An empty number is 0, and a number
// too long to be a known parameter is -1.
func sgrCode(field string) (code int, sub string, hasSub bool) {
	head, sub, hasSub := strings.Cut(field, ":")

	head = strings.TrimLeft(head, "0")
	if len(head) > 3 {
		return -1, sub, hasSub
	}

	for i := range len(head) {
		code = code*10 + int(head[i]-'0')
	}

	return code, sub, hasSub
}

// colorArgs returns the length of the parameters at the start of rest that
// make a color after 38, 48 or 58: "5;n" or "2;r;g;b". It reports false when
// the selector is another one or arguments are missing.
func colorArgs(rest string) (int, bool) {
	selector, rest, more := strings.Cut(rest, ";")

	var args int

	switch code, _, hasSub := sgrCode(selector); {
	case hasSub:
		return 0, false
	case code == 5:
		args = 1
	case code == 2:
		args = 3
	default:
		return 0, false
	}

	n := len(selector)

	for range args {
		if !more {
			return 0, false
		}

		var arg string

		arg, rest, more = strings.Cut(rest, ";")
		if strings.IndexByte(arg, ':') >= 0 {
			return 0, false
		}

		n += 1 + len(arg)
	}

	return n, true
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

// seqKind says what an escape sequence does to a [style].
type seqKind int

const (
	seqOther     seqKind = iota // not tracked
	seqSGR                      // changes SGR attributes
	seqSGRReset                 // an SGR sequence that ends with a full reset
	seqLinkOpen                 // opens a hyperlink
	seqLinkClose                // closes the open hyperlink
)

// style is the SGR and hyperlink state at some point of a text. It keeps the
// parameters that set each slot as they were written, so writing them again
// restores the state for every terminal that understood the input. Its size
// does not depend on how many sequences it has seen.
type style struct {
	params [numSlots]string // the parameters that set each slot, "" when off
	order  [numSlots]slot   // the slots that are set, oldest first
	n      int              // how many entries of order are in use
	link   string           // the OSC 8 sequence of the open hyperlink
}

// plain reports whether st has no attribute set and no hyperlink open.
func (st *style) plain() bool {
	return st.n == 0 && st.link == ""
}

// paintsSpaces reports whether a space written in st shows on the screen,
// as a colored or lined cell.
func (st *style) paintsSpaces() bool {
	for _, s := range [...]slot{slotBackground, slotReverse, slotUnderline, slotOverline, slotStrike} {
		if st.params[s] != "" {
			return true
		}
	}

	return false
}

// apply updates st with seq and reports what seq did. Sequences other than
// SGR and OSC 8 leave st unchanged.
func (st *style) apply(seq string) seqKind {
	if params, ok := sgrParams(seq); ok {
		if st.applySGR(params) {
			return seqSGRReset
		}

		return seqSGR
	}

	uri, ok := hyperlinkURI(seq)
	if !ok {
		return seqOther
	}

	if uri == "" {
		st.link = ""

		return seqLinkClose
	}

	st.link = seq

	return seqLinkOpen
}

// applySGR updates st with the parameters of one SGR sequence. It reports
// whether the last parameter is a full reset, which leaves every attribute
// off.
func (st *style) applySGR(params string) bool {
	cleared := false

	for more := true; more; {
		rest := params

		var field string

		field, params, more = strings.Cut(params, ";")
		code, sub, hasSub := sgrCode(field)
		cleared = code == 0 && !hasSub

		if cleared {
			*st = style{link: st.link}

			continue
		}

		if s, ok := extended(code); ok && !hasSub {
			// The numbers after 38, 48 and 58 select a color, so they are
			// not parameters of their own: a 0 among them is no reset.
			n, complete := colorArgs(params)
			if !complete || !more {
				// Terminals disagree on what a color without its
				// arguments means, and on how they read the parameters
				// after it. Keeping all of them as written reproduces
				// either reading.
				st.setOther(rest)

				return false
			}

			st.set(s, rest[:len(field)+1+n])
			params, more = strings.CutPrefix(params[n:], ";")

			continue
		}

		st.applyParam(code, field, sub, hasSub)
	}

	return cleared
}

// applyParam updates st with one SGR parameter that takes no arguments.
// field is the parameter as written, sub-parameters included.
func (st *style) applyParam(code int, field, sub string, hasSub bool) {
	if s, ok := extended(code); ok {
		// The colon form carries the color in its sub-parameters.
		st.set(s, field)

		return
	}

	if code == 4 && hasSub && sub != "" && strings.Trim(sub, "0") == "" {
		// 4:0 is the colon form of "underline off".
		st.unset(slotUnderline)

		return
	}

	if s, ok := setter(code); ok {
		st.set(s, field)

		return
	}

	if a, b, ok := closer(code); ok && !hasSub {
		st.unset(a)
		st.unset(b)

		return
	}

	st.setOther(field)
}

// set stores params as what sets slot s and makes s the newest slot.
func (st *style) set(s slot, params string) {
	if st.n > 0 && st.order[st.n-1] == s {
		st.params[s] = params

		return
	}

	st.unset(s)
	st.params[s] = params
	st.order[st.n] = s
	st.n++
}

// unset turns slot s off.
func (st *style) unset(s slot) {
	if st.params[s] == "" {
		return
	}

	st.params[s] = ""

	for i, o := range st.order[:st.n] {
		if o == s {
			copy(st.order[i:], st.order[i+1:st.n])

			break
		}
	}

	st.n--
	st.order[st.n] = 0
}

// setOther keeps params, which no slot covers, as written. Parameters that
// are already kept move to the newest place, and the oldest ones make room
// when all slots for them are taken.
func (st *style) setOther(params string) {
	// The slot to reuse when none is free: the oldest one in use.
	target := slotOther

	for _, o := range st.order[:st.n] {
		if o >= slotOther {
			target = o

			break
		}
	}

	for s := slotOther; int(s) < numSlots; s++ {
		if st.params[s] == params {
			target = s

			break
		}

		if st.params[s] == "" {
			target = s
		}
	}

	st.set(target, params)
}

// writeSGR writes the sequences that restore the SGR state of st: one per
// slot, in the order the input set them. A sequence per slot keeps
// parameters apart that a terminal could read as arguments of the ones
// before them.
func (st *style) writeSGR(b *strings.Builder) {
	for _, s := range st.order[:st.n] {
		b.WriteString("\x1b[")
		b.WriteString(st.params[s])
		b.WriteByte('m')
	}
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

	if printableASCII(s) {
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

	return token{s: g.Value(), width: clusterWidth(sc.opts, g.Value(), g.Width())}, true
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

// lineWriter writes lines that are self-contained: a line opens the styles
// it inherits right before its first grapheme and closes what is still open
// at its end. A hyperlink opens right before the first grapheme inside it,
// so no line holds a hyperlink without text.
//
// In this package an escape sequence separates the clusters on either side
// of it. Where the writer leaves a sequence out, or where callers put other
// text next to a line, two clusters can meet that never met in the input and
// join into one of a different width: a lone variation selector makes the
// character before it wide, and two regional indicators make one flag. The
// writer then puts a reset between them, which changes no style but keeps
// them apart. It does so only with guard set: text that came in plain goes
// out plain, and a caller that puts two plain lines side by side gets the
// clusters joined as they would be in the input.
type lineWriter struct {
	b       *strings.Builder
	guard   bool // write a reset between clusters that would join
	st      style
	prefix  string // text that starts every line, before anything else
	tail    string // the last cluster of prefix, "" if an escape sequence follows it
	begun   bool   // the line has its prefix
	started bool   // the line has its first grapheme and with it the open styles
	styled  bool   // the line has written SGR parameters since its last full reset
	linked  bool   // the line has an open hyperlink
	pending bool   // st.link opened after the last grapheme and is not written yet
	last    string // the cluster written last, "" after an escape sequence
	gap     bool   // an escape sequence after last was left out
}

// escape writes seq. Tracked sequences that come before the first grapheme
// only update the state, which text then opens in one go. Incomplete
// sequences are dropped.
func (w *lineWriter) escape(seq string) {
	kind := w.st.apply(seq)
	if (kind != seqOther && !w.started) || !complete(seq) {
		w.gap = w.started

		return
	}

	switch kind {
	case seqSGR:
		w.styled = true
	case seqSGRReset:
		w.styled = false
	case seqLinkOpen:
		w.pending = true
		w.gap = true

		return

	case seqLinkClose:
		w.pending = false

		if !w.linked {
			w.gap = true

			return
		}

		w.linked = false
	}

	w.begin()
	w.b.WriteString(seq)
	w.last = ""
}

// begin writes the prefix if the line does not have it yet.
func (w *lineWriter) begin() {
	if !w.begun {
		w.b.WriteString(w.prefix)
		w.begun = true
	}
}

// text writes a grapheme cluster.
func (w *lineWriter) text(s string) {
	switch {
	case !w.started:
		w.begin()

		if w.guard && w.st.plain() && (joinsPrevious(s) || joins(w.tail, s)) {
			w.b.WriteString(sgrReset)
		}

		w.open()
		w.started = true

	case w.pending:
		w.b.WriteString(w.st.link)
		w.linked = true
		w.pending = false

	case w.gap && joins(w.last, s):
		// The hyperlink stays open across a reset, so only the SGR state
		// is written again.
		w.b.WriteString(sgrReset)
		w.st.writeSGR(w.b)
	}

	w.b.WriteString(s)
	w.last = s
	w.gap = false
}

// run writes ASCII bytes, each of which is a grapheme cluster.
func (w *lineWriter) run(s string) {
	w.text(s[:1])
	w.b.WriteString(s[1:])
	w.last = s[len(s)-1:]
}

// open writes what restores the state.
func (w *lineWriter) open() {
	w.b.WriteString(w.st.link)
	w.st.writeSGR(w.b)
	w.linked = w.st.link != ""
	w.styled = w.st.n > 0
}

// endLine closes the open styles. The state carries over to the next line.
//
// A line that has written any SGR parameter since its last full reset ends
// with a reset, even when the parameters that followed turned every
// attribute off again. A terminal that does not know one of those closing
// parameters then still ends the line in its default style.
func (w *lineWriter) endLine() {
	w.begun = false

	if !w.started {
		return
	}

	switch {
	case w.styled:
		w.b.WriteString(sgrReset)
	case w.guard && !w.linked && joinsNext(w.last):
		w.b.WriteString(sgrReset)
	}

	if w.linked {
		w.b.WriteString(linkClose)
	}

	w.started = false
	w.styled = false
	w.linked = false
	w.pending = false
	w.last = ""
	w.gap = false
}

// joins reports whether the grapheme clusters a and b stop being two
// clusters of their own when b is written right after a.
func joins(a, b string) bool {
	if a == "" || b == "" || (a[len(a)-1] < utf8.RuneSelf && b[0] < utf8.RuneSelf) {
		return false
	}

	// A stray UTF-8 continuation byte completes an incomplete sequence
	// before it, and a stray lead byte takes the continuation bytes after it.
	if (b[0] >= utf8.RuneSelf && b[0] < 0xc0) || (len(a) == 1 && a[0] >= 0xc0) {
		return true
	}

	return merges(a, b)
}

// merges reports whether the segmenter finds another first cluster in a+b
// than a. Both must be valid UTF-8.
func merges(a, b string) bool {
	it := displaywidth.StringGraphemes(a + b)
	it.Next()

	return len(it.Value()) != len(a)
}

// prepends reports whether the grapheme cluster g takes the cluster written
// right after it, whatever that is, as prepended concatenation marks like
// U+0600 do.
func prepends(g string) bool {
	return merges(g, "0")
}

// Text that the join guards probe with: a regional indicator, a pictograph
// and Hangul syllables of a leading consonant and vowel, without and with a
// trailing consonant.
const (
	probeRegional  = "\U0001F1E6"
	probePictorial = "\U0001F467"
	probeLV        = "\uAC00"
	probeLVT       = "\uAC01"
)

// joinsPrevious reports whether the grapheme cluster g would become part of
// a cluster written right before it. That is true for text that depends on
// what comes before: a combining mark, a joiner, a variation selector, and a
// Hangul vowel or trailing consonant, which completes a syllable. A stray
// UTF-8 continuation byte would complete an incomplete sequence before it.
//
// Text that stands on its own can still be taken by an unfinished cluster
// before it, as a pictograph is by a joiner. joinsNext reports those from
// the other side, so that ordinary text needs no guard.
func joinsPrevious(g string) bool {
	if g == "" || g[0] < utf8.RuneSelf {
		return false
	}

	if g[0] < 0xc0 || merges("0", g) {
		return true
	}

	// Only conjoining jamo complete a syllable, so nothing else is probed.
	c, _ := utf8.DecodeRuneInString(g)

	return ((c >= 0x1160 && c <= 0x11ff) || (c >= 0xd7b0 && c <= 0xd7fb)) && merges(probeLV, g)
}

// joinsNext reports whether the grapheme cluster g would take a cluster
// written right after it. That is true for text that is unfinished: a
// prepended concatenation mark like U+0600, a regional indicator without its
// partner, a pictograph followed by a joiner, and a Hangul leading consonant
// without a vowel. A stray UTF-8 lead byte would take the continuation bytes
// after it.
func joinsNext(g string) bool {
	if g == "" || g[len(g)-1] < utf8.RuneSelf {
		return false
	}

	if (len(g) == 1 && g[0] >= 0xc0) || prepends(g) {
		return true
	}

	// The last code point says which probe can match at all, so text that
	// ends otherwise costs no further segmenting.
	switch c, _ := utf8.DecodeLastRuneInString(g); {
	case c >= 0x1f1e6 && c <= 0x1f1ff:
		return merges(g, probeRegional)
	case c == 0x200d:
		return merges(g, probePictorial)
	case (c >= 0x1100 && c <= 0x115f) || (c >= 0xa960 && c <= 0xa97c):
		return merges(g, probeLVT)
	}

	return false
}

// CloseLines returns s with every line self-contained: a line that ends
// with a style or a hyperlink open gets the sequences that close them, and
// the next line opens them again. Lines that start and end plain stay as
// they are.
func CloseLines(s string) string {
	if strings.IndexByte(s, esc) < 0 {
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

		b.WriteString(st.link)
		st.writeSGR(&b)
		b.WriteString(line)

		for i := 0; i < len(line); {
			if line[i] != esc {
				i++

				continue
			}

			n := escapeLen(line[i:])
			st.apply(line[i : i+n])
			i += n
		}

		if st.n > 0 {
			b.WriteString(sgrReset)
		}

		if st.link != "" {
			b.WriteString(linkClose)
		}
	}

	return b.String()
}
