package input

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/clipperhouse/displaywidth"
)

// An Editor is the text of a prompt field and its cursor.
//
// The text is a sequence of grapheme clusters, and the cursor stands
// before one of them or at the end, so every step passes over a whole
// cluster. In a multiline editor a line break is a cluster of its own that
// separates lines; in a single-line editor it is a control character like
// any other.
//
// The zero Editor is not usable; create one with [NewEditor].
type Editor struct {
	// cells returns the number of terminal cells a string takes.
	cells func(s string) int

	multiline bool

	// mask, when set, is drawn in place of every cluster.
	mask string

	text   []cluster
	cursor int

	// scroll is the first cluster of the cursor line that is shown when
	// the line is wider than the room.
	scroll int

	// goal is the column that up and down keep, or -1 before the first of
	// them.
	goal int
}

// A cluster is one grapheme cluster of the text.
type cluster struct {
	// raw is the cluster as it was entered.
	raw string

	// shown is the cluster as it is drawn, and cells its width there.
	shown string
	cells int
}

// lineBreak is the cluster that ends a line of a multiline editor.
const lineBreak = "\n"

// NewEditor returns an empty editor that measures text with cells. A
// multiline editor takes line breaks as the ends of lines.
func NewEditor(cells func(s string) int, multiline bool) *Editor {
	return &Editor{cells: cells, multiline: multiline, goal: -1}
}

// SetMask makes the editor draw mask in place of every character, for a
// secret. An empty mask shows the text.
func (e *Editor) SetMask(mask string) {
	e.mask = mask
}

// Text returns the text as it was entered.
func (e *Editor) Text() string {
	var b strings.Builder

	for _, c := range e.text {
		b.WriteString(c.raw)
	}

	return b.String()
}

// SetText replaces the text with s and puts the cursor at its end.
func (e *Editor) SetText(s string) {
	e.text, e.cursor, e.scroll, e.goal = nil, 0, 0, -1
	e.Insert(s)
}

// Empty reports whether the editor holds no text.
func (e *Editor) Empty() bool {
	return len(e.text) == 0
}

// Cursor returns the place of the cursor, counted in clusters from the
// start of the text.
func (e *Editor) Cursor() int {
	return e.cursor
}

// Len returns the number of clusters of the text.
func (e *Editor) Len() int {
	return len(e.text)
}

// Insert puts s at the cursor and moves the cursor behind it. In a
// multiline editor "\r\n" and "\r" in s become line breaks.
func (e *Editor) Insert(s string) {
	if e.multiline {
		s = strings.ReplaceAll(s, "\r\n", "\n")
		s = strings.ReplaceAll(s, "\r", "\n")
	}

	if s == "" {
		return
	}

	e.splice(e.cursor, e.cursor, s)
	e.goal = -1
}

// splice replaces the clusters from to to with s and puts the cursor
// behind s. The clusters on either side are segmented again together with
// s, so a combining mark joins the character before it.
func (e *Editor) splice(from, to int, s string) {
	lo, hi := from, to

	var b strings.Builder

	if lo > 0 && e.text[lo-1].raw != lineBreak {
		lo--
		b.WriteString(e.text[lo].raw)
	}

	at := b.Len() + len(s)
	b.WriteString(s)

	if hi < len(e.text) && e.text[hi].raw != lineBreak {
		b.WriteString(e.text[hi].raw)
		hi++
	}

	mid := e.segment(b.String())

	// The cursor goes behind the cluster that holds the end of s.
	cursor, end := lo, 0
	for _, c := range mid {
		if end >= at {
			break
		}

		end += len(c.raw)
		cursor++
	}

	// The slice changes in place, so typing at the end of a long text
	// costs no more than typing into a short one.
	e.text, e.cursor = slices.Replace(e.text, lo, hi, mid...), cursor
}

// segment splits s into its grapheme clusters.
func (e *Editor) segment(s string) []cluster {
	var out []cluster

	g := displaywidth.StringGraphemes(s)
	for g.Next() {
		out = append(out, e.clusterOf(g.Value()))
	}

	return out
}

// clusterOf returns raw with the form it is drawn in.
func (e *Editor) clusterOf(raw string) cluster {
	if e.multiline && raw == lineBreak {
		return cluster{raw: raw}
	}

	shown := Visible(raw)

	return cluster{raw: raw, shown: shown, cells: e.cells(shown)}
}

// Visible returns raw with every character that would act on the terminal
// written out: C0 controls and DEL in caret notation (^[ for ESC), C1
// controls as the ESC sequence they stand for (^[[ for CSI), and the
// controls that reorder text as <U+202E>.
func Visible(raw string) string {
	if !strings.ContainsFunc(raw, acts) {
		return raw
	}

	var b strings.Builder

	for _, r := range raw {
		switch {
		case r < 0x20:
			b.WriteString("^" + string(r+0x40))
		case r == 0x7f:
			b.WriteString("^?")
		case r >= 0x80 && r <= 0x9f:
			b.WriteString("^[" + string(r-0x40))
		case reorders(r):
			fmt.Fprintf(&b, "<U+%04X>", r)
		default:
			b.WriteRune(r)
		}
	}

	return b.String()
}

// acts reports whether r does something on a terminal instead of showing
// a character.
func acts(r rune) bool {
	return r < 0x20 || (r >= 0x7f && r <= 0x9f) || reorders(r)
}

// reorders reports whether r is a control that changes the direction of
// the text around it.
func reorders(r rune) bool {
	return (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069)
}

// Edit applies an editing key: cursor movement, deletion, or typed and
// pasted text. It reports whether k was one. A key that a prompt binds to
// an action never reaches Edit.
func (e *Editor) Edit(k Key) bool {
	if k.Text != "" {
		e.Insert(k.Text)

		return true
	}

	if e.multiline {
		switch k.Name {
		case "up":
			e.vertical(-1)

			return true

		case "down":
			e.vertical(1)

			return true
		}
	}

	if to, ok := e.moveTarget(k.Name); ok {
		e.cursor, e.goal = to, -1

		return true
	}

	if to, ok := e.removeTarget(k.Name); ok {
		from, end := min(e.cursor, to), max(e.cursor, to)
		if from < end {
			e.splice(from, end, "")
		}

		e.goal = -1

		return true
	}

	return false
}

// moveTarget returns where the key named name moves the cursor, and false
// for a key that moves nothing.
func (e *Editor) moveTarget(name string) (int, bool) {
	switch name {
	case "left", "ctrl+b":
		return max(e.cursor-1, 0), true
	case "right", "ctrl+f":
		return min(e.cursor+1, len(e.text)), true
	case "home", "ctrl+a":
		return e.lineStart(), true
	case "end", "ctrl+e":
		return e.lineEnd(), true
	case "ctrl+home":
		return 0, true
	case "ctrl+end":
		return len(e.text), true
	case "ctrl+left", "alt+left", "alt+b":
		return e.wordLeft(), true
	case "ctrl+right", "alt+right", "alt+f":
		return e.wordRight(), true
	}

	return 0, false
}

// removeTarget returns the far end of the range that the key named name
// deletes, the cursor being the other end, and false for a key that
// deletes nothing.
func (e *Editor) removeTarget(name string) (int, bool) {
	switch name {
	case "backspace":
		return max(e.cursor-1, 0), true
	case "delete":
		return min(e.cursor+1, len(e.text)), true
	case "ctrl+w", "alt+backspace":
		return e.wordLeft(), true
	case "alt+d", "ctrl+delete":
		return e.wordRight(), true
	case "ctrl+u":
		return e.lineStart(), true
	case "ctrl+k":
		return e.lineEnd(), true
	}

	return 0, false
}

// lineStart returns the place behind the line break before the cursor.
func (e *Editor) lineStart() int {
	i := e.cursor
	for i > 0 && !e.isBreak(i-1) {
		i--
	}

	return i
}

// lineEnd returns the place before the line break behind the cursor.
func (e *Editor) lineEnd() int {
	i := e.cursor
	for i < len(e.text) && !e.isBreak(i) {
		i++
	}

	return i
}

// isBreak reports whether cluster i ends a line.
func (e *Editor) isBreak(i int) bool {
	return e.multiline && e.text[i].raw == lineBreak
}

// isWord reports whether cluster i belongs to a word: it starts with a
// letter or a digit.
func (e *Editor) isWord(i int) bool {
	for _, r := range e.text[i].raw {
		return unicode.IsLetter(r) || unicode.IsDigit(r)
	}

	return false
}

// wordLeft returns the start of the word before the cursor.
func (e *Editor) wordLeft() int {
	i := e.cursor
	for i > 0 && !e.isWord(i-1) {
		i--
	}

	for i > 0 && e.isWord(i-1) {
		i--
	}

	return i
}

// wordRight returns the end of the word behind the cursor.
func (e *Editor) wordRight() int {
	i := e.cursor
	for i < len(e.text) && !e.isWord(i) {
		i++
	}

	for i < len(e.text) && e.isWord(i) {
		i++
	}

	return i
}

// vertical moves the cursor by delta lines and keeps its column as well as
// the other line allows.
func (e *Editor) vertical(delta int) {
	start := e.lineStart()
	if e.goal < 0 {
		e.goal = e.width(start, e.cursor)
	}

	switch {
	case delta < 0 && start > 0:
		e.cursor = start - 1
		start = e.lineStart()
	case delta > 0:
		end := e.lineEnd()
		if end == len(e.text) {
			return
		}

		start = end + 1

	default:
		return
	}

	i, col := start, 0
	for i < len(e.text) && !e.isBreak(i) && col+e.cellsOf(i) <= e.goal {
		col += e.cellsOf(i)
		i++
	}

	e.cursor = i
}

// cellsOf returns the width of cluster i as it is drawn.
func (e *Editor) cellsOf(i int) int {
	c := e.text[i]
	if e.mask != "" && c.raw != lineBreak {
		return e.cells(e.mask)
	}

	return c.cells
}

// shownOf returns cluster i as it is drawn.
func (e *Editor) shownOf(i int) string {
	c := e.text[i]
	if e.mask != "" && c.raw != lineBreak {
		return e.mask
	}

	return c.shown
}

// width returns the cells of the clusters from to to.
func (e *Editor) width(from, to int) int {
	n := 0
	for i := from; i < to; i++ {
		n += e.cellsOf(i)
	}

	return n
}

// Lines lays the text out for room cells and returns its lines as they are
// drawn, the line of the cursor and the cell of the cursor in that line.
// No line is wider than room, and the cursor cell is inside it: a line
// that is too wide shows the part around the cursor and scrolls with it.
// A room of 0 or less shows every line whole.
func (e *Editor) Lines(room int) (lines []string, line, col int) {
	start := 0

	for i := 0; i <= len(e.text); i++ {
		if i < len(e.text) && !e.isBreak(i) {
			continue
		}

		if start <= e.cursor && e.cursor <= i {
			line = len(lines)

			var shown string

			shown, col = e.cursorLine(start, i, room)
			lines = append(lines, shown)
		} else {
			lines = append(lines, e.draw(start, i, room))
		}

		start = i + 1
	}

	return lines, line, col
}

// cursorLine draws the clusters from start to end, the line of the cursor,
// in room cells, scrolled so that the cursor cell is shown.
func (e *Editor) cursorLine(start, end, room int) (shown string, col int) {
	if room <= 0 {
		return e.draw(start, end, 0), e.width(start, e.cursor)
	}

	e.scroll = min(max(e.scroll, start), e.cursor)

	// The cursor takes a cell of its own.
	for w := e.width(e.scroll, e.cursor); w > room-1; e.scroll++ {
		w -= e.cellsOf(e.scroll)
	}

	// Room that is free at the end goes back to the text before.
	for w := e.width(e.scroll, end); e.scroll > start && w+e.cellsOf(e.scroll-1) < room; e.scroll-- {
		w += e.cellsOf(e.scroll - 1)
	}

	return e.draw(e.scroll, end, room), e.width(e.scroll, e.cursor)
}

// draw returns the clusters from start to end as they are drawn, cut
// before the first that does not fit into room cells. A room of 0 or less
// cuts nothing.
func (e *Editor) draw(start, end, room int) string {
	var b strings.Builder

	used := 0

	for i := start; i < end; i++ {
		w := e.cellsOf(i)
		if room > 0 && used+w > room {
			break
		}

		used += w

		b.WriteString(e.shownOf(i))
	}

	return b.String()
}
