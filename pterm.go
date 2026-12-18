package pterm

import (
	"fmt"
	"io"
	"sync/atomic"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/layout"
)

// A Viewer renders itself for a [Canvas]. Every printer is a Viewer, and
// the containers [Section], [Stack], [Box], [Columns] and [Callout] accept
// Viewers as content, so printers nest.
//
// View returns the rendering as lines joined by "\n", without a trailing
// newline. No line is wider than c.Width() terminal cells; a width of 0
// means the width is unknown, and then nothing is wrapped or cut. A
// container cuts a line that is too wide, so frames stay whole. View must
// not print.
//
// Implement Viewer to make a component of your own. It then goes wherever
// a printer goes: into containers and as an operand of [Println]. Take
// everything that depends on the output from the Canvas: tones, glyphs and
// the width of text. Render what is inside your component by passing the
// Canvas on, narrowed with [Canvas.WithWidth] where it gets less room.
// That one rule is how a table three containers deep still gets the right
// theme and width.
//
//	type Quota struct {
//		Team        string
//		Used, Limit float64
//	}
//
//	func (q Quota) View(c pterm.Canvas) string {
//		mark := c.Sprint(pterm.ToneSuccess, c.Glyph(pterm.GlyphSuccess))
//		if q.Used > q.Limit {
//			mark = c.Sprint(pterm.ToneDanger, c.Glyph(pterm.GlyphError))
//		}
//		head := mark + " " + q.Team + "  "
//		// The meter gets the cells that are left on the line.
//		rest := c.WithWidth(c.Width() - c.Cells(head))
//		return head + pterm.NewMeter(q.Used, q.Limit).View(rest)
//	}
//
//	pterm.Println(Quota{"build", 412, 500})
//	pterm.NewBox(Quota{"build", 412, 500}, Quota{"deploy", 96, 90}).Render()
//
// What a component needs to fit its width is on the canvas or one call
// away:
//
//	short := c.Truncate(q.Team, 20)                                    // cut text, with an ellipsis
//	body := pterm.NewParagraph(q.Note).View(c)                         // wrap text
//	mid := pterm.NewStack(body).WithAlign(pterm.AlignCenter).View(c)   // center or right-align
//
// A Viewer has no Render and no WriteTo of its own. Print it with
// [Println], and write it to a file through a [Stack]:
// pterm.NewStack(q).WriteTo(f).
type Viewer interface {
	View(c Canvas) string
}

// A Canvas is what a [Viewer] is rendered for: a width, and the look of the
// output the result will be printed on. It answers what a component cannot
// know by itself: how wide it may be, which glyphs and colors that output
// draws, and how many cells a string takes there.
//
// A Viewer gets its Canvas from whoever renders it and hands it on to what
// it renders inside itself. To render by hand, take one from an output with
// [Output.Canvas].
//
// A Canvas is a small value. The With methods return a changed copy.
//
// The zero Canvas is plain: no colors, Unicode glyphs, an unknown width,
// so that nothing is wrapped, heading level 1 and the default distances.
type Canvas struct {
	width int
	level int

	// look is the look of the output, or nil for the plain one.
	look *look

	// rail says that a line with a mark is printed straight onto the rail
	// of an open flow, where the mark takes the place of the rail. Only
	// the lines of status, live printers and prompts get it.
	rail bool

	// flat says that a section is printed straight onto the rail of an
	// open flow, which is the structure: it does not indent its content,
	// and the sections in it are flat as well. A container hands its
	// content a narrower canvas, which is neither.
	flat bool
}

// lk returns the look of the canvas.
func (c Canvas) lk() *look {
	if c.look == nil {
		return &plainLook
	}

	return c.look
}

// formOf returns what c draws of a glyph, a frame set or anything else that
// comes in two forms: ascii where the output draws ASCII, unicode
// otherwise.
func formOf[T any](c Canvas, unicode, ascii T) T {
	if c.lk().ascii {
		return ascii
	}

	return unicode
}

// line returns the structure glyph l as the output of this canvas draws it.
func (c Canvas) line(l line) string {
	if l < 0 || l >= lineCount {
		return ""
	}

	return formOf(c, lines[l].unicode, lines[l].ascii)
}

// blocks returns the block glyphs that draw data as this canvas draws them.
func (c Canvas) blocks() blockSet {
	return formOf(c, blockSets[0], blockSets[1])
}

// grid returns the glyphs of the border style b as this canvas draws them:
// the zero grid, which draws no frame, for [BorderNone], and the rounded
// one for a value that is no border style.
func (c Canvas) grid(b Border) grid {
	if b == BorderNone {
		return grid{}
	}

	if b < 0 || int(b) >= len(grids) {
		b = BorderRounded
	}

	return formOf(c, grids[b], asciiGrid)
}

// blends reports whether the output of this canvas shows the colors
// between two tones, which a gradient and a color ramp need.
func (c Canvas) blends() bool {
	return c.lk().blends()
}

// distinct reports whether the output of this canvas shows each of tones
// in a color of its own, see [look.distinct].
func (c Canvas) distinct(tones []Tone) bool {
	return c.lk().distinct(tones)
}

// toneColor returns the color of tone t on the theme of this canvas, at
// full depth: the color a gradient blends, before the output reduces it.
func (c Canvas) toneColor(t Tone) color.Color {
	if t.role == roleNone {
		return t.fixed
	}

	lk := c.lk()

	return lk.theme.color(t.role, lk.dark, lk.ansi)
}

// clean returns caller text safe to lay out on this canvas, see
// [look.clean]. A printer calls it once for each text it is given.
func (c Canvas) clean(s string) string {
	return c.lk().clean(s)
}

// Width returns the number of terminal cells a line may take, or 0 when
// the width is unknown. With an unknown width nothing is wrapped, cut,
// stretched or aligned: every line is as long as its content. That is the
// case for a file, a pipe and the zero Canvas.
//
// A printer with a WithWidth option of its own does not depend on it:
// pterm.NewParagraph(text).WithWidth(60) wraps at 60 on any canvas, and
// stays within a known width that is narrower.
func (c Canvas) Width() int {
	return c.width
}

// WithWidth returns a copy of the canvas that is columns cells wide. A
// container calls it for the room it leaves to its content. A value of 0
// or less means an unknown width.
func (c Canvas) WithWidth(columns int) Canvas {
	c.width = max(columns, 0)
	c.rail, c.flat = false, false

	return c
}

// Level returns the level a [Section] heading has on this canvas: 1 at the
// top, and one more inside each section.
func (c Canvas) Level() int {
	return max(c.level, 1)
}

// WithLevel returns a copy of the canvas on which a [Section] heading has
// the given level. A container that is a heading for its content passes
// its content a canvas one level deeper.
func (c Canvas) WithLevel(level int) Canvas {
	c.level = level
	return c
}

// Glyph returns the mark name as the output of this canvas draws it: the
// Unicode or the ASCII form, with the replacements of its [Glyphs] table.
// A name that is not one of the constants gives "".
func (c Canvas) Glyph(name Glyph) string {
	return c.lk().glyphs.form(name, c.lk().ascii)
}

// Space returns the distance s in terminal cells as the theme of this
// canvas defines it.
func (c Canvas) Space(s Space) int {
	return c.lk().theme.space(s)
}

// Sprint formats its operands like [fmt.Sprint] and returns them in the
// color that the theme of this canvas gives tone, reduced to the colors
// its output shows. It is [Tone.Sprint] for the output you render for.
func (c Canvas) Sprint(tone Tone, a ...any) string {
	return c.lk().apply(Style{fg: tone}, fmt.Sprint(a...))
}

// SprintStyle formats its operands like [fmt.Sprint] and returns them in
// style, resolved for the output of this canvas. It is [Style.Sprint] for
// the output you render for.
func (c Canvas) SprintStyle(style Style, a ...any) string {
	return c.lk().apply(style, fmt.Sprint(a...))
}

// Cells returns the number of terminal cells s takes on the output of this
// canvas. Escape sequences count as nothing, wide characters as two cells.
// Use it instead of len to measure and pad text; to cut text, use
// [Canvas.Truncate].
func (c Canvas) Cells(s string) int {
	return c.lk().ruler.Width(s)
}

// Truncate cuts s so that it fits into columns terminal cells and ends
// what it cut with the ellipsis of the output, the way a table shortens a
// cell. Text that fits is returned as it is. Styles inside s stay intact,
// and every line of s is cut by itself.
//
//	line := c.Truncate(title, c.Width())
//
// A columns of 0 or less means no limit, like a canvas of unknown width,
// so the line above is right on every canvas. Truncate shortens; it does
// not wrap and does not pad.
func (c Canvas) Truncate(s string, columns int) string {
	if columns <= 0 || c.Cells(s) <= columns {
		return s
	}

	return c.lk().ruler.Truncate(s, columns, c.Glyph(GlyphEllipsis), layout.End)
}

// An Output is where PTerm prints: a writer for normal output, a writer for
// warnings and errors, a reader for prompts, and the settings that decide
// how output looks there (theme, glyphs, colors, width) and whether it may
// be live and interactive.
//
// Package-level functions, Render and every status, live printer and prompt
// without an output of its own use the default output, see [Default]. [New]
// makes an isolated output, for a file, a buffer in a test, or a program
// that prints everything to stderr.
//
// An Output detects what its writers support and reads the environment
// variables listed in the package documentation. The With methods override
// that detection. They return a new Output and leave the receiver as it is.
// The new Output shares the terminal with the one it came from: live
// printers, open flows, the first write error. Two outputs made with [New]
// for the same terminal do not tear each other's lines either, because
// PTerm keeps one screen per terminal; New is cheap to call.
//
// # Printing through an output you were given
//
// A library that gets an Output from its caller uses it like this:
//
//	func Report(out *pterm.Output, rows [][]string) error {
//		out.Println(pterm.NewTable(rows).WithHeader(true)) // a printer
//		pterm.Success.WithOutput(out).Println("3 rows")    // a status
//		ok, err := pterm.NewConfirm("Save the report?").WithOutput(out).Show()
//		// ...
//	}
//
// Printers are handed to Println. Statuses, live printers, prompts, flows
// and a [LogHandler] take the output with their WithOutput option. A nil
// out means the default output everywhere, so the library needs no check.
// A library that only has an [io.Writer] calls WriteTo on its printers.
//
// # Testing
//
// The package github.com/pterm/pterm/ptermtest returns an output that is
// pinned for tests, with scripted keys and the screen a person would see.
// Without it, pin every setting on an isolated output, so that neither the
// terminal nor the environment of the test run changes the result:
//
//	out := pterm.New(&buf).
//		WithColorLevel(color.LevelNone). // or LevelMono, Level16, Level256, LevelTrueColor
//		WithTheme(pterm.ThemeDark()).    // or ThemeLight
//		WithGlyphs(pterm.GlyphsUnicode()). // or GlyphsASCII
//		WithEnvLook(false).                // PTERM_THEME and PTERM_GLYPHS have no say
//		WithWidth(80).
//		WithHeight(24).
//		WithMode(pterm.ModeStatic). // or ModeInteractive
//		WithStdin(keys)             // what prompts read
//
// An Output takes the time from package time and nowhere else, so a test
// inside [testing/synctest] drives spinners, timers and timeouts with its
// fake clock.
//
// An Output is safe for concurrent use. Output that passes through it never
// tears a live printer or a prompt running on the same terminal.
//
// The zero Output and a nil *Output are the built-in default output: they
// write to [os.Stdout] and [os.Stderr], read from [os.Stdin] and detect
// everything.
type Output struct {
	set settings

	// shared is the state this output has in common with the outputs
	// derived from it, or nil for the built-in default output.
	shared *shared
}

var defaultOutput atomic.Pointer[Output]

// New returns an Output that writes everything to w: normal output,
// warnings, errors and log lines. Prompts read from [os.Stdin].
//
// Colors, width and interactivity are detected from w and the environment.
// A w that is not a terminal, such as a file or a [bytes.Buffer], gets
// static text of unknown width and without colors, unless FORCE_COLOR or
// CLICOLOR_FORCE is set. For a file that must be the same on every
// machine, write printers with WriteTo, see "Printing" in the package
// documentation, or pin the output as "Testing" at [Output] shows. A nil w
// discards what is printed.
func New(w io.Writer) *Output {
	return &Output{
		set:    settings{stdout: w, hasStdout: true, stderr: w, hasStderr: true},
		shared: &shared{},
	}
}

// Default returns the output used by the package-level functions, by
// Render and by everything that has no output of its own.
//
// Unless [SetDefault] replaced it, the default output writes to [os.Stdout]
// and [os.Stderr] and reads from [os.Stdin]. It looks those variables up on
// every call, so output capture in tests and godoc examples works. Outputs
// derived from it with the With methods keep doing that.
func Default() *Output {
	if o := defaultOutput.Load(); o != nil {
		return o
	}

	return &Output{}
}

// SetDefault makes o the default output. Printers pick the default output
// when they print, not when they are created, so the change reaches printer
// values that already exist. A live printer that is running stays on the
// output it started on. A nil o restores the built-in default.
//
// To change one setting of the default output, derive from it:
//
//	pterm.SetDefault(pterm.Default().WithTheme(pterm.ThemeLight()))
func SetDefault(o *Output) {
	defaultOutput.Store(o)
}

// WithStdout returns an Output that writes its normal output to w and
// keeps every setting, such as the theme. What depends on the writer is
// detected again for w. A nil w discards what is written there.
func (o *Output) WithStdout(w io.Writer) *Output {
	return o.derive(func(set *settings) { set.stdout, set.hasStdout = w, true })
}

// WithStderr returns an Output that writes [Warning], [Error], [Fatal] and
// log lines to w. Everything else keeps going to the main writer. When
// both writers are the same terminal they still act as one: a line on
// either never tears a live printer, and both join the rail of an open
// [Flow]. A nil w discards what is written there.
func (o *Output) WithStderr(w io.Writer) *Output {
	return o.derive(func(set *settings) { set.stderr, set.hasStderr = w, true })
}

// WithStdin returns an Output whose prompts read keys from r. Prompts are
// only interactive when r is a terminal, unless [Output.WithMode] forces
// [ModeInteractive]; then r may be any reader that yields the bytes a
// terminal sends for key presses, and several prompts in a row read from
// it one after the other. With a nil r an interactive prompt returns
// [ErrInputClosed].
func (o *Output) WithStdin(r io.Reader) *Output {
	return o.derive(func(set *settings) { set.stdin, set.hasStdin = r, true })
}

// WithLiveOnStderr returns an Output that draws live printers and prompts
// on the stderr writer when on is true, in static mode as well. Use it in a
// program whose stdout carries data for a pipe: the spinner stays visible
// and stdout stays clean. The default is false.
func (o *Output) WithLiveOnStderr(on bool) *Output {
	return o.derive(func(set *settings) { set.liveOnStderr = on })
}

// WithTheme returns an Output that colors with t. The variables
// PTERM_THEME and PTERM_THEME_<TONE> still apply on top of t, unless
// [Output.WithEnvLook] is false. WithTheme(ThemeAuto()) restores the
// default.
func (o *Output) WithTheme(t Theme) *Output {
	return o.derive(func(set *settings) { set.theme = t })
}

// WithGlyphs returns an Output that draws its marks from the table g. The
// variable PTERM_GLYPHS still picks the Unicode or the ASCII forms of g,
// unless [Output.WithEnvLook] is false. WithGlyphs(GlyphsAuto()) restores
// the default.
//
//	ascii := pterm.Default().WithGlyphs(pterm.GlyphsASCII())
func (o *Output) WithGlyphs(g Glyphs) *Output {
	return o.derive(func(set *settings) { set.glyphs = g })
}

// WithEnvLook returns an Output that, with on set to false, ignores the
// variables for the look: PTERM_THEME, PTERM_THEME_<TONE> and
// PTERM_GLYPHS. The default is true: the person at the terminal has the
// last word on theme and glyphs. Set it to false for brand output that
// must not change, and in tests.
func (o *Output) WithEnvLook(on bool) *Output {
	return o.derive(func(set *settings) { set.noEnvLook = !on })
}

// WithColorLevel returns an Output that uses the color level level instead
// of detecting it. The levels are constants of the color module:
//
//	color.LevelNone       no escape sequences at all
//	color.LevelMono       bold and underline, no colors
//	color.Level16         the 16 colors of the terminal's palette
//	color.Level256        256 colors
//	color.LevelTrueColor  24-bit colors
//
// An explicit level wins over NO_COLOR, FORCE_COLOR and the other color
// variables, so wire it to a flag like --color. For "no colors" a program
// usually wants LevelMono, which keeps bold headings readable. For a flag
// that names the level, color.ParseLevel reads "none", "mono", "16", "256"
// and "truecolor". [Output.WithColorLevelAuto] goes back to detection.
func (o *Output) WithColorLevel(level color.Level) *Output {
	return o.derive(func(set *settings) { set.level, set.hasLevel = min(level, color.LevelTrueColor), true })
}

// WithColorLevelAuto returns an Output that detects its color level again,
// from the writer and the environment. It undoes [Output.WithColorLevel].
func (o *Output) WithColorLevelAuto() *Output {
	return o.derive(func(set *settings) { set.level, set.hasLevel = color.LevelNone, false })
}

// WithMode returns an Output that is interactive or static as m says,
// instead of detecting it. [ModeAuto] restores detection.
func (o *Output) WithMode(m Mode) *Output {
	if m < ModeAuto || m > ModeStatic {
		return o.derive(func(*settings) {})
	}

	return o.derive(func(set *settings) { set.mode = m })
}

// WithWidth returns an Output whose printers lay out for columns terminal
// columns, whatever the terminal and PTERM_WIDTH say. It may be more or
// less than the terminal has. 0 is the default: the width of the terminal,
// or PTERM_WIDTH. The width is for layout only: redrawing live printers
// always goes by the real size of the terminal.
func (o *Output) WithWidth(columns int) *Output {
	return o.derive(func(set *settings) { set.width = max(columns, 0) })
}

// WithHeight returns an Output that assumes a terminal of rows rows, for
// what depends on the height: the rows a prompt may take and a fullscreen
// [Area]. 0 is the default: the height of the terminal.
func (o *Output) WithHeight(rows int) *Output {
	return o.derive(func(set *settings) { set.height = max(rows, 0) })
}

// WithEastAsianWidth returns an Output that counts characters of ambiguous
// width as two columns wide when on is true, as East Asian terminals draw
// them. The default is false.
func (o *Output) WithEastAsianWidth(on bool) *Output {
	return o.derive(func(set *settings) { set.eastAsian = on })
}

// WithDebug returns an Output on which [Debug] prints when on is true. The
// default is false. Wire it to a flag like --verbose.
func (o *Output) WithDebug(on bool) *Output {
	return o.derive(func(set *settings) { set.debug = on })
}

// WithQuiet returns an Output that, with on set to true, prints only what
// needs attention. The default is false. Wire it to a flag like --quiet.
//
// On a quiet output:
//
//   - [Warning], [Error] and [Fatal] print as always, on the stderr writer.
//     Fatal still exits. A [LogHandler] is not affected; it has its own
//     level.
//   - Nothing else prints: no [Info], [Success] or [Debug], no printer, no
//     Print function, no Write, no live printer with any of its final
//     lines, and no start line, rail or end line of a [Flow].
//   - A prompt still asks, because the program needs the answer, and
//     leaves no line behind. Where it cannot ask it returns its default or
//     [ErrNotInteractive] as on any static output, and prints nothing.
//
// Quiet and [ModeStatic] are different things. Static decides how PTerm
// prints: without animation and without asking. Quiet decides what it
// prints. A quiet output on a terminal is still interactive.
func (o *Output) WithQuiet(on bool) *Output {
	return o.derive(func(set *settings) { set.quiet = on })
}

// WithKeyMap returns an Output whose prompts use the key bindings k unless
// a prompt sets its own with WithKeyMap. The zero [KeyMap] restores the
// default bindings.
func (o *Output) WithKeyMap(k KeyMap) *Output {
	return o.derive(func(set *settings) { set.keys = k })
}

// WithSignalReraise returns an Output that, with on set to false, leaves
// SIGINT, SIGTERM and Ctrl+C in a prompt to the program after it restored
// the terminal. Set it to false in a program that handles these signals
// itself with [os/signal]. The default is true.
//
//	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
//	defer stop()
//	pterm.SetDefault(pterm.Default().WithSignalReraise(false))
//
//	err := pterm.NewSpinner("Syncing").RunContext(ctx, sync)
//
// With true, PTerm restores the terminal and then sends the signal to the
// process again, so that a program without signal code ends as if PTerm had
// not been there. A program with its own handler has seen the signal
// already and would get it twice.
//
// With false, PTerm only restores the terminal. A prompt that reads Ctrl+C
// returns [ErrInterrupted] and sends nothing, so the process never ends
// inside Show. Ending the program is then up to its own code. See
// "Signals, cancel, timeout and interrupt" in the package documentation.
func (o *Output) WithSignalReraise(on bool) *Output {
	return o.derive(func(set *settings) { set.noReraise = !on })
}

// WithExit returns an Output on which [Fatal] ends the program by calling
// exit instead of [os.Exit]. Fatal passes the exit code 1. Tests use it to
// keep the process alive. A nil exit restores os.Exit.
func (o *Output) WithExit(exit func(code int)) *Output {
	return o.derive(func(set *settings) { set.exit = exit })
}

// Width returns the width a printer has on this output right now, in
// terminal columns: the width of the terminal, PTERM_WIDTH or
// [Output.WithWidth], less what the rails of open flows take, or the width
// of the column of an open [Inset]. It is 0 when
// the width is unknown, as for a file or a pipe; then nothing is wrapped or
// cut. The value is a snapshot: a resize or a flow of another goroutine
// changes it.
func (o *Output) Width() int {
	t := o.target(streamOut)

	return t.canvas().width
}

// Height returns the height of the terminal in rows, or 0 when it is
// unknown.
func (o *Output) Height() int {
	t := o.target(streamOut)
	if t.set.height > 0 {
		return t.set.height
	}

	return t.rows
}

// Interactive reports whether live printers animate and prompts ask on
// this output. See [Mode].
func (o *Output) Interactive() bool {
	return o.target(o.liveStream()).live
}

// ColorLevel returns the color level this output prints with.
func (o *Output) ColorLevel() color.Level {
	return o.target(streamOut).look.level
}

// Canvas returns the canvas of this output as it is right now: its width,
// see [Output.Width], and its look. Render calls it for you. Use it to
// call View by hand, in a test of a [Viewer] of your own for one:
//
//	got := quota.View(out.Canvas().WithWidth(40))
func (o *Output) Canvas() Canvas {
	t := o.target(streamOut)

	return t.canvas()
}

// Err returns the first error that a write to the writers of this output
// returned, or nil. Outputs derived from each other share it. Printing
// goes on after an error; check Err once at the end of a program that
// must know whether its output arrived.
func (o *Output) Err() error {
	_, sh := o.state()

	sh.mu.Lock()
	defer sh.mu.Unlock()

	return sh.err
}

// Print formats its operands like [fmt.Print] and prints them on the
// output. An operand that is a [Viewer], such as a table or a chip, is
// rendered for this output at its width. While live printers are running
// on the output, the text appears above them.
func (o *Output) Print(a ...any) {
	o.print(func(operands []any) string { return fmt.Sprint(operands...) }, a)
}

// Println formats its operands like [fmt.Println] and prints them on the
// output. It renders Viewers like [Output.Print] does, so out.Println(v)
// is how a printer v is printed on an output other than the default.
func (o *Output) Println(a ...any) {
	o.print(func(operands []any) string { return fmt.Sprintln(operands...) }, a)
}

// Printf formats like [fmt.Printf] and prints the result on the output. A
// Viewer under the verb %v or %s is rendered like in [Output.Print].
func (o *Output) Printf(format string, a ...any) {
	o.print(func(operands []any) string { return fmt.Sprintf(format, operands...) }, a)
}

// Write prints p on the output as normal text, which makes an Output an
// [io.Writer] for packages that print by themselves, such as log. The text
// stays intact around live printers and joins the rail of an open [Flow].
// Write returns the error of the underlying writer.
func (o *Output) Write(p []byte) (n int, err error) {
	t := o.target(streamOut)
	if t.set.quiet {
		return len(p), nil
	}

	err = t.railed(pieceText, false, string(p), func(text string) error {
		n, err = t.sw.Write([]byte(text))

		return err
	})
	t.shared.fail(err)

	// Under the rail of a flow, empty lines around the text are the
	// flow's to set: they count as written.
	if err == nil {
		n = len(p)
	}

	return n, err
}

// Print formats its operands like [fmt.Print] and prints them on the
// default output. An operand that is a [Viewer], such as a table, a chip
// or a badge, is rendered at the width of the output. See [Output.Print].
func Print(a ...any) {
	Default().Print(a...)
}

// Println formats its operands like [fmt.Println] and prints them on the
// default output. An operand that is a [Viewer], such as a table, a chip
// or a badge, is rendered at the width of the output.
//
//	pterm.Println("api", pterm.NewChip("running").WithTone(pterm.ToneSuccess))
func Println(a ...any) {
	Default().Println(a...)
}

// Printf formats like [fmt.Printf] and prints the result on the default
// output. A [Viewer] under the verb %v or %s is rendered at the width of
// the output.
func Printf(format string, a ...any) {
	Default().Printf(format, a...)
}

// A Mode says whether an output is interactive or static.
//
// On an interactive output live printers animate in place and prompts wait
// for keys. On a static output nothing is redrawn and nothing waits. A
// [Spinner] or a [Progress] prints one line when it starts and one when it
// ends. An [Area] prints its last content once when it stops. A [Flow]
// prints the same lines as always, one after the other. A prompt returns
// its default answer, or [ErrNotInteractive] when it has none, and a
// [Continue] returns at once. Static output is what files, pipes, CI logs
// and AI agents need.
type Mode int

// The modes of an output.
const (
	// ModeAuto picks the mode by itself: interactive when the writer and
	// the input are terminals, and static in a pipe, a file, CI (the CI
	// variable is set), under an AI agent (AI_AGENT is set) or with
	// TERM=dumb. PTERM_MODE overrides the choice. It is the zero value.
	ModeAuto Mode = iota

	// ModeInteractive forces live printers and prompts on. Use it only
	// when the output really is a terminal, or in tests with a scripted
	// input.
	ModeInteractive

	// ModeStatic forces plain output that is printed once and never
	// redrawn.
	ModeStatic
)

// String returns the name of the constant in lower case, such as "static",
// and a text like Mode(42) for a value that is none of them.
func (m Mode) String() string {
	switch m {
	case ModeAuto:
		return "auto"
	case ModeInteractive:
		return "interactive"
	case ModeStatic:
		return "static"
	}

	return fmt.Sprintf("Mode(%d)", int(m))
}
