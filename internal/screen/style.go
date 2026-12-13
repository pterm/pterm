package screen

import "strings"

// style is the text style and the hyperlink that output left open on the
// terminal. It keeps the sequences themselves, so writing them again
// restores the state exactly. The screen tracks it to keep the style of
// normal output and the styles of regions apart.
type style struct {
	sgr  string // the SGR sequences since the last reset, in order
	link string // the OSC 8 sequence of the open hyperlink
}

// open returns the sequences that put the terminal into st.
func (st style) open() string {
	return st.link + st.sgr
}

// close returns the sequences that end st.
func (st style) close() string {
	var s string
	if st.sgr != "" {
		s = seqResetStyle
	}

	if st.link != "" {
		s += seqCloseLink
	}

	return s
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
		switch reset, last := sgrResets(params); {
		case last:
			st.sgr = ""
		case reset:
			st.sgr = seq
		default:
			st.sgr += seq
		}

		return
	}

	if uri, ok := linkURI(seq); ok {
		st.link = ""
		if uri != "" {
			st.link = seq
		}
	}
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

// sgrResets reports whether the SGR parameters contain a reset, and whether
// the reset is their last word. The numbers behind 38, 48 and 58 pick a
// color, so a 0 among them resets nothing.
func sgrResets(params string) (reset, last bool) {
	skip, color := 0, false

	for field := range strings.SplitSeq(params, ";") {
		last = false

		switch {
		case skip > 0:
			skip--
		case color:
			color = false

			switch field {
			case "5":
				skip = 1
			case "2":
				skip = 3
			}

		case field == "38" || field == "48" || field == "58":
			color = true
		case strings.Trim(field, "0") == "":
			reset, last = true, true
		}
	}

	return reset, last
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
