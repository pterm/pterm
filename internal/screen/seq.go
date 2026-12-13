package screen

import "strconv"

// esc starts every escape sequence.
const esc = 0x1b

// The escape sequences the screen writes. No other file of the package
// spells one out.
const (
	// seqCSI starts a control sequence.
	seqCSI = "\x1b["

	seqHideCursor = "\x1b[?25l"
	seqShowCursor = "\x1b[?25h"

	// Synchronized output, private mode 2026: the terminal holds back
	// rendering between the two. Terminals without it ignore both.
	seqSyncBegin = "\x1b[?2026h"
	seqSyncEnd   = "\x1b[?2026l"

	// seqEraseDown clears from the cursor to the end of the screen.
	seqEraseDown = "\x1b[J"

	// seqEraseLine clears from the cursor to the end of its row.
	seqEraseLine = "\x1b[K"

	// seqResetStyle ends every text attribute.
	seqResetStyle = "\x1b[0m"

	// An OSC 8 hyperlink starts with seqLink, its parameters and its URI,
	// and ends like every string sequence with BEL or seqST. An empty URI
	// closes the open hyperlink.
	seqLink      = "\x1b]8;"
	seqST        = "\x1b\\"
	seqCloseLink = seqLink + ";" + seqST

	// The alternate screen, private mode 1049. Entering saves the cursor
	// and clears the alternate screen, and the cursor goes to its top
	// left. Leaving brings back the main screen and the saved cursor.
	seqAltEnter = "\x1b[?1049h\x1b[H"
	seqAltLeave = "\x1b[?1049l"

	// The progress on the tab or the taskbar of the terminal, OSC 9;4: a
	// state, a percentage and seqST. seqProgressClear takes it away.
	seqProgress      = "\x1b]9;4;"
	seqProgressClear = seqProgress + "0;0" + seqST

	// seqClear moves the cursor to the top left corner and erases the
	// screen. The scrollback stays.
	seqClear = "\x1b[H\x1b[2J"

	seqReturn = "\r"

	// seqNewline carries its own carriage return, because a terminal in raw
	// mode does not add one to a line feed.
	seqNewline = "\r\n"
)

// progressSeq returns the sequence that shows percent on the taskbar, a
// negative percent as work of unknown length.
func progressSeq(percent int) string {
	if percent < 0 {
		return seqProgress + "3;0" + seqST
	}

	return seqProgress + "1;" + strconv.Itoa(min(percent, 100)) + seqST
}

// appendCursorUp appends the sequence that moves the cursor up n rows.
func appendCursorUp(b []byte, n int) []byte {
	return appendMove(b, n, 'A')
}

// appendCursorDown appends the sequence that moves the cursor down n rows.
func appendCursorDown(b []byte, n int) []byte {
	return appendMove(b, n, 'B')
}

// appendCursorRight appends the sequence that moves the cursor n columns to
// the right.
func appendCursorRight(b []byte, n int) []byte {
	return appendMove(b, n, 'C')
}

// appendMove appends the cursor movement with the final byte dir, by n
// cells. No cells take no sequence: a zero would move the cursor by one.
func appendMove(b []byte, n int, dir byte) []byte {
	if n <= 0 {
		return b
	}

	b = append(b, seqCSI...)
	b = strconv.AppendInt(b, int64(n), 10)

	return append(b, dir)
}
