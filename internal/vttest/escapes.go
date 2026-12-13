package vttest

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

// seqKind classifies a control sequence found in an output stream.
type seqKind int

const (
	seqControl seqKind = iota // a single C0 or C1 control character
	seqCSI                    // ESC [ ... final
	seqOSC                    // ESC ] ... BEL or ST
	seqString                 // DCS, SOS, PM or APC ... ST
	seqEsc                    // ESC followed by intermediates and a final byte
	seqBroken                 // a sequence cut off by the end of the stream
)

// sequence is one control sequence or control character at a byte offset.
type sequence struct {
	offset int
	text   string
	kind   seqKind
}

// sequences returns every control sequence and control character in s except
// newline and tab, which plain text may contain.
func sequences(s string) []sequence {
	var seqs []sequence

	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])

		switch {
		case r == 0x1b:
			n, kind := escapeLen(s[i:])
			seqs = append(seqs, sequence{i, s[i : i+n], kind})
			i += n

		case r == '\n' || r == '\t':
			i += size
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0),
			r == utf8.RuneError && size == 1 && s[i] >= 0x80 && s[i] < 0xa0:
			seqs = append(seqs, sequence{i, s[i : i+size], seqControl})
			i += size
		default:
			i += size
		}
	}

	return seqs
}

// escapeLen returns the length of the escape sequence at the start of s,
// which begins with ESC, and its kind.
func escapeLen(s string) (int, seqKind) {
	if len(s) < 2 {
		return len(s), seqBroken
	}

	switch s[1] {
	case '[':
		// Parameter bytes 0x30-0x3F, intermediates 0x20-0x2F, final 0x40-0x7E.
		for i := 2; i < len(s); i++ {
			switch c := s[i]; {
			case c >= 0x40 && c <= 0x7e:
				return i + 1, seqCSI
			case c < 0x20 || c > 0x7e:
				return i, seqBroken
			}
		}

		return len(s), seqBroken

	case ']':
		return stringLen(s, seqOSC, true)
	case 'P', 'X', '^', '_':
		return stringLen(s, seqString, false)
	}

	for i := 1; i < len(s); i++ {
		switch c := s[i]; {
		case c >= 0x30 && c <= 0x7e:
			return i + 1, seqEsc
		case c < 0x20 || c > 0x2f:
			return i, seqBroken
		}
	}

	return len(s), seqBroken
}

// stringLen returns the length of a control string terminated by ST (ESC \),
// or by BEL when bel is set.
func stringLen(s string, kind seqKind, bel bool) (int, seqKind) {
	for i := 2; i < len(s); i++ {
		switch {
		case bel && s[i] == 0x07:
			return i + 1, kind
		case s[i] == 0x1b && i+1 < len(s) && s[i+1] == '\\':
			return i + 2, kind
		}
	}

	return len(s), seqBroken
}

// isSGR reports whether a CSI sequence sets graphic rendition: parameters made
// of digits, semicolons and colons, ending in m.
func (q sequence) isSGR() bool {
	if q.kind != seqCSI || !strings.HasSuffix(q.text, "m") {
		return false
	}

	return strings.Trim(q.text[2:len(q.text)-1], "0123456789;:") == ""
}

// describe names a sequence for a failure message.
func (q sequence) describe() string {
	switch q.kind {
	case seqControl:
		return "control character"
	case seqCSI:
		if name, ok := csiNames[q.text[len(q.text)-1]]; ok {
			if strings.HasPrefix(q.text, "\x1b[?") {
				return "CSI " + name + " (private mode)"
			}

			return "CSI " + name
		}

		return "CSI sequence"

	case seqOSC:
		if strings.HasPrefix(q.text, "\x1b]8;") {
			return "OSC 8 hyperlink"
		}

		return "OSC sequence"

	case seqString:
		return "control string"
	case seqEsc:
		return "escape sequence"
	default:
		return "unterminated escape sequence"
	}
}

var csiNames = map[byte]string{
	'A': "cursor up",
	'B': "cursor down",
	'C': "cursor forward",
	'D': "cursor back",
	'E': "cursor next line",
	'F': "cursor previous line",
	'G': "cursor column",
	'H': "cursor position",
	'J': "erase display",
	'K': "erase line",
	'S': "scroll up",
	'T': "scroll down",
	'f': "cursor position",
	'h': "set mode",
	'l': "reset mode",
	'm': "SGR",
	'n': "device status report",
	's': "save cursor",
	'u': "restore cursor",
}

// NoEscapes reports whether out is plain text: no escape sequences and no
// control characters other than newline and tab. On failure it names the
// first offending sequence and its byte offset.
func NoEscapes(t testing.TB, out string) bool {
	t.Helper()

	seqs := sequences(out)
	if len(seqs) == 0 {
		return true
	}

	t.Errorf("NoEscapes(out) found %s; want plain text\n%s", report(seqs[0]), context(out, seqs[0]))

	return false
}

// OnlySGR reports whether every escape sequence in out sets graphic
// rendition (color and text attributes) and out contains no control
// characters other than newline and tab. This is the contract for static
// output: styled, but without cursor movement, erasing or hyperlinks.
func OnlySGR(t testing.TB, out string) bool {
	t.Helper()

	for _, q := range sequences(out) {
		if !q.isSGR() {
			t.Errorf("OnlySGR(out) found %s; want SGR sequences only\n%s", report(q), context(out, q))
			return false
		}
	}

	return true
}

func report(q sequence) string {
	return fmt.Sprintf("%s %q at byte %d", q.describe(), Visible(q.text), q.offset)
}

// context returns the line around a sequence in visible form, with a caret
// under the sequence.
func context(out string, q sequence) string {
	start := strings.LastIndexByte(out[:q.offset], '\n') + 1

	end := strings.IndexByte(out[q.offset:], '\n')
	if end < 0 {
		end = len(out)
	} else {
		end += q.offset
	}

	before := Visible(out[start:q.offset])
	prefix := fmt.Sprintf("  line %d: ", strings.Count(out[:q.offset], "\n")+1)
	caret := strings.Repeat(" ", len(prefix)+utf8.RuneCountInString(before)) + "^"

	return prefix + before + Visible(out[q.offset:end]) + "\n" + caret
}
