package internal

import (
	"strings"
	"unicode/utf8"

	"github.com/mattn/go-runewidth"
)

// CenterText returns a centered string with a padding left and right
// If width is 0, it will be calculated automatically
func CenterText(text string, width int) string {
	if width <= 0 {
		width = GetStringMaxWidth(text)
	}

	var lines []string

	for line := range strings.SplitSeq(text, "\n") {
		for _, chunk := range chunkByVisibleWidth(line, width) {
			padding := max(width-visibleWidth(chunk), 0)
			lines = append(lines, strings.Repeat(" ", padding/2)+chunk+strings.Repeat(" ", padding/2))
		}
	}

	return strings.Join(lines, "\n")
}

// visibleWidth returns the terminal width of s, ignoring escape codes.
func visibleWidth(s string) int {
	return runewidth.StringWidth(RemoveEscapeCodes(s))
}

// chunkByVisibleWidth splits line into chunks of at most width visible
// columns. Escape sequences are zero-width and stay with the chunk they
// appear in; a single rune wider than width forms its own chunk.
func chunkByVisibleWidth(line string, width int) []string {
	if width <= 0 || visibleWidth(line) <= width {
		return []string{line}
	}

	var chunks []string
	var chunk strings.Builder
	chunkWidth := 0
	flush := func() {
		chunks = append(chunks, chunk.String())
		chunk.Reset()

		chunkWidth = 0
	}

	for i := 0; i < len(line); {
		if line[i] == '\x1b' {
			n := escapeSequenceLen(line[i:])
			chunk.WriteString(line[i : i+n])
			i += n

			continue
		}

		r, size := utf8.DecodeRuneInString(line[i:])

		rw := runewidth.RuneWidth(r)
		if chunkWidth > 0 && chunkWidth+rw > width {
			flush()
		}

		chunk.WriteString(line[i : i+size])

		chunkWidth += rw
		i += size
	}

	flush()

	return chunks
}

// escapeSequenceLen returns the length of the ANSI escape sequence at the
// start of s, which must begin with ESC. Unterminated sequences consume
// the rest of s.
func escapeSequenceLen(s string) int {
	if len(s) < 2 {
		return len(s)
	}

	switch s[1] {
	case '[': // CSI: parameter/intermediate bytes, then a final byte
		for i := 2; i < len(s); i++ {
			if s[i] >= 0x40 && s[i] <= 0x7e {
				return i + 1
			}
		}

	case ']': // OSC: terminated by BEL or ESC \
		for i := 2; i < len(s); i++ {
			if s[i] == '\x07' {
				return i + 1
			}

			if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '\\' {
				return i + 2
			}
		}

	default: // two-byte sequence
		return 2
	}

	return len(s)
}
