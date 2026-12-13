package screen

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"unicode/utf8"
)

// TestRandomOperations runs random sequences of writes, region updates,
// closes and decorator changes against a virtual terminal. After every step
// the terminal must show what a simple model of the screen expects: the
// text of every cell, the style it is in, and where the cursor is.
func TestRandomOperations(t *testing.T) {
	seeds := uint64(300)
	if testing.Short() {
		seeds = 40
	}

	for seed := range seeds {
		t.Run(fmt.Sprintf("seed=%d", seed), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { runRandomOperations(t, seed) })
		})
	}
}

func runRandomOperations(t *testing.T, seed uint64) {
	t.Helper()

	rng := rand.New(rand.NewPCG(seed, 1)) //nolint:gosec // a seeded generator makes failures repeatable

	cols := []int{7, 12, 20, 33}[rng.IntN(4)]
	rows := []int{5, 8, 40}[rng.IntN(3)]

	v := newVT(cols, rows)

	cfg := v.config()
	cfg.Sanitize = testSanitize

	w := NewWriter(v, cfg)
	second := NewWriter(alias{v}, cfg)

	m := &model{cols: cols, rows: rows}

	var (
		regions []*Region
		pops    []func()
		log     []string
	)

	// Whatever happens, nothing may stay open: a leftover goroutine would
	// bring the bubble down and hide the actual failure.
	defer func() {
		for _, r := range regions {
			r.Erase()
		}

		for _, pop := range pops {
			pop()
		}
	}()

	// output returns lines of normal output, some of which change the style
	// that the output is in.
	output := func(maxLines int) string {
		lines := make([]string, 1+rng.IntN(maxLines))
		for i := range lines {
			lines[i] = spiced(rng, randomLine(rng, cols), styleChanges)
		}

		return strings.Join(lines, "\n")
	}

	// text returns lines for an entry or a region. They may hold styles,
	// and control characters that must not reach the terminal.
	text := func(maxLines int) string {
		lines := make([]string, 1+rng.IntN(maxLines))
		for i := range lines {
			lines[i] = spiced(rng, randomLine(rng, cols), contentExtras)
		}

		return strings.Join(lines, "\n")
	}

	mark := func() string {
		switch rng.IntN(6) {
		case 0:
			return "* "
		case 1:
			return "\a*\x1b[3A "
		}

		return ""
	}

	const steps = 60

	for step := range steps {
		var op string

		switch k := rng.IntN(20); {
		case k < 4:
			s := output(2)
			op = fmt.Sprintf("Write(%q)", s+"\n")

			fmt.Fprintln(w, s)
			m.write(s + "\n")

		case k < 5:
			s := output(1)
			op = fmt.Sprintf("second stream Write(%q)", s+"\n")

			fmt.Fprintln(second, s)
			m.write(s + "\n")

		case k < 7:
			s := spiced(rng, randomLine(rng, cols), styleChanges)
			op = fmt.Sprintf("Write(%q)", s)

			fmt.Fprint(w, s)
			m.write(s)

		case k < 8:
			mk, s := mark(), text(2)
			op = fmt.Sprintf("WriteEntry(%q, %q)", mk, s)

			if err := w.WriteEntry(Content{Mark: mk, Text: s}); err != nil {
				t.Fatal(err)
			}

			m.entry(mk, s)

		case k < 10 && len(regions) < 4:
			tail := rng.IntN(3) == 0
			op = fmt.Sprintf("Open(tail %v)", tail)

			regions = append(regions, w.Open(Options{Tail: tail}))

			m.open(tail)

		case k < 14 && len(regions) > 0:
			i := rng.IntN(len(regions))
			mk, s := mark(), ""

			if rng.IntN(6) > 0 {
				s = text(4)
			}

			// A cell for the cursor, now and then one outside of the text.
			var cursor *Cell
			if rng.IntN(3) == 0 {
				cursor = &Cell{Line: rng.IntN(6) - 1, Col: rng.IntN(cols+4) - 2}
				op = fmt.Sprintf("region %d Set(%q, %q, cursor %+v)", i, mk, s, *cursor)
			} else {
				op = fmt.Sprintf("region %d Set(%q, %q)", i, mk, s)
			}

			regions[i].Set(Content{Mark: mk, Text: s, Cursor: cursor})
			m.regions[i] = m.content(mk, s, cursor, m.regions[i].tail)

		case k < 15 && len(regions) > 0:
			i := rng.IntN(len(regions))
			op = fmt.Sprintf("region %d SetFunc(bar)", i)

			regions[i].SetFunc(func(size Size) Content { return Text(strings.Repeat("=", size.Cols)) })
			m.regions[i] = content{bar: true, tail: m.regions[i].tail}

		case k < 16 && len(regions) > 0:
			i := rng.IntN(len(regions))
			mk, s := mark(), text(3)
			op = fmt.Sprintf("region %d Finish(%q, %q)", i, mk, s)

			regions[i].Finish(Content{Mark: mk, Text: s})
			regions = slices.Delete(regions, i, i+1)
			m.finish(i, mk, s)

		case k < 17 && len(regions) > 0:
			i := rng.IntN(len(regions))
			op = fmt.Sprintf("region %d Erase", i)

			regions[i].Erase()
			regions = slices.Delete(regions, i, i+1)
			m.erase(i)

		case k < 18 && len(pops) < 2:
			d := modelDecorators[rng.IntN(len(modelDecorators))]
			op = fmt.Sprintf("Push(%q)", d.Prefix)

			pops = append(pops, w.Push(d))
			m.push(d)

		case k < 19 && len(pops) > 0:
			i := rng.IntN(len(pops))
			op = fmt.Sprintf("pop decorator %d", i)

			pops[i]()
			pops = slices.Delete(pops, i, i+1)
			m.pop(i)

		default:
			op = "nothing"
		}

		log = append(log, op)

		// Some steps follow each other at once, so that updates meet a
		// frame that is still waiting for its slot.
		if step < steps-1 && rng.IntN(3) == 0 {
			continue
		}

		synctest.Sleep(3 * DefaultFrameInterval)

		wantRows, wantCursor := m.screen()

		if got, want := v.painted(), trimRows(wantRows); got != want {
			t.Errorf("seed %d, %dx%d terminal, step %d: cells after\n\t%s\n= %q; want %q",
				seed, cols, rows, step, strings.Join(log, "\n\t"), got, want)

			return
		}

		if wantCursor == nil {
			if got, want := v.cursorHidden(), len(regions) > 0; got != want {
				t.Errorf("seed %d, step %d: cursor hidden after\n\t%s\n= %v; want %v",
					seed, step, strings.Join(log, "\n\t"), got, want)

				return
			}

			continue
		}

		if x, y := v.cursorInText(); x != wantCursor.col || y != wantCursor.line || v.cursorHidden() {
			t.Errorf("seed %d, %dx%d terminal, step %d: cursor after\n\t%s\n= column %d of row %d, hidden %v; want column %d of row %d, showing",
				seed, cols, rows, step, strings.Join(log, "\n\t"), x, y, v.cursorHidden(), wantCursor.col, wantCursor.line)

			return
		}
	}
}

// randomLine returns a line that takes between no cell and a bit more than
// two rows of the terminal.
func randomLine(rng *rand.Rand, cols int) string {
	const letters = "abcdefghijklmnopqrstuvwxyz    "

	var n int

	switch rng.IntN(5) {
	case 0:
		n = cols
	case 1:
		n = rng.IntN(cols*5/2 + 1)
	default:
		n = rng.IntN(cols + 1)
	}

	b := make([]byte, n)
	for i := range b {
		b[i] = letters[rng.IntN(len(letters))]
	}

	return string(b)
}

// The escape sequences of the random text. The model knows these by heart
// and nothing else about escape sequences.
const (
	setBold   = "\x1b[1m"
	setColor  = "\x1b[4;38;5;0;1m"
	resetZero = "\x1b[0m"
	resetBare = "\x1b[m"
	linkStart = "\x1b]8;;https://example.com\x1b\\"
	linkEnd   = "\x1b]8;;\x1b\\"
)

// styleChanges change the style of the text behind them.
var styleChanges = []string{setBold, setColor, resetZero, resetBare, linkStart, linkEnd}

// hostile is what a program may pass on from its input without
// knowing. None of it may reach the terminal from content.
var hostile = []string{"\x1b[2J", "\x1b[3A", "\x1b[?25h", "\x1b[5G", "\r", "\a", "\b"}

// contentExtras are the sequences in the text of entries and regions.
var contentExtras = slices.Concat(styleChanges, hostile)

// spiced returns line with sequences between some of its characters. Two of
// three lines stay as they are.
func spiced(rng *rand.Rand, line string, extras []string) string {
	if rng.IntN(3) > 0 {
		return line
	}

	var b strings.Builder

	for i := 0; i <= len(line); i++ {
		if rng.IntN(8) == 0 {
			b.WriteString(extras[rng.IntN(len(extras))])
		}

		if i < len(line) {
			b.WriteByte(line[i])
		}
	}

	return b.String()
}

// modelDecorators are the decorators the random operations push: one that
// takes marks into its prefix and one that does not.
var modelDecorators = []Decorator{
	{Prefix: "| ", Mark: func(mark string) string { return strings.TrimSpace(mark) + " " }},
	{Prefix: "> "},
}

// pen is the style that text is written in: with any text attribute or
// color, inside a hyperlink, both or neither.
type pen struct {
	styled, link bool
}

// paint returns text in the notation of the model: one rune for every cell,
// which names the character of the cell and the style it is in. Characters
// in no style stand for themselves. The style changes in text move the pen
// and leave no rune behind.
func (p *pen) paint(text string) string {
	var b strings.Builder

	for text != "" {
		change := ""

		for _, t := range styleChanges {
			if strings.HasPrefix(text, t) {
				change = t

				break
			}
		}

		switch change {
		case setBold, setColor:
			p.styled = true
		case resetZero, resetBare:
			p.styled = false
		case linkStart:
			p.link = true
		case linkEnd:
			p.link = false
		default:
			r, n := utf8.DecodeRuneInString(text)
			b.WriteRune(painted(r, p.styled, p.link))

			text = text[n:]
		}

		text = text[len(change):]
	}

	return b.String()
}

// painted returns the rune that stands for r in the given style. A rune
// from the private use area prints as \ueKXX: XX is the code of r, and K
// is 1 for a style, 2 for a hyperlink and 3 for both.
func painted(r rune, styled, link bool) rune {
	k := rune(0)
	if styled {
		k++
	}

	if link {
		k += 2
	}

	if k == 0 || r == '\n' {
		return r
	}

	return 0xe000 + k<<8 + r
}

// clean returns text without the hostile sequences.
func clean(text string) string {
	for _, seq := range hostile {
		text = strings.ReplaceAll(text, seq, "")
	}

	return text
}

// content is what a region of the model shows.
type content struct {
	// mark and text are sanitized, and text is painted. shows is false for
	// content that takes no row.
	mark, text string
	shows      bool

	// cursor is the cell that the content wants the cursor in.
	cursor *Cell

	// bar stands for a view that fills the width it is given.
	bar bool

	// tail is the Options.Tail of the region.
	tail bool
}

// point is a place on the terminal or in a list of lines: a line or row,
// and the column in it.
type point struct {
	line, col int
}

// model predicts the rows of a terminal behind a screen. It works on whole
// lines and never moves a cursor, so it shares no logic with the frames of
// the screen.
type model struct {
	cols, rows int

	// done are the rows that scrolled past the regions.
	done []string

	// tail is an unfinished line that is visible at the end of the output,
	// held one that waits invisibly for its newline. shown is an unfinished
	// line that the decorators as they are started, visible with their
	// prefixes, which the next write goes on.
	tail, held, shown string

	// pen is the style of the normal output.
	pen pen

	regions []content
	decos   []Decorator
}

// holding reports whether an unfinished line has to wait.
func (m *model) holding() bool {
	return len(m.regions) > 0
}

// content returns what a region shows for the given content.
func (m *model) content(mark, text string, cursor *Cell, tail bool) content {
	// Content starts in no style, whatever the output around it is in.
	var p pen

	return content{
		mark:   clean(mark),
		text:   p.paint(clean(text)),
		shows:  mark != "" || text != "",
		cursor: cursor,
		tail:   tail,
	}
}

// lines returns the lines of an entry under the current decorators. text is
// painted.
func (m *model) lines(mark, text string) []string {
	lines, _ := m.layout(mark, text, nil)

	return lines
}

// layout returns the lines of an entry or a region under the current
// decorators, and the place in them of the cell that cursor names.
func (m *model) layout(mark, text string, cursor *Cell) (out []string, at *point) {
	first, rest := mark, strings.Repeat(" ", len(mark))

	for i, d := range slices.Backward(m.decos) {
		if i == len(m.decos)-1 && mark != "" && d.Mark != nil {
			first, rest = d.Mark(mark), d.Prefix
		} else {
			first, rest = d.Prefix+first, d.Prefix+rest
		}
	}

	// One newline at the end of an entry only ends its last line.
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")

	// A cell outside of the text counts as the nearest one inside. The
	// cell behind the last character of a line is inside.
	var line, col int
	if cursor != nil {
		line = min(max(cursor.Line, 0), len(lines)-1)
		col = min(max(cursor.Col, 0), utf8.RuneCountInString(lines[line]))
	}

	for i, text := range lines {
		pieces, width := []string{text}, 0
		if len(m.decos) > 0 {
			width = max(m.cols-len(rest), 1)
			pieces = wrapPieces(text, width)
		}

		if cursor != nil && i == line {
			// A piece ends with the cell behind its last character.
			piece := 0
			if width > 0 && col > 0 {
				piece = (col - 1) / width
			}

			gutter := rest
			if i == 0 && piece == 0 {
				gutter = first
			}

			at = &point{line: len(out) + piece, col: len(gutter) + col - piece*width}
		}

		for j, piece := range pieces {
			gutter := rest
			if i == 0 && j == 0 {
				gutter = first
			}

			if piece == "" {
				gutter = strings.TrimRight(gutter, " ")
			}

			out = append(out, gutter+piece)
		}
	}

	return out, at
}

// print adds lines to the rows that scrolled past the regions.
func (m *model) print(lines ...string) {
	m.done = append(m.done, wrapRows(m.cols, lines...)...)
}

// endTail finishes the visible unfinished line, as the screen does before
// it prints anything that needs a line of its own.
func (m *model) endTail() {
	if m.tail != "" {
		m.print(m.tail)
		m.tail = ""
	}

	if m.shown != "" {
		m.print(m.lines("", m.shown)...)
		m.shown = ""
	}
}

// redecorate leaves the decorated unfinished line where it is, as a line
// that the next decorators do not go on.
func (m *model) redecorate() {
	if m.shown != "" {
		lines := m.lines("", m.shown)
		m.print(lines[:len(lines)-1]...)
		m.tail, m.shown = lines[len(lines)-1], ""
	}
}

func (m *model) write(s string) {
	s = m.pen.paint(s)

	if !m.holding() && len(m.decos) > 0 {
		if s == "" {
			return
		}

		if m.shown == "" {
			m.endTail()
		}

		parts := strings.Split(m.shown+s, "\n")
		for _, line := range parts[:len(parts)-1] {
			m.print(m.lines("", line)...)
		}

		m.shown = parts[len(parts)-1]

		return
	}

	if !m.holding() {
		parts := strings.Split(m.tail+s, "\n")
		m.print(parts[:len(parts)-1]...)
		m.tail = parts[len(parts)-1]

		return
	}

	parts := strings.Split(m.held+s, "\n")
	m.held = parts[len(parts)-1]

	if len(parts) == 1 {
		return
	}

	m.endTail()

	for _, line := range parts[:len(parts)-1] {
		m.print(m.lines("", line)...)
	}
}

func (m *model) entry(mark, text string) {
	m.endTail()

	if m.held != "" {
		m.print(m.lines("", m.held)...)
		m.held = ""
	}

	c := m.content(mark, text, nil, false)
	m.print(m.lines(c.mark, c.text)...)
}

func (m *model) open(tail bool) {
	if len(m.regions) == 0 {
		m.endTail()
	}

	m.regions = append(m.regions, content{tail: tail})
}

func (m *model) finish(i int, mark, text string) {
	m.regions = slices.Delete(m.regions, i, i+1)

	// Final content without a mark and without text is none.
	if mark != "" || text != "" {
		m.entry(mark, text)
	}

	m.release()
}

func (m *model) erase(i int) {
	m.regions = slices.Delete(m.regions, i, i+1)
	m.release()
}

func (m *model) push(d Decorator) {
	m.redecorate()
	m.decos = append(m.decos, d)
}

func (m *model) pop(i int) {
	m.redecorate()
	m.decos = slices.Delete(m.decos, i, i+1)
}

// release shows the held line when the last region is gone, with the
// prefixes of the decorators.
func (m *model) release() {
	if m.holding() || m.held == "" {
		return
	}

	if len(m.decos) > 0 {
		m.shown = m.held
	} else {
		m.tail = m.held
	}

	m.held = ""
}

// screen returns the rows the terminal should hold, and the place among
// them where the cursor should show. Without a place the cursor rests where
// the screen likes, hidden while regions are open.
func (m *model) screen() (rows []string, cursor *point) {
	rows = slices.Clone(m.done)

	usable := m.cols
	for _, d := range m.decos {
		usable -= len(d.Prefix)
	}

	// block is a region that shows something: its lines, the rows they
	// need, and the place of the cursor in the lines.
	type block struct {
		lines []string
		need  int
		tail  bool
		at    *point
	}

	blocks := make([]block, 0, len(m.regions))
	total := 0

	for _, r := range m.regions {
		b := block{tail: r.tail}

		switch {
		case r.bar:
			b.lines = m.lines("", strings.Repeat("=", max(usable, 1)))
		case r.shows:
			b.lines, b.at = m.layout(r.mark, r.text, r.cursor)
		default:
			continue
		}

		b.need = len(wrapRows(m.cols, b.lines...))
		total += b.need

		blocks = append(blocks, b)
	}

	// Regions that are taller than the terminal share its rows: the tallest
	// gives up one row at a time until they fit or all are down to one row.
	share := make([]int, len(blocks))
	for i, b := range blocks {
		share[i] = b.need
	}

	for total > m.rows {
		tallest := slices.Index(share, slices.Max(share))
		if share[tallest] == 1 {
			break
		}

		share[tallest]--
		total--
	}

	// More regions than rows: the first ones do not show.
	for i := 0; total > m.rows; i++ {
		total -= share[i]
		share[i] = 0
	}

	for i, b := range blocks {
		shown, from := m.clip(b.lines, b.tail, share[i])

		// The youngest region that asks for the cursor has it, unless the
		// line it wants it on is cut away.
		if b.at != nil {
			if j := slices.Index(from, b.at.line); j >= 0 {
				row, col := b.at.col/m.cols, b.at.col%m.cols

				// Behind a line that fills its last row there is no cell
				// on that row. The cursor shows on the last one.
				if n := utf8.RuneCountInString(shown[j]); n > 0 && n%m.cols == 0 && b.at.col == n {
					row, col = row-1, m.cols-1
				}

				cursor = &point{line: len(rows) + len(wrapRows(m.cols, shown[:j]...)) + row, col: col}
			}
		}

		rows = append(rows, wrapRows(m.cols, shown...)...)
	}

	if m.tail != "" {
		rows = append(rows, wrapRows(m.cols, m.tail)...)
	}

	if m.shown != "" {
		rows = append(rows, wrapRows(m.cols, m.lines("", m.shown)...)...)
	}

	return rows, cursor
}

// clip returns the lines that show of a region that gets limit rows: all of
// its lines if they fit, and otherwise lines from one end, as many as fit
// with a marker for the rest. from names the line of the region that each
// shown line is, -1 for a line of the marker.
func (m *model) clip(lines []string, tail bool, limit int) (shown []string, from []int) {
	fits := func(lines []string) bool { return len(wrapRows(m.cols, lines...)) <= limit }

	numbers := make([]int, len(lines))
	for i := range numbers {
		numbers[i] = i
	}

	if fits(lines) {
		return lines, numbers
	}

	kept := func(k int) ([]string, []int) {
		if tail {
			return lines[len(lines)-k:], numbers[len(lines)-k:]
		}

		return lines[:k], numbers[:k]
	}

	marker := func(hidden int) ([]string, []int) {
		text := fmt.Sprintf("... %d more lines", hidden)
		if hidden == 1 {
			text = "... 1 more line"
		}

		mark := m.lines("", text)

		return mark, slices.Repeat([]int{-1}, len(mark))
	}

	for k := len(lines) - 1; k >= 1; k-- {
		keptLines, keptFrom := kept(k)
		markLines, markFrom := marker(len(lines) - k)

		shown, from = slices.Concat(keptLines, markLines), slices.Concat(keptFrom, markFrom)
		if tail {
			shown, from = slices.Concat(markLines, keptLines), slices.Concat(markFrom, keptFrom)
		}

		if fits(shown) {
			return shown, from
		}
	}

	// Too few rows for a line and the marker: one line if it fits, the
	// marker if that fits, nothing otherwise.
	if shown, from = kept(1); fits(shown) {
		return shown, from
	}

	if shown, from = marker(len(lines)); fits(shown) {
		return shown, from
	}

	return nil, nil
}
