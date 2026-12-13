//nolint:revive // stub bodies leave their parameters unused; remove with the implementation
package ptermtest

import (
	"io"
	"testing"

	"github.com/pterm/pterm"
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
	out *pterm.Output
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
	return &Terminal{out: pterm.New(io.Discard)}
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
	return &Terminal{out: pterm.New(io.Discard)}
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
	if term == nil {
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
func (term *Terminal) Press(keys ...string) {}

// Type scripts text as if typed, one key press per character. It does not
// press Enter:
//
//	term.Type("acme")
//	term.Press("enter")
//
// A character that a prompt binds to an action triggers it, as on a
// keyboard: "y" answers a [pterm.Confirm].
func (term *Terminal) Type(text string) {}

// Paste scripts text as one paste from the clipboard. A prompt takes
// pasted text as text for its field and never as key presses: it answers
// no [pterm.Confirm] and submits nothing, whatever it contains.
func (term *Terminal) Paste(text string) {}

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
	return ""
}

// StyledScreen returns the screen like [Terminal.Screen] with the styles
// marked in the text. A styled run starts with its style in ‹› and ends
// with ‹›:
//
//	‹fg=#7ee08a bold›✓‹› Saved  ‹fg=#6c7387›2 files‹›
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
	return ""
}

// ExitCode reports whether [pterm.Fatal] was called on the output of this
// terminal, and the exit code it would have ended the program with.
//
//	if code, exited := term.ExitCode(); !exited || code != 1 {
//		t.Errorf("exit = %d, %t; want 1, true", code, exited)
//	}
func (term *Terminal) ExitCode() (code int, exited bool) {
	return 0, false
}
