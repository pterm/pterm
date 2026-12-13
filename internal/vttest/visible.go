package vttest

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Visible returns s with every control character except the newline replaced
// by its Unicode control picture: ESC becomes ␛, carriage return ␍, tab ␉,
// BEL ␇ and DEL ␡. C1 controls and invalid UTF-8 bytes are written as \u0085
// and \xff. Golden files store this form so escape sequences read as text.
func Visible(s string) string {
	var b strings.Builder

	b.Grow(len(s))

	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])

		switch {
		case r == utf8.RuneError && size == 1:
			fmt.Fprintf(&b, `\x%02x`, s[i])
		case r == '\n':
			b.WriteByte('\n')
		case r < 0x20:
			b.WriteRune(0x2400 + r)
		case r == 0x7f:
			b.WriteRune('␡')
		case r >= 0x80 && r < 0xa0:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteString(s[i : i+size])
		}

		i += size
	}

	return b.String()
}
