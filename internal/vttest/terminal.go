package vttest

import (
	"bytes"
	"errors"
	"fmt"
	"image/color"
	"io"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// Terminal is a virtual terminal for tests. Output written to it is
// interpreted by a terminal emulator, and a program under test reads key
// presses from it.
//
// Its methods are safe for concurrent use: a live printer may write from its
// own goroutine while the test inspects the screen.
type Terminal struct {
	mu     sync.Mutex
	emu    *cvt.Emulator
	out    bytes.Buffer
	raw    bool
	closed bool
	modes  map[ansi.Mode]bool
	frames []string
	in     input
}

// Cursor is the cursor position, 0-based, and whether the cursor is shown.
type Cursor struct {
	X, Y    int
	Visible bool
}

// String returns the cursor as "x,y visible" or "x,y hidden".
func (c Cursor) String() string {
	state := "hidden"
	if c.Visible {
		state = "visible"
	}

	return fmt.Sprintf("%d,%d %s", c.X, c.Y, state)
}

// errClosed is returned by writes after the test has finished.
var errClosed = errors.New("pterm: vttest terminal closed")

// NewTerminal returns a terminal of cols columns and rows rows that is closed
// when the test ends. The terminal translates "\n" to "\r\n" like a terminal
// device in its default mode; see [Terminal.SetRaw].
//
// Create the terminal inside the [testing/synctest] bubble that uses it.
func NewTerminal(t testing.TB, cols, rows int) *Terminal {
	t.Helper()

	vt := &Terminal{
		emu:   cvt.NewEmulator(cols, rows),
		modes: map[ansi.Mode]bool{},
		in:    input{wake: make(chan struct{}, 1)},
	}

	vt.emu.SetDefaultForegroundColor(color.RGBA{0xff, 0xff, 0xff, 0xff})
	vt.emu.SetDefaultBackgroundColor(color.RGBA{0x00, 0x00, 0x00, 0xff})
	vt.emu.SetCallbacks(cvt.Callbacks{
		EnableMode:  func(m ansi.Mode) { vt.modes[m] = true },
		DisableMode: func(m ansi.Mode) { delete(vt.modes, m) },
	})

	t.Cleanup(vt.close)

	return vt
}

func (vt *Terminal) close() {
	vt.mu.Lock()
	defer vt.mu.Unlock()

	if vt.closed {
		return
	}

	vt.closed = true
	vt.in.close()
	_ = vt.emu.Close() // closing the emulator only closes its reply pipe, which cannot fail
}

// Write interprets p as terminal output. It records p for [Terminal.Output],
// and replies the terminal sends to queries in p, such as a cursor position
// report, become input for [Terminal.Read].
func (vt *Terminal) Write(p []byte) (int, error) {
	vt.mu.Lock()
	defer vt.mu.Unlock()

	if vt.closed {
		return 0, errClosed
	}

	vt.out.Write(p)

	data := p
	if !vt.raw {
		data = bytes.ReplaceAll(p, []byte("\n"), []byte("\r\n"))
	}

	// The emulator only fails writes after Close, which vt.closed rules out.
	vt.in.push(splitKeys(vt.withReplies(func() { _, _ = vt.emu.Write(data) }))...)

	return len(p), nil
}

// replyEnd marks the end of the emulator's replies to one write. Replies
// never contain NUL, so it cannot occur inside one.
const replyEnd = "\x00vttest-end\x00"

// withReplies runs f and returns what the emulator answered meanwhile. The
// emulator writes replies to an unbuffered pipe and blocks until they are
// read, so a goroutine drains the pipe while f runs and exits at replyEnd.
func (vt *Terminal) withReplies(f func()) string {
	done := make(chan []byte, 1)

	go func() {
		var buf []byte

		chunk := make([]byte, 256)

		for {
			n, err := vt.emu.Read(chunk)
			buf = append(buf, chunk[:n]...)

			if bytes.HasSuffix(buf, []byte(replyEnd)) {
				done <- buf[:len(buf)-len(replyEnd)]
				return
			}

			if err != nil {
				done <- buf
				return
			}
		}
	}()

	f()

	_, _ = io.WriteString(vt.emu.InputPipe(), replyEnd) // the drain goroutine above reads it

	return string(<-done)
}

// SetRaw switches the translation of "\n" to "\r\n" off (raw) or on. A
// program that puts its terminal into raw mode with golang.org/x/term loses
// that translation too, so a bare "\n" then moves down without returning to
// the first column.
func (vt *Terminal) SetRaw(raw bool) {
	vt.mu.Lock()
	defer vt.mu.Unlock()

	vt.raw = raw
}

// SetColors sets the default foreground and background colors, which the
// terminal reports when a program queries them with OSC 10 and OSC 11. They
// are white on black unless set.
func (vt *Terminal) SetColors(fg, bg color.Color) {
	vt.mu.Lock()
	defer vt.mu.Unlock()

	vt.emu.SetDefaultForegroundColor(fg)
	vt.emu.SetDefaultBackgroundColor(bg)
}

// Resize changes the size of the terminal. Lines are cut at the new width,
// not reflowed.
func (vt *Terminal) Resize(cols, rows int) {
	vt.mu.Lock()
	defer vt.mu.Unlock()

	if vt.closed {
		return
	}

	vt.in.push(splitKeys(vt.withReplies(func() { vt.emu.Resize(cols, rows) }))...)
}

// Size returns the size of the terminal.
func (vt *Terminal) Size() (cols, rows int) {
	vt.mu.Lock()
	defer vt.mu.Unlock()

	return vt.emu.Width(), vt.emu.Height()
}

// Output returns every byte written to the terminal so far, before the
// newline translation.
func (vt *Terminal) Output() string {
	vt.mu.Lock()
	defer vt.mu.Unlock()

	return vt.out.String()
}

// Cursor returns the cursor position and visibility.
func (vt *Terminal) Cursor() Cursor {
	vt.mu.Lock()
	defer vt.mu.Unlock()

	return vt.cursor()
}

func (vt *Terminal) cursor() Cursor {
	pos := vt.emu.CursorPosition()
	return Cursor{X: pos.X, Y: pos.Y, Visible: !vt.emu.CursorHidden()}
}

// Screen returns the visible text of the screen. Trailing spaces and
// trailing empty lines are removed.
func (vt *Terminal) Screen() string {
	vt.mu.Lock()
	defer vt.mu.Unlock()

	return vt.screen(plainLine)
}

// StyledScreen returns the screen like [Terminal.Screen] with style runs
// marked inline. A run starts with its style in ‹› and ends with ‹›:
//
//	‹fg=#7ee08a bold›✔‹› Saved  ‹fg=#6c7387›2 files‹›
//
// Colors are written as #rrggbb for 24-bit colors, as a number for the
// 256-color palette and as a name such as red or bright-blue for the 16 basic
// colors. Attributes are bold, faint, italic, blink, rapid-blink, reverse,
// conceal, strike and underline, with ul= for the underline color and
// link= for an OSC 8 hyperlink. On a blank cell only the styles a user can
// see on it are kept (background, reverse, underline, strike and link), so
// where a printer resets its style around a space does not matter.
func (vt *Terminal) StyledScreen() string {
	vt.mu.Lock()
	defer vt.mu.Unlock()

	return vt.screen(styledLine)
}

// Scrollback returns the lines that scrolled off the top of the screen,
// oldest first, formatted like [Terminal.Screen].
func (vt *Terminal) Scrollback() string {
	vt.mu.Lock()
	defer vt.mu.Unlock()

	return vt.scrollback()
}

func (vt *Terminal) scrollback() string {
	sb := vt.emu.Scrollback()
	if sb == nil {
		return ""
	}

	lines := make([]string, sb.Len())
	for i := range lines {
		lines[i] = plainLine(sb.Line(i))
	}

	return strings.Join(lines, "\n")
}

func (vt *Terminal) screen(format func(uv.Line) string) string {
	w, h := vt.emu.Width(), vt.emu.Height()
	lines := make([]string, h)

	for y := range h {
		row := make(uv.Line, w)
		for x := range w {
			if c := vt.emu.CellAt(x, y); c != nil {
				row[x] = *c
			}
		}

		lines[y] = format(row)
	}

	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	return strings.Join(lines, "\n")
}

// Snapshot returns the scrollback, the screen and the cursor in one text,
// ready for [Golden]:
//
//	── scrollback ──
//	earlier output
//	── screen 40x5 · cursor 0,1 visible ──
//	✔ Saved
func (vt *Terminal) Snapshot() string {
	vt.mu.Lock()
	defer vt.mu.Unlock()

	var b strings.Builder

	if sb := vt.scrollback(); sb != "" {
		b.WriteString("── scrollback ──\n")
		b.WriteString(sb)
		b.WriteByte('\n')
	}

	fmt.Fprintf(&b, "── screen %dx%d · cursor %s ──\n", vt.emu.Width(), vt.emu.Height(), vt.cursor())
	b.WriteString(vt.screen(plainLine))

	return b.String()
}

// Frame records the screen and cursor under label. [Terminal.Frames] returns
// every recorded frame, so a live test can golden the marked steps of an
// animation in one file.
func (vt *Terminal) Frame(label string) {
	vt.mu.Lock()
	defer vt.mu.Unlock()

	vt.frames = append(vt.frames, fmt.Sprintf("── %s · cursor %s ──\n%s", label, vt.cursor(), vt.screen(plainLine)))
}

// Frames returns the frames recorded with [Terminal.Frame], in order.
func (vt *Terminal) Frames() string {
	vt.mu.Lock()
	defer vt.mu.Unlock()

	return strings.Join(vt.frames, "\n")
}

// Read reads key presses sent with [Terminal.Send] or [Terminal.Queue] and the terminal's replies
// to queries. Each key press is returned by its own Read, a paste as one.
// Read blocks until input arrives and returns [io.EOF] after
// [Terminal.CloseInput] or the end of the test.
func (vt *Terminal) Read(p []byte) (int, error) {
	return vt.in.read(p)
}

// Send queues key presses like [Terminal.Queue] and then waits until every
// other goroutine of the [testing/synctest] bubble is blocked, which is when
// the program has handled the keys and redrawn, so the test can check the
// screen next. Send must be called from the bubble's root goroutine;
// synctest.Wait panics anywhere else.
func (vt *Terminal) Send(keys ...Keys) {
	vt.Queue(keys...)
	synctest.Wait()
}

// Queue queues key presses for the program reading from the terminal and
// returns at once. Tests outside a synctest bubble queue all keys, call
// [Terminal.CloseInput] and then run the program to the end.
//
// Cursor keys switch to their application form (ESC O A) while the program
// has enabled it, and a [Paste] loses its bracketed paste markers while the
// program has not enabled bracketed paste, as on a real terminal.
func (vt *Terminal) Queue(keys ...Keys) {
	vt.mu.Lock()

	var chunks []string

	for _, k := range keys {
		for _, c := range splitKeys(string(k)) {
			chunks = append(chunks, vt.encode(c))
		}
	}

	vt.mu.Unlock()

	vt.in.push(chunks...)
}

// encode adapts one key press to the terminal modes the program has set.
func (vt *Terminal) encode(key string) string {
	if vt.modes[ansi.ModeCursorKeys] && len(key) == 3 && strings.HasPrefix(key, "\x1b[") && strings.IndexByte("ABCDHF", key[2]) >= 0 {
		return "\x1bO" + key[2:]
	}

	if !vt.modes[ansi.ModeBracketedPaste] && strings.HasPrefix(key, pasteStart) {
		return strings.TrimSuffix(strings.TrimPrefix(key, pasteStart), pasteEnd)
	}

	return key
}

// CloseInput makes [Terminal.Read] return [io.EOF] once the queued input is
// read, like a closed stdin.
func (vt *Terminal) CloseInput() {
	vt.in.close()
}

// input is a queue of key presses. Readers block on wake, a channel, because
// synctest only counts a goroutine blocked on a channel as idle.
type input struct {
	mu     sync.Mutex
	chunks []string
	closed bool
	wake   chan struct{}
}

func (in *input) push(chunks ...string) {
	in.mu.Lock()
	defer in.mu.Unlock()

	if in.closed || len(chunks) == 0 {
		return
	}

	in.chunks = append(in.chunks, chunks...)

	select {
	case in.wake <- struct{}{}:
	default:
	}
}

func (in *input) close() {
	in.mu.Lock()
	defer in.mu.Unlock()

	if in.closed {
		return
	}

	in.closed = true
	close(in.wake)
}

func (in *input) read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}

	for {
		in.mu.Lock()

		if len(in.chunks) > 0 {
			n := copy(p, in.chunks[0])
			if n < len(in.chunks[0]) {
				in.chunks[0] = in.chunks[0][n:]
			} else {
				in.chunks = in.chunks[1:]
			}

			in.mu.Unlock()

			return n, nil
		}

		closed := in.closed
		in.mu.Unlock()

		if closed {
			return 0, io.EOF
		}

		<-in.wake
	}
}
