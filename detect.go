package pterm

import (
	"io"
	"os"
	"os/signal"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/input"
	"github.com/pterm/pterm/internal/layout"
	"github.com/pterm/pterm/internal/screen"
	"github.com/pterm/pterm/internal/term"
)

// settings are the options of an [Output]: what its With methods set. The
// zero value detects everything. An Output is its settings and a pointer to
// the state it shares with the outputs derived from it.
type settings struct {
	stdout, stderr       io.Writer
	hasStdout, hasStderr bool

	stdin    io.Reader
	hasStdin bool

	liveOnStderr bool

	theme     Theme
	glyphs    Glyphs
	noEnvLook bool

	level    color.Level
	hasLevel bool

	mode          Mode
	width, height int
	eastAsian     bool
	debug, quiet  bool
	keys          KeyMap
	noReraise     bool
	exit          func(code int)
}

// shared is the state that an output and the outputs derived from it have
// in common.
type shared struct {
	mu sync.Mutex

	// err is the first error a write returned.
	err error

	// anchors keep the screen of each stream alive between two prints. The
	// screen package holds a screen only as long as one of its writers
	// exists, and the writers of an output live for one print.
	anchors [2]anchor

	// asked and dark are the answer of the terminal to the question for its
	// background color, which is asked once.
	asked, dark bool

	// live counts the live printers that run on this output. The terminal
	// is not asked for anything while one of them owns the cursor.
	live atomic.Int32

	// bars line up the progress bars that run on this output.
	bars barLineup

	// sources keep the key presses of each input that prompts read, so
	// that keys read ahead reach the next prompt.
	sources map[io.Reader]*input.Source
}

// anchor is the screen writer that was last made for a destination.
type anchor struct {
	dest io.Writer
	sw   *screen.Writer
}

// builtin is the shared state of the built-in default output, which every
// zero [Output] stands for.
var builtin shared

// A stream names one of the two writers of an output.
type stream int

const (
	// streamOut is the main writer: normal output.
	streamOut stream = iota

	// streamErr is the writer for warnings, errors and log lines.
	streamErr
)

// A target is one stream of an output with everything detected: where a
// print goes and what it looks like there. It is valid for one print; the
// next one detects again, so a resized terminal and a redirected os.Stdout
// are seen.
type target struct {
	set    settings
	shared *shared

	sw *screen.Writer

	// dest is the writer of the stream.
	dest io.Writer

	look *look

	// live says that regions are drawn in place on this stream.
	live bool

	// width is the layout width in cells, or 0 if it is unknown. The
	// prefixes of the decorators on the screen are not taken off yet.
	width int

	// pinned is the layout width that an option or PTERM_WIDTH sets, or 0
	// if the width follows the terminal.
	pinned int

	// cols and rows are the physical size of the terminal, as it wraps and
	// scrolls, or 0.
	cols, rows int
}

// state returns the settings and the shared state of o. A nil output is the
// default output, and an output without shared state is the built-in one.
func (o *Output) state() (settings, *shared) {
	if o == nil {
		o = Default()
	}

	if o.shared == nil {
		return o.set, &builtin
	}

	return o.set, o.shared
}

// derive returns a copy of o with change applied to its settings.
func (o *Output) derive(change func(set *settings)) *Output {
	set, sh := o.state()
	change(&set)

	return &Output{set: set, shared: sh}
}

// writer returns the io.Writer of stream s. The built-in default output
// looks os.Stdout and os.Stderr up on every call.
func (set *settings) writer(s stream) io.Writer {
	var (
		w   io.Writer
		has bool
	)

	switch s {
	case streamErr:
		w, has = set.stderr, set.hasStderr
		if !has {
			return os.Stderr
		}

	default:
		w, has = set.stdout, set.hasStdout
		if !has {
			return os.Stdout
		}
	}

	if w == nil {
		return io.Discard
	}

	return w
}

// reader returns the input of the output: what prompts read, and what tells
// whether a person can answer.
func (set *settings) reader() io.Reader {
	if !set.hasStdin {
		return os.Stdin
	}

	if set.stdin == nil {
		return eof{}
	}

	return set.stdin
}

// eof is the input of an output without one.
type eof struct{}

func (eof) Read([]byte) (int, error) { return 0, io.EOF }

// lookVariables are the environment variables that set the look, which
// [Output.WithEnvLook] switches off.
const (
	envTheme  = "PTERM_THEME"
	envGlyphs = "PTERM_GLYPHS"
)

// env returns the environment that the output reads: the one of the
// process, without the variables for the look if the output ignores them.
func (set *settings) env() term.Env {
	if !set.noEnvLook {
		return os.LookupEnv
	}

	return func(key string) (string, bool) {
		if key == envGlyphs || strings.HasPrefix(key, envTheme) {
			return "", false
		}

		return os.LookupEnv(key)
	}
}

// sized is a writer that knows the size of the terminal it stands for. The
// virtual terminal of the test packages is one, which gives it a physical
// size without being a file.
type sized interface {
	Size() (cols, rows int)
}

// physical returns the size of the terminal behind w as the terminal wraps
// and scrolls. No option and no variable changes it.
func physical(w io.Writer) (cols, rows int) {
	if s, ok := w.(sized); ok {
		return s.Size()
	}

	size := term.SizeOf(w, func(string) (string, bool) { return "", false })

	return size.Width, size.Height
}

// pinnedWidth returns the layout width that PTERM_WIDTH sets, or 0.
func pinnedWidth(env term.Env) int {
	only := func(key string) (string, bool) {
		if key != "PTERM_WIDTH" {
			return "", false
		}

		return env(key)
	}

	return term.SizeOf(io.Discard, only).Width
}

// target detects stream s of the output.
func (o *Output) target(s stream) target {
	set, sh := o.state()

	w, in, env := set.writer(s), set.reader(), set.env()
	caps := term.Detect(w, in, env)

	t := target{set: set, shared: sh}
	t.cols, t.rows = physical(w)

	switch set.mode {
	case ModeInteractive:
		t.live = true
	case ModeStatic:
	default:
		// A terminal that takes no escape sequences cannot redraw, whatever
		// PTERM_MODE says.
		t.live = caps.Mode == term.Interactive && (caps.VT || !caps.Terminal)
	}

	t.pinned = set.width
	if t.pinned <= 0 {
		t.pinned = pinnedWidth(env)
	}

	t.width = t.pinned
	if t.width <= 0 {
		t.width = term.SizeOf(w, env).Width
	}

	if t.width <= 0 {
		t.width = t.cols
	}

	level := set.level
	if !set.hasLevel {
		level = agentLevel(color.Detect(w), env)
	}

	lk := &look{
		level:  level,
		glyphs: set.glyphs,
		ruler:  layout.Ruler{EastAsian: set.eastAsian},
	}

	lk.ascii = asciiGlyphs(set.glyphs.set, caps.Glyphs, env)
	lk.theme, lk.ansi = themeFromEnv(set.theme, env)

	switch lk.theme.base {
	case themeDark:
		lk.dark = true
	case themeLight:
	default:
		ask := t.live && caps.Terminal && level >= color.Level16 && !overSSH(env)
		lk.dark = sh.background(w, in, ask, !set.noReraise)
	}

	t.look = lk
	t.dest = w
	t.sw = sh.screenWriter(s, w, t.config(w, in, env))

	return t
}

// agentLevel returns the color level for an output whose writer has the level
// detected. Under a coding agent a terminal counts as a pipe: the agent reads
// text, and escape sequences are noise to it. A level that the person or the
// program asks for, with FORCE_COLOR or [color.SetLevel], stays.
func agentLevel(detected color.Level, env term.Env) color.Level {
	// io.Discard is no terminal, so it has a level only when one is asked for.
	if term.Agent(env) && color.Detect(io.Discard) == color.LevelNone {
		return color.LevelNone
	}

	return detected
}

// asciiGlyphs reports whether the output draws the ASCII forms: what
// PTERM_GLYPHS says, then the table of the output, then what the terminal
// can show. env hides the variable where the output ignores it.
func asciiGlyphs(set glyphSet, detected term.Glyphs, env term.Env) bool {
	value, _ := env(envGlyphs)

	switch strings.ToLower(value) {
	case "ascii":
		return true
	case "unicode":
		return false
	}

	switch set {
	case glyphsASCII:
		return true
	case glyphsUnicode:
		return false
	}

	return detected == term.ASCII
}

// themeFromEnv returns theme with what the environment sets on top of it:
// the base palette from PTERM_THEME and single colors from
// PTERM_THEME_<TONE>. ansi reports that every tone uses the 16 colors of
// the terminal's palette.
func themeFromEnv(theme Theme, env term.Env) (result Theme, ansi bool) {
	value, _ := env(envTheme)

	switch strings.ToLower(value) {
	case "auto":
		theme.base = themeAuto
	case "dark":
		theme.base = themeDark
	case "light":
		theme.base = themeLight
	case "ansi":
		ansi = true
	}

	if theme.base == themeANSI {
		ansi = true
	}

	for r := rolePrimary; r < roleCount; r++ {
		value, ok := env(envTheme + "_" + strings.ToUpper(roleNames[r]))
		if !ok || value == "" {
			continue
		}

		// A value that is no color changes nothing: a typo in the
		// environment must not break the program.
		if c, err := color.Parse(value); err == nil {
			theme = theme.WithColor(Tone{role: r}, c)
		}
	}

	return theme, ansi
}

// overSSH reports whether the terminal is at the other end of an SSH
// connection, where its answer to a question can take longer than PTerm
// waits and would then land on the shell prompt.
func overSSH(env term.Env) bool {
	for _, key := range []string{"SSH_CONNECTION", "SSH_TTY"} {
		if value, ok := env(key); ok && value != "" {
			return true
		}
	}

	return false
}

// backgroundTimeout is how long the terminal has to answer the question for
// its background color.
const backgroundTimeout = 50 * time.Millisecond

// background reports whether the terminal behind w has a dark background.
// With ask it puts the question to the terminal, once for all outputs that
// share sh. Without an answer it reads COLORFGBG, and failing that the
// background is dark.
func (sh *shared) background(w io.Writer, in io.Reader, ask, reraise bool) bool {
	sh.mu.Lock()
	defer sh.mu.Unlock()

	if sh.asked {
		return sh.dark
	}

	// A live printer owns the cursor and a prompt the input: the question
	// waits for a print that has the terminal to itself.
	if !ask || sh.live.Load() > 0 {
		return isDark(color.QueryBackground(in, w, 0))
	}

	sh.asked = true
	sh.dark = isDark(guardSignals(func() (color.Color, error) {
		return color.QueryBackground(in, w, backgroundTimeout)
	}, reraise, screen.Interrupt))

	return sh.dark
}

// isDark reads the answer of a background query. No answer means dark, like
// most terminals.
func isDark(c color.Color, err error) bool {
	return err != nil || c.IsDark()
}

// guardSignals runs query, which holds the terminal in raw mode, and keeps
// SIGINT and SIGTERM from ending the process in the middle of it: a
// terminal left in raw mode has no echo and no line editing. A signal that
// arrives meanwhile waits until query has put the terminal back, and is then
// passed to raise if reraise is set, so the program ends as it would have.
// A program that handles the signals itself has seen the signal already.
func guardSignals(query func() (color.Color, error), reraise bool, raise func(os.Signal)) (color.Color, error) {
	var watched []os.Signal

	for _, sig := range []os.Signal{os.Interrupt, syscall.SIGTERM} {
		// Notify would switch an ignored signal back on.
		if !signal.Ignored(sig) {
			watched = append(watched, sig)
		}
	}

	if len(watched) == 0 {
		return query()
	}

	caught := make(chan os.Signal, 1)

	signal.Notify(caught, watched...)

	c, err := query()

	signal.Stop(caught)

	select {
	case sig := <-caught:
		if reraise {
			raise(sig)
		}

	default:
	}

	return c, err
}

// config returns the screen configuration of a stream of this target: the
// seams of the screen to the terminal and layout packages.
func (t *target) config(w io.Writer, in io.Reader, env term.Env) screen.Config {
	ruler := t.look.ruler
	lk := t.look

	cfg := screen.Config{
		Live:  t.live,
		Same:  term.SameTerminal,
		Size:  func() (cols, rows int) { return physical(w) },
		Rows:  ruler.Rows,
		Width: ruler.Width,
		Wrap:  func(line string, cols int) string { return ruler.Wrap(line, cols, layout.KeepSpaces) },
		More: func(hidden int) string {
			more := lk.apply(Style{fg: ToneFaint}, lk.glyphs.form(GlyphEllipsis, lk.ascii)+" "+strconv.Itoa(hidden)+" more")

			// The lines of the region are laid out for a pinned width, which
			// the screen does not know; the marker follows them.
			if pinned := t.pinned; pinned > 0 {
				more = ruler.Wrap(more, pinned, layout.KeepSpaces)
			}

			return more
		},
		DisableEcho: func() func() { return term.DisableEcho(in) },
		NoReraise:   t.set.noReraise,
	}

	if term.IsTerminal(w) {
		cfg.WatchSize = func() (func(quit <-chan struct{}) bool, func()) {
			watcher := term.WatchSize(w, env)

			wait := func(quit <-chan struct{}) bool {
				select {
				case <-watcher.C:
					return true
				case <-quit:
					return false
				}
			}

			return wait, watcher.Stop
		}
	}

	return cfg
}

// source returns the source of key presses for the input in. An input
// that cannot be compared gets a source of its own on every call.
func (sh *shared) source(in io.Reader) *input.Source {
	if !reflect.ValueOf(in).Comparable() {
		return input.NewSource(in)
	}

	sh.mu.Lock()
	defer sh.mu.Unlock()

	if s, ok := sh.sources[in]; ok {
		return s
	}

	if sh.sources == nil {
		sh.sources = map[io.Reader]*input.Source{}
	}

	s := input.NewSource(in)
	sh.sources[in] = s

	return s
}

// screenWriter returns a writer for dest on the screen of its terminal.
func (sh *shared) screenWriter(s stream, dest io.Writer, cfg screen.Config) *screen.Writer {
	sw := screen.NewWriter(dest, cfg)

	// A writer that cannot be compared has a screen of its own for every
	// screen writer, so there is nothing to keep.
	if !reflect.ValueOf(dest).Comparable() {
		return sw
	}

	sh.mu.Lock()
	defer sh.mu.Unlock()

	if a := &sh.anchors[s]; a.sw == nil || a.dest != dest {
		*a = anchor{dest: dest, sw: sw}
	}

	return sw
}

// canvas returns the canvas of the target: its look and the width that the
// decorators of its screen leave.
func (t *target) canvas() Canvas {
	width := t.width

	// The screen knows what its decorators cost only as a share of the
	// physical width. Where that is unknown, the rails of the open flows
	// are all there is to take off.
	switch {
	case width > 0 && t.cols > 0:
		if left := t.sw.Width(); left > 0 && left < t.cols {
			width = max(width-(t.cols-left), 1)
		}

	case width > 0:
		if depth := openRails.depth(t.dest); depth > 0 {
			width = max(width-depth*railWidth, 1)
		}
	}

	return Canvas{width: width, look: t.look}
}

// markCanvas returns c for a line that leads with a mark, which on the rail
// of an open flow takes the place of the rail. Only such a line gets a
// canvas that is on the rail: the views of printers are blocks behind it.
func (t *target) markCanvas(c Canvas) Canvas {
	c.rail = t.onRail()

	return c
}

// onRail reports whether a flow is open on the destination of t.
func (t *target) onRail() bool {
	return openRails.depth(t.dest) > 0
}

// write prints text as normal output and keeps the first error.
func (t *target) write(text string) {
	t.writeAs(pieceText, text)
}

// writeAs is [target.write] for a piece of kind p, which the rhythm of an
// open flow needs to know.
func (t *target) writeAs(p piece, text string) {
	if text == "" {
		return
	}

	t.shared.fail(t.railed(p, false, text, func(text string) error {
		_, err := io.WriteString(t.sw, text)

		return err
	}))
}

// entry prints c on lines of its own and keeps the first error. An entry
// with a mark is a line that leads with it; one without is a block.
func (t *target) entry(c screen.Content) {
	p := pieceBlock
	if c.Mark != "" {
		p = pieceMark
	}

	t.shared.fail(t.entryAs(p, c))
}

// entryAs prints c on lines of its own as a piece of kind p and returns the
// error of the write.
func (t *target) entryAs(p piece, c screen.Content) error {
	return t.railed(p, true, c.Text, func(text string) error {
		c.Text = text

		return t.sw.WriteEntry(c)
	})
}

// fail keeps err if it is the first error of the output.
func (sh *shared) fail(err error) {
	if err == nil {
		return
	}

	sh.mu.Lock()
	defer sh.mu.Unlock()

	if sh.err == nil {
		sh.err = err
	}
}

// exit ends the program for [Fatal].
func (t *target) exit(code int) {
	if t.set.exit != nil {
		t.set.exit(code)

		return
	}

	screen.Exit(code)
}
