package term

import (
	"fmt"
	"io"
	"os"
	"strings"
)

// Mode says whether output may change in place and read answers.
type Mode uint8

const (
	// Static output is written once, line by line, without cursor movement
	// and without prompts. It is the zero value.
	Static Mode = iota

	// Interactive output may animate, redraw itself and read answers from the
	// input.
	Interactive
)

// String returns "static" or "interactive".
func (m Mode) String() string {
	switch m {
	case Static:
		return "static"
	case Interactive:
		return "interactive"
	default:
		return fmt.Sprintf("Mode(%d)", uint8(m))
	}
}

// Glyphs names the set of symbols output may use.
type Glyphs uint8

const (
	// Unicode allows any Unicode symbol. It is the zero value.
	Unicode Glyphs = iota

	// ASCII restricts symbols to printable ASCII.
	ASCII
)

// String returns "unicode" or "ascii".
func (g Glyphs) String() string {
	switch g {
	case Unicode:
		return "unicode"
	case ASCII:
		return "ascii"
	default:
		return fmt.Sprintf("Glyphs(%d)", uint8(g))
	}
}

// utf8CodePage is the Windows code page number of UTF-8.
const utf8CodePage = 65001

// Capabilities describes one output destination.
type Capabilities struct {
	// Terminal reports whether the writer is a terminal. The pty of a Cygwin
	// or MSYS2 terminal such as mintty, which hosts Git Bash, counts as one.
	Terminal bool

	// VT reports whether the terminal interprets VT escape sequences. It is
	// false for anything that is not a terminal and for a legacy Windows
	// console.
	VT bool

	// InputTerminal reports whether the input is a terminal.
	InputTerminal bool

	// Size is the size to lay out output for, as [SizeOf] reports it.
	Size Size

	// Mode says whether output may animate and prompt.
	Mode Mode

	// ModeReason names what decided Mode, such as `CI="true"` or "output is
	// not a terminal", for debug output.
	ModeReason string

	// Glyphs is the set of symbols the destination can show.
	Glyphs Glyphs

	// GlyphsReason names what decided Glyphs, for debug output.
	GlyphsReason string
}

// Detect reports the capabilities of w, with in as the input that answers
// prompts. A nil in stands for [os.Stdin] at the time of the call.
//
// Only an [*os.File] can be a terminal. On Windows, Detect switches a console
// to virtual terminal processing the first time it sees the console handle.
func Detect(w io.Writer, in io.Reader, env Env) Capabilities {
	if in == nil {
		in = os.Stdin
	}

	return decide(inspect(w), isTerminal(in), env)
}

// TaskbarProgress reports whether the terminal shows OSC 9;4 as progress
// on its tab or taskbar: Windows Terminal, which sets WT_SESSION, ConEmu,
// which sets ConEmuANSI, and Ghostty. Other terminals must not get the
// sequence, because some of them take OSC 9 for a desktop notification.
func TaskbarProgress(env Env) bool {
	if env.get("WT_SESSION") != "" || env.get("ConEmuANSI") == "ON" {
		return true
	}

	return env.get("TERM_PROGRAM") == "ghostty"
}

// IsTerminal reports whether v, a writer or a reader, is a terminal.
func IsTerminal(v any) bool {
	return isTerminal(v)
}

// SameTerminal reports whether a and b write to the same terminal, as stdout
// and stderr do in an interactive shell. Output on one then moves the cursor
// of the other. It is false when either is no terminal.
func SameTerminal(a, b io.Writer) bool {
	return sameTerminal(a, b)
}

// device is what the operating system reports about a writer.
type device struct {
	terminal bool
	vt       bool

	// console is set for a Windows console handle. A Cygwin or MSYS2 pty is a
	// terminal but no console.
	console bool

	// codePage is the output code page of a Windows console, 0 when unknown.
	codePage uint32

	// size is the terminal's own size, zero when unknown.
	size Size
}

func decide(out device, inTerminal bool, env Env) Capabilities {
	c := Capabilities{
		Terminal:      out.terminal,
		VT:            out.vt,
		InputTerminal: inTerminal,
		Size:          resolveSize(out.size, env),
	}
	c.Mode, c.ModeReason = decideMode(out, inTerminal, env)
	c.Glyphs, c.GlyphsReason = decideGlyphs(out, env)

	return c
}

// decideMode picks the mode. PTERM_MODE=static or interactive overrides
// everything else, including a writer that is no terminal; any other value
// means automatic detection.
func decideMode(out device, inTerminal bool, env Env) (Mode, string) {
	switch mode := strings.ToLower(env.get("PTERM_MODE")); mode {
	case "static":
		return Static, setting("PTERM_MODE", mode)
	case "interactive":
		return Interactive, setting("PTERM_MODE", mode)
	}

	if !out.terminal {
		return Static, "output is not a terminal"
	}

	if !out.vt {
		return Static, "terminal does not interpret escape sequences"
	}

	if term := env.get("TERM"); strings.EqualFold(term, "dumb") {
		return Static, setting("TERM", term)
	}

	if env.enabled("CI") {
		return Static, setting("CI", env.get("CI"))
	}

	if key, value, ok := env.agent(); ok {
		return Static, setting(key, value)
	}

	if !inTerminal {
		return Static, "input is not a terminal"
	}

	return Interactive, "output and input are terminals"
}

// decideGlyphs picks the glyph set. PTERM_GLYPHS=unicode or ascii overrides
// everything else; any other value means automatic detection.
func decideGlyphs(out device, env Env) (Glyphs, string) {
	switch glyphs := strings.ToLower(env.get("PTERM_GLYPHS")); glyphs {
	case "unicode":
		return Unicode, setting("PTERM_GLYPHS", glyphs)
	case "ascii":
		return ASCII, setting("PTERM_GLYPHS", glyphs)
	}

	if out.terminal && !out.vt {
		return ASCII, "legacy console"
	}

	// The Linux virtual console font covers box drawing at best.
	if term := env.get("TERM"); strings.EqualFold(term, "dumb") || strings.EqualFold(term, "linux") {
		return ASCII, setting("TERM", term)
	}

	if key, value, ok := env.locale(); ok && !isUTF8(value) {
		return ASCII, setting(key, value)
	}

	// Windows Terminal and terminals that set TERM_PROGRAM, such as VS Code
	// and WezTerm, draw Unicode with their own fonts whatever the console code
	// page says. For classic conhost, whose default fonts lack most symbols,
	// the UTF-8 code page is the best hint that the user set it up for Unicode.
	if out.console && out.codePage != 0 && out.codePage != utf8CodePage &&
		env.get("WT_SESSION") == "" && env.get("TERM_PROGRAM") == "" {
		return ASCII, fmt.Sprintf("console code page %d", out.codePage)
	}

	return Unicode, "default"
}

// withFD calls fn with the descriptor or handle of v and reports whether v
// has one. Only an [*os.File] has one. The descriptor is read through
// SyscallConn because Fd would put the file into blocking mode, which breaks
// read deadlines on the input.
func withFD(v any, fn func(fd uintptr)) bool {
	f, ok := v.(*os.File)
	if !ok || f == nil {
		return false
	}

	conn, err := f.SyscallConn()
	if err != nil {
		return false
	}

	return conn.Control(fn) == nil
}

// fdInt converts a descriptor for the APIs of golang.org/x/term.
func fdInt(fd uintptr) int {
	return int(fd)
}
