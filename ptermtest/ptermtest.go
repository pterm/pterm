package ptermtest

import (
	"io"
	"os"
	"os/signal"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"atomicgo.dev/color"
	"github.com/pterm/pterm"
	"github.com/pterm/pterm/internal/vttest"
)

// A Terminal is a terminal in memory for one test. Print on its
// [Terminal.Output], script its keys with [Terminal.Press] and
// [Terminal.Type], and read what a person would see with
// [Terminal.Screen].
//
// A Terminal is safe for concurrent use: a spinner may draw from its
// goroutine while the test reads the screen. Create one with [New] or
// [NewInteractive]; the zero Terminal and a nil *Terminal print nowhere
// and have an empty screen.
type Terminal struct {
	t   testing.TB
	vt  *vttest.Terminal
	out *pterm.Output

	// interactive says that the terminal reads keys.
	interactive bool

	mu sync.Mutex

	// keys are the scripted key presses that nobody has read yet, as the
	// terminal sends them; the first may be read in part.
	keys []string

	code   int
	exited bool
}

// New returns a static terminal: what a program gets in a pipe, in CI and
// under a coding agent. Nothing is animated and nobody answers. A prompt
// returns its default answer, or [pterm.ErrNotInteractive] without one,
// and reads no keys.
//
// The terminal is 80 columns wide and 24 rows high, without colors, with
// Unicode glyphs and the dark theme, and it ignores the environment. It
// is closed when the test ends; output that arrives later is dropped.
func New(t testing.TB) *Terminal {
	return newTerminal(t, false)
}

// NewInteractive returns a terminal with a person at it: prompts open and
// read the keys scripted with [Terminal.Press], [Terminal.Type] and
// [Terminal.Paste], and live printers redraw in place.
//
// It is pinned like the terminal of [New]: 80 columns, 24 rows, no colors,
// Unicode glyphs, the dark theme, no environment. Ctrl+C in a prompt does
// not end the test process: the prompt returns [pterm.ErrInterrupted].
// The terminal is closed when the test ends. Keys that were scripted and
// never read fail the test then.
func NewInteractive(t testing.TB) *Terminal {
	return newTerminal(t, true)
}

// Output returns the output that prints on this terminal and reads its
// keys. Hand it to the code under test, or make it the default output
// with [pterm.SetDefault].
//
// Outputs derived from it with the With methods, such as WithWidth and
// WithColorLevel, print on the same terminal.
//
// [pterm.Fatal] on this output does not end the test process: it prints
// its block, records the exit code for [Terminal.ExitCode] and returns.
func (term *Terminal) Output() *pterm.Output {
	if term == nil || term.out == nil {
		return pterm.New(io.Discard)
	}

	return term.out
}

// Press scripts key presses, in order. A key is named as in
// [pterm.KeyMap.WithBinding]: "enter", "esc", "space", "tab", "up",
// "down", "backspace", a single character such as "y", or a combination
// such as "ctrl+d" and "alt+enter". "ctrl+c" interrupts.
//
//	term.Press("down", "down", "space", "enter")
//
// Press returns at once: the keys wait until a prompt reads them. Call it
// before the code under test asks. A name that is not a key fails the
// test, and so does Press on a terminal made with [New], which reads no
// keys.
func (term *Terminal) Press(keys ...string) {
	if !term.scripts("Press") {
		return
	}

	term.t.Helper()

	for _, name := range keys {
		key, ok := keyNamed(name)
		if !ok {
			term.t.Errorf("ptermtest: Press(%q): not the name of a key", name)

			continue
		}

		term.queue(key)
	}
}

// Type scripts text as if typed, one key press per character. It does not
// press Enter:
//
//	term.Type("acme")
//	term.Press("enter")
//
// A character that a prompt binds to an action triggers it, as on a
// keyboard: "y" answers a [pterm.Confirm].
func (term *Terminal) Type(text string) {
	if !term.scripts("Type") {
		return
	}

	for _, r := range text {
		term.queue(vttest.Type(string(r)))
	}
}

// Paste scripts text as one paste from the clipboard. A prompt takes
// pasted text as text for its field and never as key presses: it answers
// no [pterm.Confirm] and submits nothing, whatever it contains.
func (term *Terminal) Paste(text string) {
	if !term.scripts("Paste") {
		return
	}

	term.queue(vttest.Paste(text))
}

// Screen returns what a person sees on the terminal now, as plain text:
// everything printed so far in its final state, the lines that scrolled
// off the top included. Lines are joined by "\n". Spaces at the end of a
// line and empty lines at the end are left out.
//
//	if got := term.Screen(); got != want {
//		t.Errorf("screen:\n%s\nwant:\n%s", got, want)
//	}
//
// Call it when the code under test is done. While a live printer runs it
// returns the frame that is drawn at that moment.
func (term *Terminal) Screen() string {
	if term == nil || term.vt == nil {
		return ""
	}

	// What scrolled off the top is still what the program printed.
	return strings.Trim(term.vt.Scrollback()+"\n"+term.vt.Screen(), "\n")
}

// StyledScreen returns the screen like [Terminal.Screen] with the styles
// marked in the text. A styled run starts with its style in ‹› and ends
// with ‹›:
//
//	‹fg=#6edf87 bold›✓‹› Saved  ‹fg=#93959a›2‹› ‹fg=#93959a›files‹›
//
// A run ends at a blank, because a color does not show on one, so a styled
// text of two words is two runs. The styled screen holds the rows of the
// terminal; what scrolled off the top is in [Terminal.Screen] only.
//
// A color reads #rrggbb for a 24-bit color, a number for one of the 256
// colors and a name such as red or bright-blue for one of the 16 colors;
// bg= is the background. The attributes are bold, italic, underline,
// strike and reverse, and link= is a hyperlink.
//
// The pinned terminal has no colors, so there is nothing to mark until
// the test asks for a color level:
//
//	out := term.Output().WithColorLevel(color.LevelTrueColor)
func (term *Terminal) StyledScreen() string {
	if term == nil || term.vt == nil {
		return ""
	}

	return term.vt.StyledScreen()
}

// ExitCode reports whether [pterm.Fatal] was called on the output of this
// terminal, and the exit code it would have ended the program with.
//
//	if code, exited := term.ExitCode(); !exited || code != 1 {
//		t.Errorf("exit = %d, %t; want 1, true", code, exited)
//	}
func (term *Terminal) ExitCode() (code int, exited bool) {
	if term == nil {
		return 0, false
	}

	term.mu.Lock()
	defer term.mu.Unlock()

	return term.code, term.exited
}

// Columns and rows of the pinned terminal.
const (
	columns = 80
	rows    = 24
)

// The first signal.Notify of a process starts the signal goroutine of the
// runtime, and started inside a testing/synctest bubble it brings the
// process down. A live printer installs its handler when it starts, which
// is inside the bubble of a test that drives time, so the goroutine is
// started here, before any test runs.
func init() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt)
	signal.Stop(ch)
}

// newTerminal returns a pinned terminal that is static or interactive.
func newTerminal(t testing.TB, interactive bool) *Terminal {
	term := &Terminal{t: t, interactive: interactive}
	term.vt = vttest.NewTerminal(t, columns, rows)

	mode := pterm.ModeStatic
	if interactive {
		mode = pterm.ModeInteractive
	}

	term.out = pterm.New(term.vt).
		WithStdin(input{term}).
		WithColorLevel(color.LevelNone).
		WithTheme(pterm.ThemeDark()).
		WithGlyphs(pterm.GlyphsUnicode()).
		WithEnvLook(false).
		WithWidth(columns).
		WithHeight(rows).
		WithMode(mode).
		// The test process has to survive Ctrl+C in a prompt and a Fatal.
		WithSignalReraise(false).
		WithExit(term.exit)

	if interactive {
		t.Cleanup(term.checkKeys)
	}

	return term
}

// exit records the exit code of [pterm.Fatal] in place of ending the
// process.
func (term *Terminal) exit(code int) {
	term.mu.Lock()
	defer term.mu.Unlock()

	term.code, term.exited = code, true
}

// scripts reports whether the terminal takes scripted keys, and fails the
// test for a terminal that reads none. method names the caller.
func (term *Terminal) scripts(method string) bool {
	if term == nil || term.vt == nil {
		return false
	}

	if !term.interactive {
		term.t.Helper()
		term.t.Errorf("ptermtest: %s on a terminal made with New, which reads no keys; use NewInteractive", method)

		return false
	}

	return true
}

// queue scripts one key press.
func (term *Terminal) queue(key vttest.Keys) {
	term.mu.Lock()
	defer term.mu.Unlock()

	term.keys = append(term.keys, string(key))
}

// checkKeys fails the test for scripted keys that nobody read.
func (term *Terminal) checkKeys() {
	term.mu.Lock()
	defer term.mu.Unlock()

	if n := len(term.keys); n > 0 {
		term.t.Errorf("ptermtest: %d scripted key presses were never read", n)
	}
}

// input is what the output of a terminal reads keys from: the scripted key
// presses in order, and the end of the input behind the last one. A paste
// keeps its bracketed paste markers, as on a terminal in the mode that
// prompts turn on.
type input struct {
	term *Terminal
}

// InOrder makes a prompt handle the scripted keys strictly in order:
// "esc" and "ctrl+c" pressed one after the other cancel one prompt and
// interrupt the next, though a prompt acts on Ctrl+C from a person at once.
func (input) InOrder() bool { return true }

func (in input) Read(p []byte) (int, error) {
	term := in.term

	term.mu.Lock()
	defer term.mu.Unlock()

	if len(term.keys) == 0 {
		// A prompt that still waits gets the end of the input, so a test
		// with too few keys fails and does not hang.
		return 0, io.EOF
	}

	n := copy(p, term.keys[0])
	if n < len(term.keys[0]) {
		term.keys[0] = term.keys[0][n:]
	} else {
		term.keys = term.keys[1:]
	}

	return n, nil
}

// namedKeys are the keys that have a name, as the terminal sends them.
var namedKeys = map[string]vttest.Keys{
	"enter": vttest.Enter,
	// The form of the kitty keyboard protocol: a lone ESC that more keys
	// follow would read as alt and the next key.
	"esc":       "\x1b[27u",
	"space":     vttest.Space,
	"tab":       vttest.Tab,
	"shift+tab": vttest.ShiftTab,
	"backspace": vttest.Backspace,
	"delete":    vttest.Delete,
	"up":        vttest.Up,
	"down":      vttest.Down,
	"left":      vttest.Left,
	"right":     vttest.Right,
	"home":      vttest.Home,
	"end":       vttest.End,
	"pgup":      vttest.PageUp,
	"pgdown":    vttest.PageDown,

	"f1": "\x1bOP", "f2": "\x1bOQ", "f3": "\x1bOR", "f4": "\x1bOS",
	"f5": "\x1b[15~", "f6": "\x1b[17~", "f7": "\x1b[18~", "f8": "\x1b[19~",
	"f9": "\x1b[20~", "f10": "\x1b[21~", "f11": "\x1b[23~", "f12": "\x1b[24~",
	"f13": "\x1b[1;2P", "f14": "\x1b[1;2Q", "f15": "\x1b[1;2R", "f16": "\x1b[1;2S",
	"f17": "\x1b[15;2~", "f18": "\x1b[17;2~", "f19": "\x1b[18;2~", "f20": "\x1b[19;2~",
}

// arrowModifiers are the parameters that xterm sends for an arrow key
// pressed with modifiers.
var arrowModifiers = map[string]string{"shift+": "2", "ctrl+": "5", "ctrl+shift+": "6"}

// arrowFinals are the final bytes of the arrow keys.
var arrowFinals = map[string]string{"up": "A", "down": "B", "right": "C", "left": "D"}

// keyNamed returns the key press that the name of a key map stands for: a
// named key, a single character, ctrl+ and a letter, or alt+ and any of
// those.
func keyNamed(name string) (vttest.Keys, bool) {
	if key, ok := namedKeys[name]; ok {
		return key, true
	}

	if rest, ok := strings.CutPrefix(name, "alt+"); ok {
		key, ok := keyNamed(rest)

		return vttest.Alt(key), ok
	}

	for mod, param := range arrowModifiers {
		if final, ok := arrowFinals[strings.TrimPrefix(name, mod)]; ok && strings.HasPrefix(name, mod) {
			return vttest.Keys("\x1b[1;" + param + final), true
		}
	}

	if rest, ok := strings.CutPrefix(name, "ctrl+"); ok {
		if len(rest) != 1 || !isLetter(rest[0]) {
			return "", false
		}

		return vttest.Ctrl(rest[0]), true
	}

	if utf8.RuneCountInString(name) == 1 {
		return vttest.Type(name), true
	}

	return "", false
}

func isLetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}
