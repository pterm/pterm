package screen

import (
	"bytes"
	"io"
	"regexp"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"charm.land/cvt"

	"github.com/pterm/pterm/internal/vttest"
)

// vt is a virtual terminal to run the screen against. Tests read the
// result from the emulated screen and scrollback instead of the byte stream.
type vt struct {
	mu     sync.Mutex
	emu    *cvt.Emulator
	cols   int
	rows   int
	raw    bool     // the terminal is in raw mode: a line feed does not return the carriage
	writes [][]byte // every Write call, as received

	// resized holds one pending size change for the watcher of the screen.
	resized chan struct{}
}

func newVT(cols, rows int) *vt {
	emu := cvt.NewEmulator(cols, rows)
	emu.SetScrollbackSize(1 << 20)

	return &vt{emu: emu, cols: cols, rows: rows, resized: make(chan struct{}, 1)}
}

func (v *vt) Write(p []byte) (int, error) {
	v.mu.Lock()
	defer v.mu.Unlock()

	v.writes = append(v.writes, bytes.Clone(p))

	data := p
	if !v.raw {
		// What the line discipline of a terminal in cooked mode does.
		data = bytes.ReplaceAll(p, []byte("\n"), []byte("\r\n"))
	}

	if _, err := v.emu.Write(data); err != nil {
		return 0, err
	}

	return len(p), nil
}

// config returns a live Config for the terminal.
func (v *vt) config() Config {
	return Config{
		Live:  true,
		Same:  sameVT,
		Size:  v.size,
		Rows:  testRows,
		Wrap:  testWrap,
		Width: testWidth,
		WatchSize: func() (func(<-chan struct{}) bool, func()) {
			wait := func(quit <-chan struct{}) bool {
				select {
				case <-v.resized:
					return true
				case <-quit:
					return false
				}
			}

			return wait, func() {}
		},
	}
}

// alias is a second writer value for the terminal, like standard error next
// to standard output.
type alias struct{ *vt }

// gated is a second writer value for the terminal whose first write waits
// until the test opens the gate.
type gated struct {
	*vt

	once    sync.Once
	entered chan struct{} // closed when the first write has started
	gate    chan struct{}
}

func (g *gated) Write(p []byte) (int, error) {
	g.once.Do(func() {
		close(g.entered)
		<-g.gate
	})

	return g.vt.Write(p)
}

// sameVT stands in for the terminal comparison of the term package.
func sameVT(a, b io.Writer) bool {
	base := func(w io.Writer) *vt {
		switch w := w.(type) {
		case *vt:
			return w
		case alias:
			return w.vt
		case *gated:
			return w.vt
		}

		return nil
	}

	return base(a) != nil && base(a) == base(b)
}

func (v *vt) size() (cols, rows int) {
	v.mu.Lock()
	defer v.mu.Unlock()

	return v.cols, v.rows
}

// resize changes the size of the terminal and wakes the watcher.
func (v *vt) resize(cols, rows int) {
	v.mu.Lock()
	v.cols, v.rows = cols, rows
	v.emu.Resize(cols, rows)
	v.mu.Unlock()

	select {
	case v.resized <- struct{}{}:
	default:
	}
}

// text returns everything the terminal holds: scrollback, then the screen.
func (v *vt) text() string {
	v.mu.Lock()
	defer v.mu.Unlock()

	scrollback := v.emu.Scrollback().Lines()
	rows := make([]string, 0, len(scrollback)+v.rows)

	for _, line := range scrollback {
		rows = append(rows, line.String())
	}

	rows = append(rows, strings.Split(v.emu.String(), "\n")...)

	return trimRows(rows)
}

func (v *vt) cursorHidden() bool {
	v.mu.Lock()
	defer v.mu.Unlock()

	return v.emu.CursorHidden()
}

// cursor returns the column and row of the cursor on the screen.
func (v *vt) cursor() (x, y int) {
	v.mu.Lock()
	defer v.mu.Unlock()

	pos := v.emu.CursorPosition()

	return pos.X, pos.Y
}

// cursorInText returns the column of the cursor and its row among the rows
// that text and painted return.
func (v *vt) cursorInText() (x, y int) {
	v.mu.Lock()
	defer v.mu.Unlock()

	pos := v.emu.CursorPosition()

	return pos.X, v.emu.ScrollbackLen() + pos.Y
}

// painted returns everything the terminal holds, like text, in the notation
// of [painted]: a cell in a style or a hyperlink shows as another rune than
// the same character without.
func (v *vt) painted() string {
	v.mu.Lock()
	defer v.mu.Unlock()

	scrollback := v.emu.Scrollback()
	rows := make([]string, 0, scrollback.Len()+v.rows)

	for y := range scrollback.Len() + v.rows {
		var b strings.Builder

		for x := range v.cols {
			c := scrollback.CellAt(x, y)
			if y >= scrollback.Len() {
				c = v.emu.CellAt(x, y-scrollback.Len())
			}

			if c == nil || c.Content == "" {
				b.WriteByte(' ')

				continue
			}

			r, _ := utf8.DecodeRuneInString(c.Content)
			b.WriteRune(painted(r, !c.Style.IsZero(), c.Link.URL != ""))
		}

		rows = append(rows, b.String())
	}

	return trimRows(rows)
}

func (v *vt) writeCount() int {
	v.mu.Lock()
	defer v.mu.Unlock()

	return len(v.writes)
}

func trimRows(rows []string) string {
	for i, row := range rows {
		rows[i] = strings.TrimRight(row, " ")
	}

	for len(rows) > 0 && rows[len(rows)-1] == "" {
		rows = rows[:len(rows)-1]
	}

	return strings.Join(rows, "\n")
}

// escapes matches the sequences that take no cell: control sequences and
// hyperlinks.
var escapes = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]|\x1b\]8;[^\x07\x1b]*(?:\x07|\x1b\\)`)

// testWidth stands in for the width function of the layout package. The
// tests use characters that take one cell each.
func testWidth(s string) int {
	return utf8.RuneCountInString(escapes.ReplaceAllString(s, ""))
}

// testRows stands in for the row count of the layout package.
func testRows(line string, cols int) int {
	return max((testWidth(line)+cols-1)/cols, 1)
}

// testWrap stands in for the wrap function of the layout package: it cuts
// line after every cols cells, and like that function it ends the styles
// and the hyperlink that a piece leaves open and opens them again in the
// next piece.
func testWrap(line string, cols int) string {
	var (
		b         strings.Builder
		sgr, link string
		cells     int
	)

	for line != "" {
		if seq := escapes.FindString(line); seq != "" && strings.HasPrefix(line, seq) {
			switch {
			case seq == "\x1b[0m" || seq == "\x1b[m":
				sgr = ""
			case strings.HasSuffix(seq, "m"):
				sgr += seq
			case seq == seqCloseLink:
				link = ""
			case strings.HasPrefix(seq, seqLink):
				link = seq
			}

			b.WriteString(seq)

			line = line[len(seq):]

			continue
		}

		if cells == cols {
			b.WriteString(closing(sgr, link))
			b.WriteByte('\n')
			b.WriteString(link + sgr)

			cells = 0
		}

		_, n := utf8.DecodeRuneInString(line)
		b.WriteString(line[:n])

		line = line[n:]
		cells++
	}

	b.WriteString(closing(sgr, link))

	return b.String()
}

// closing returns the sequences that end the open attributes sgr and the
// open hyperlink link.
func closing(sgr, link string) string {
	var s string
	if sgr != "" {
		s = seqResetStyle
	}

	if link != "" {
		s += seqCloseLink
	}

	return s
}

// unsafe matches what testSanitize removes: control sequences other than
// those for styles, and control characters other than the line feed and the
// escape character.
var unsafe = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-ln-z]|[\x00-\x09\x0b-\x1a\x1c-\x1f\x7f]`)

// testSanitize stands in for the sanitizer of the layout package.
func testSanitize(text string) string {
	return unsafe.ReplaceAllString(text, "")
}

// wrapPieces cuts line after every cols cells. It knows nothing about
// escape sequences.
func wrapPieces(line string, cols int) []string {
	r := []rune(line)
	pieces := make([]string, 0, len(r)/cols+1)

	for len(r) > cols {
		pieces = append(pieces, string(r[:cols]))
		r = r[cols:]
	}

	return append(pieces, string(r))
}

// wrapRows returns the rows a terminal of the given width shows for lines,
// without trailing spaces like the rows that vt reports.
func wrapRows(cols int, lines ...string) []string {
	var rows []string

	for _, line := range lines {
		r := []rune(line)
		for len(r) > cols {
			rows = append(rows, strings.TrimRight(string(r[:cols]), " "))
			r = r[cols:]
		}

		rows = append(rows, strings.TrimRight(string(r), " "))
	}

	return rows
}

// openScreens returns the number of screens with open regions or pushed
// decorators.
func openScreens() int {
	registry.Lock()
	defer registry.Unlock()

	return len(registry.held)
}

// safeBuffer is a bytes.Buffer for writers on several goroutines.
type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}

// styled returns the screen of the terminal with its style runs marked, as
// [vttest.Terminal.StyledScreen] writes them. It replays the output, so the
// terminal must not have been resized.
func (v *vt) styled(t *testing.T) string {
	t.Helper()

	v.mu.Lock()
	defer v.mu.Unlock()

	term := vttest.NewTerminal(t, v.cols, v.rows)
	term.SetRaw(v.raw)

	for _, p := range v.writes {
		if _, err := term.Write(p); err != nil {
			t.Fatal(err)
		}
	}

	return term.StyledScreen()
}
