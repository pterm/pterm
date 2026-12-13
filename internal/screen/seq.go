package screen

import "strconv"

// esc starts every escape sequence.
const esc = 0x1b

// The escape sequences the screen writes. No other file of the package
// spells one out.
const (
	seqHideCursor = "\x1b[?25l"
	seqShowCursor = "\x1b[?25h"

	// Synchronized output, private mode 2026: the terminal holds back
	// rendering between the two. Terminals without it ignore both.
	seqSyncBegin = "\x1b[?2026h"
	seqSyncEnd   = "\x1b[?2026l"

	// seqEraseDown clears from the cursor to the end of the screen.
	seqEraseDown = "\x1b[J"

	// seqResetStyle ends every text attribute.
	seqResetStyle = "\x1b[0m"

	// An OSC 8 hyperlink starts with seqLink, its parameters and its URI,
	// and ends like every string sequence with BEL or seqST. An empty URI
	// closes the open hyperlink.
	seqLink      = "\x1b]8;"
	seqST        = "\x1b\\"
	seqCloseLink = seqLink + ";" + seqST

	seqReturn = "\r"

	// seqNewline carries its own carriage return, because a terminal in raw
	// mode does not add one to a line feed.
	seqNewline = "\r\n"
)

// appendCursorUp appends the sequence that moves the cursor up n rows.
func appendCursorUp(b []byte, n int) []byte {
	if n <= 0 {
		return b
	}

	b = append(b, "\x1b["...)
	b = strconv.AppendInt(b, int64(n), 10)

	return append(b, 'A')
}
