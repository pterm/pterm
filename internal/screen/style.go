package screen

import (
	"slices"
	"strings"
)

// style is the text style and the hyperlink that output left open on the
// terminal. For every attribute and color it keeps the parameter that set
// it, as the output wrote it, so writing the parameters again restores the
// state exactly. A style is as large as the number of attributes that are
// set, however much output it has seen. The screen tracks it to keep the
// style of normal output and the styles of regions apart.
type style struct {
	params [numAttrs]string // the SGR parameter that set each attribute, "" when off
	order  [numAttrs]attr   // the attributes that are set, oldest first
	n      int              // how many entries of order are in use
	link   string           // the OSC 8 sequence of the open hyperlink
}

// open returns the sequences that put the terminal into st: one for each
// attribute that is set, in the order the output set them. A terminal that
// understood the output understands each of them alone.
func (st style) open() string {
	if st.n == 0 {
		return st.link
	}

	b := []byte(st.link)

	for _, a := range st.order[:st.n] {
		b = append(b, seqCSI...)
		b = append(b, st.params[a]...)
		b = append(b, 'm')
	}

	return string(b)
}

// close returns the sequences that end st.
func (st style) close() string {
	var s string
	if st.n > 0 {
		s = seqResetStyle
	}

	if st.link != "" {
		s += seqCloseLink
	}

	return s
}

// plain reports whether st has no attribute set and no hyperlink open.
func (st style) plain() bool {
	return st.n == 0 && st.link == ""
}

// scan updates st with the sequences in s. If s ends inside an escape
// sequence, scan returns that unfinished part: the rest of the sequence may
// follow in the next piece of the output.
func (st *style) scan(s string) (rest string) {
	for {
		i := strings.IndexByte(s, esc)
		if i < 0 {
			return ""
		}

		s = s[i:]

		n, whole := sequence(s)
		if !whole {
			return s
		}

		st.apply(s[:n])
		s = s[n:]
	}
}

// apply updates st with seq if seq is an SGR or an OSC 8 sequence.
func (st *style) apply(seq string) {
	if params, ok := sgrParams(seq); ok {
		st.applySGR(params)

		return
	}

	if uri, ok := linkURI(seq); ok {
		st.link = ""
		if uri != "" {
			st.link = seq
		}
	}
}

// applySGR updates st with the parameters of one SGR sequence.
func (st *style) applySGR(params string) {
	for more := true; more; {
		var field string

		field, params, more = strings.Cut(params, ";")
		code, sub, hasSub := sgrCode(field)

		if a, ok := sgrColor(code); ok {
			// Without sub-parameters the color follows in parameters of
			// its own, which are no attributes.
			if args := colorArgs(params); !hasSub && more && args > 0 {
				field += ";" + params[:args]
				params, more = strings.CutPrefix(params[args:], ";")
			}

			st.set(a, field)

			continue
		}

		switch a, b, ok := sgrOff(code); {
		case code == 0 && !hasSub:
			*st = style{link: st.link}

		case code == 4 && hasSub && strings.Trim(sub, "0") == "":
			// 4:0 is the underline style "none".
			st.unset(attrUnderline)

		case ok:
			st.unset(a)
			st.unset(b)

		default:
			st.set(sgrAttr(code), field)
		}
	}
}

// set records that param sets a.
func (st *style) set(a attr, param string) {
	if a == attrOther {
		a = st.other(param)
	}

	st.unset(a)

	st.params[a] = param
	st.order[st.n] = a
	st.n++
}

// unset records that a is off.
func (st *style) unset(a attr) {
	if st.params[a] == "" {
		return
	}

	st.params[a] = ""

	i := slices.Index(st.order[:st.n], a)
	copy(st.order[i:], st.order[i+1:st.n])
	st.n--
	st.order[st.n] = 0
}

// other returns the slot for a parameter that the screen does not know:
// the one that holds it already, a free one, or the one set longest ago.
func (st *style) other(param string) attr {
	free := numAttrs

	for a := attrOther; a < numAttrs; a++ {
		switch st.params[a] {
		case param:
			return a
		case "":
			free = min(free, a)
		}
	}

	if free < numAttrs {
		return free
	}

	for _, a := range st.order[:st.n] {
		if a >= attrOther {
			return a
		}
	}

	return attrOther
}

// attr is one independent part of the SGR state: an attribute or a color
// that a later parameter sets again or turns off without touching the
// others.
type attr uint8

const (
	attrForeground attr = iota
	attrBackground
	attrUnderlineColor
	attrBold
	attrFaint
	attrItalic
	attrFraktur
	attrUnderline
	attrBlink
	attrRapidBlink
	attrReverse
	attrConceal
	attrStrike
	attrFont
	attrProportional
	attrFrame
	attrOverline
	attrIdeogram
	attrScript

	// attrOther is the first of four slots for parameters that the screen
	// does not know. Only a reset turns those off.
	attrOther

	numAttrs = attrOther + 4
)

// sgrAttr returns the attribute that the SGR parameter code sets.
func sgrAttr(code int) attr {
	switch {
	case code == 1:
		return attrBold
	case code == 2:
		return attrFaint
	case code == 3:
		return attrItalic
	case code == 4, code == 21:
		return attrUnderline
	case code == 5:
		return attrBlink
	case code == 6:
		return attrRapidBlink
	case code == 7:
		return attrReverse
	case code == 8:
		return attrConceal
	case code == 9:
		return attrStrike
	case code >= 11 && code <= 19:
		return attrFont
	case code == 20:
		return attrFraktur
	case code == 26:
		return attrProportional
	case code >= 30 && code <= 37, code >= 90 && code <= 97:
		return attrForeground
	case code >= 40 && code <= 47, code >= 100 && code <= 107:
		return attrBackground
	case code == 51, code == 52:
		return attrFrame
	case code == 53:
		return attrOverline
	case code >= 60 && code <= 64:
		return attrIdeogram
	case code == 73, code == 74:
		return attrScript
	}

	return attrOther
}

// sgrOff returns the two attributes that the SGR parameter code turns off.
// They are the same when code turns off only one.
func sgrOff(code int) (a, b attr, ok bool) {
	switch code {
	case 10:
		return attrFont, attrFont, true
	case 22:
		return attrBold, attrFaint, true
	case 23:
		return attrItalic, attrFraktur, true
	case 24:
		return attrUnderline, attrUnderline, true
	case 25:
		return attrBlink, attrRapidBlink, true
	case 27:
		return attrReverse, attrReverse, true
	case 28:
		return attrConceal, attrConceal, true
	case 29:
		return attrStrike, attrStrike, true
	case 39:
		return attrForeground, attrForeground, true
	case 49:
		return attrBackground, attrBackground, true
	case 50:
		return attrProportional, attrProportional, true
	case 54:
		return attrFrame, attrFrame, true
	case 55:
		return attrOverline, attrOverline, true
	case 59:
		return attrUnderlineColor, attrUnderlineColor, true
	case 65:
		return attrIdeogram, attrIdeogram, true
	case 75:
		return attrScript, attrScript, true
	}

	return 0, 0, false
}

// sgrColor returns the attribute of an SGR parameter that takes a color as
// arguments: 38, 48 and 58.
func sgrColor(code int) (attr, bool) {
	switch code {
	case 38:
		return attrForeground, true
	case 48:
		return attrBackground, true
	case 58:
		return attrUnderlineColor, true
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
// pick a color after 38, 48 or 58: "5;n" or "2;r;g;b". It returns zero if
// the selector is another one or arguments are missing.
func colorArgs(rest string) int {
	selector, _, _ := strings.Cut(rest, ";")

	var fields int

	switch selector {
	case "5":
		fields = 2
	case "2":
		fields = 4
	default:
		return 0
	}

	n := 0

	for i := range fields {
		end := strings.IndexByte(rest[n:], ';')

		switch {
		case end >= 0 && i < fields-1:
			n += end + 1
		case end >= 0:
			return n + end
		case i == fields-1:
			return len(rest)
		default:
			return 0
		}
	}

	return n
}

// sequence returns the length of the escape sequence at the start of s,
// which starts with ESC. whole is false if s ends inside the sequence. A
// sequence that a wrong byte or a line end breaks off counts as whole: it
// ends in front of that byte, and no later input continues it.
func sequence(s string) (n int, whole bool) {
	if len(s) < 2 {
		return len(s), false
	}

	switch c := s[1]; {
	case c == '[':
		return controlSequence(s)
	case c == ']' || c == 'P' || c == 'X' || c == '^' || c == '_':
		return stringSequence(s)
	case c >= 0x20 && c <= 0x2f:
		i := 2
		for i < len(s) && s[i] >= 0x20 && s[i] <= 0x2f {
			i++
		}

		if i == len(s) {
			return i, false
		}

		if s[i] >= 0x30 && s[i] <= 0x7e {
			i++
		}

		return i, true

	case c >= 0x30 && c <= 0x7e:
		return 2, true
	default:
		return 1, true
	}
}

// controlSequence is sequence for CSI: parameter bytes, intermediate bytes
// and one final byte.
func controlSequence(s string) (n int, whole bool) {
	i := 2
	for i < len(s) && s[i] >= 0x30 && s[i] <= 0x3f {
		i++
	}

	for i < len(s) && s[i] >= 0x20 && s[i] <= 0x2f {
		i++
	}

	if i == len(s) {
		return i, false
	}

	if s[i] >= 0x40 && s[i] <= 0x7e {
		i++
	}

	return i, true
}

// stringSequence is sequence for OSC, DCS, SOS, PM and APC, which run until
// BEL or ST (ESC \).
func stringSequence(s string) (n int, whole bool) {
	for i := 2; i < len(s); i++ {
		switch s[i] {
		case '\a':
			return i + 1, true
		case '\n':
			return i, true
		case esc:
			if i+1 == len(s) {
				return len(s), false
			}

			if s[i+1] == '\\' {
				return i + 2, true
			}

			return i, true
		}
	}

	return len(s), false
}

// sgrParams returns the parameters of seq if it is an SGR sequence.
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

// linkURI returns the URI of seq if it is an OSC 8 sequence. An empty URI
// closes the open hyperlink.
func linkURI(seq string) (string, bool) {
	body, ok := strings.CutPrefix(seq, seqLink)
	if !ok {
		return "", false
	}

	switch {
	case strings.HasSuffix(body, "\a"):
		body = body[:len(body)-1]
	case strings.HasSuffix(body, seqST):
		body = body[:len(body)-len(seqST)]
	default:
		return "", false
	}

	_, uri, ok := strings.Cut(body, ";")

	return uri, ok
}
