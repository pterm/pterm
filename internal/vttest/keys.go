package vttest

import (
	"strings"
	"unicode/utf8"
)

// Keys is a sequence of key presses, written as the bytes a terminal sends
// for them. [Terminal.Queue] splits it into single key presses: one escape
// sequence, one character or one paste each.
type Keys string

// Named keys as a terminal in its default modes sends them.
const (
	Enter     Keys = "\r"
	Tab       Keys = "\t"
	ShiftTab  Keys = "\x1b[Z"
	Backspace Keys = "\x7f"
	Delete    Keys = "\x1b[3~"
	Escape    Keys = "\x1b"
	Space     Keys = " "
	Up        Keys = "\x1b[A"
	Down      Keys = "\x1b[B"
	Right     Keys = "\x1b[C"
	Left      Keys = "\x1b[D"
	Home      Keys = "\x1b[H"
	End       Keys = "\x1b[F"
	PageUp    Keys = "\x1b[5~"
	PageDown  Keys = "\x1b[6~"
	CtrlC     Keys = "\x03"
	CtrlD     Keys = "\x04"
)

const (
	pasteStart = "\x1b[200~"
	pasteEnd   = "\x1b[201~"
)

// Type returns the key presses for typing s, one per character. A newline
// in s is typed as [Enter].
func Type(s string) Keys {
	return Keys(strings.ReplaceAll(s, "\n", string(Enter)))
}

// Paste returns s as one paste, which a program reads in one piece. It is
// wrapped in bracketed paste markers when the program has enabled bracketed
// paste; see [Terminal.Queue].
func Paste(s string) Keys {
	return Keys(pasteStart + s + pasteEnd)
}

// Ctrl returns the key press for Ctrl and a letter, such as Ctrl('a') for
// Ctrl+A. Letters are case-insensitive.
func Ctrl(letter byte) Keys {
	return Keys([]byte{letter & 0x1f})
}

// Alt returns k pressed together with Alt, which terminals send as ESC
// followed by k.
func Alt(k Keys) Keys {
	return "\x1b" + k
}

// splitKeys splits terminal input into single key presses.
func splitKeys(s string) []string {
	var keys []string

	for len(s) > 0 {
		n := keyLen(s)
		keys = append(keys, s[:n])
		s = s[n:]
	}

	return keys
}

// keyLen returns the length of the key press at the start of s.
func keyLen(s string) int {
	if strings.HasPrefix(s, pasteStart) {
		if end := strings.Index(s, pasteEnd); end >= 0 {
			return end + len(pasteEnd)
		}

		return len(s)
	}

	if s[0] != 0x1b || len(s) == 1 {
		_, n := utf8.DecodeRuneInString(s)
		return n
	}

	switch s[1] {
	case '[', 'O', ']', 'P', '_', '^', 'X':
		if s[1] == 'O' && len(s) >= 3 {
			return 3
		}

		if n, kind := escapeLen(s); kind != seqBroken {
			return n
		}
	}

	// Alt and a character: ESC followed by one UTF-8 character.
	_, n := utf8.DecodeRuneInString(s[1:])

	return 1 + n
}
