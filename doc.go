// Package pterm prints good-looking terminal output with one import and no
// setup: status lines, tables, trees, charts, spinners, progress bars and
// prompts.
//
//	pterm.Success.Println("Deployed", pterm.Accent("api"), "to production")
//	pterm.NewTable(rows).WithHeader(true).Render()
//	err := pterm.NewSpinner("Building").Run(build)
//	name, err := pterm.NewInput("Project name").Show()
//
// Output adapts by itself. On a terminal it has colors that fit a dark or a
// light background, and spinners and prompts are live. In a pipe, in CI or
// under an AI agent the same program prints plain, static lines and never
// waits for a key.
//
// # Which printer for what
//
// Find the need on the left, in the words you would search for.
//
//	a line that says what happened   Info, Success, Warning, Debug
//	an error, with hint and causes   Error (a block), Fatal (and exit)
//	a one-line failure mark          NewStatus(GlyphError)
//	pending, skipped, custom mark    NewStatus
//	heading, title of a part         Section
//	banner at the top of a program   Header
//	divider, separator line          Rule
//	note, admonition, toast, alert   Callout
//	panel, frame, border             Box
//	stack, group, vertical layout,
//	center, right-align a block      Stack
//	side by side, grid               Columns
//	wrap long text                   Paragraph
//	"nothing here yet"               EmptyState
//	tags                             Chip (quiet, several), Badge (loud, one)
//	footer, result line, counts      Summary
//	key legend of a waiting program  KeyHints
//	table, CSV, slice of structs     Table
//	a table for a narrow terminal:
//	hide, drop or shorten a column   Table.WithColumnOptional, WithColumnShrink
//	properties of one thing          KeyValue
//	help text for flags, glossary    Definitions
//	tree, hierarchy, directories     Tree
//	bullet list, numbered list       List, List.WithOrdered
//	task list with states            Checklist
//	bar chart, histogram             BarChart
//	pie chart, shares                PieChart
//	gauge, usage, quota              Meter
//	trend line                       Sparkline
//	heatmap, grid of numbers         Heatmap
//	big letters, logo                BigText
//	dump any value while debugging   Inspect
//	busy indicator, loading          Spinner
//	output of a command under a
//	spinner, log tail, last lines    Spinner.WithTail
//	progress bar, download, copy     Progress
//	text of the final line, success
//	text, failure text               WithSuccessText, WithFailText
//	multi spinner, parallel tasks    start several Spinners or Progress bars
//	dashboard, live table, redraw    Area
//	a run in steps, a wizard         Flow
//	center live printers, prompts
//	and everything else, a column    Inset
//	clear the screen, slide show     Clear
//	a spinner that vanishes          Spinner.WithTransient
//	yes/no question                  Confirm
//	timeout for a question           ShowContext, see "Signals, cancel,
//	                                 timeout and interrupt"
//	text input, form field           Input
//	password, token, secret          Input.WithSecret
//	several lines of text            Input.WithMultiline
//	number input                     NumberInput
//	menu, choose one, search,
//	autocomplete                     Select (typing filters)
//	checkboxes, choose several,
//	preselected options              MultiSelect, MultiSelect.WithDefault
//	pause, press any key             Continue, Continue.WithAnyKey
//	bold, color, inline code, link   Bold, Accent, Code, Link and friends
//	logging with slog                LogHandler
//	quiet, silent                    Output.WithQuiet
//	verbose                          Debug with Output.WithDebug
//	no colors, ASCII only, width     Output.WithColorLevel, WithGlyphs, WithWidth
//	brand colors, theme              Theme, Output.WithTheme
//	one fixed color that ignores
//	the theme, a brand color         FixedTone
//	data on stdout, UI on stderr     SetDefault(New(os.Stderr))
//	plain text into a file, at a
//	fixed width, never colors        NewStack(v).WithWidth(80).WriteTo(f)
//	print into a buffer              WriteTo, New
//	a component of your own          Viewer, Canvas
//	cut, truncate, wrap or center
//	text in your own component       Canvas.Truncate, Paragraph, Stack
//	tests                            package ptermtest
//
// PTerm does not render Markdown and has no full-screen application loop.
//
// # How the API is built
//
// Six rules cover the whole package.
//
// Create. Every component comes from a constructor that starts with New and
// takes the required input: NewTable(rows), NewSpinner(text),
// NewConfirm(question). The ready-made values are the six statuses [Info],
// [Success], [Warning], [Error], [Fatal] and [Debug]. Presets of a type are
// functions named after it: [ThemeDark], [GlyphsASCII].
//
// Configure. Options are methods that start with With. They return a
// changed copy and never modify the value they are called on, so a
// configured value can be kept and reused. An option of the same name has
// the same parameters and the same meaning on every type. Records you pass
// in as data, such as [Pair], [Node] and [DataPoint], are plain structs;
// write them with field names.
//
// Print. A printer has Render, String, View and WriteTo, see "Printing"
// below. The statuses print in the style of fmt instead: Println, Printf
// and so on. [Error] and [Fatal] print a block, the other four one line.
//
// Compose. Every printer is a [Viewer], and containers take Viewers and
// strings as content. A [Flow] frames a stretch of the program: everything
// printed while it is open joins its rail, with no change to the printing
// code; an [Inset] keeps it in a column of the terminal the same way. See
// "Composition" below.
//
// Start. A live printer, a flow and an inset have Start, which returns a
// handle to update and end them. A spinner, a flow and an inset also have
// Run, which wraps a function. StartContext and RunContext take a context. A live printer that
// ended collapses into one status line where it stood; WithSuccessText
// and WithFailText word that line for Run.
//
// Ask. A prompt has Show, which returns the answer and an error, and
// ShowContext. [Select] and [MultiSelect] return your own values, not
// strings. An answered prompt collapses into one line with the question
// and the answer. Where nobody can answer, in a pipe or under an agent, a
// prompt returns its default or [ErrNotInteractive] and never blocks; a
// [Continue] returns nil there.
//
// # Printing
//
// The four methods of a printer, here for a table t:
//
//	t.Render()        prints t on the default output, then a newline
//	t.String()        returns what Render would print, without the newline:
//	                  with the colors and the width of the default output
//	t.View(c)         returns t laid out for the Canvas c, see Viewer
//	t.WriteTo(w)      writes t and a newline to w and reports write errors
//
// To print on another output, hand the printer to it: out.Println(t).
//
// WriteTo depends on what w is. If w is an [Output], WriteTo prints on it
// exactly like out.Println(t), with its theme, glyphs, width and colors.
// Any other writer, such as a file or a buffer, gets plain text: no escape
// sequences, also not those of styled strings inside t, Unicode glyphs,
// and an unknown width, so nothing is wrapped or cut. No environment
// variable and no terminal changes that.
//
// Plain text into a file at a fixed width, never with colors, whatever the
// environment says, is therefore one chain. The width is the printer's
// own, and a [Stack] gives one to anything:
//
//	_, err := pterm.NewStack(report).WithWidth(80).WriteTo(file)
//
// A printer's WithWidth holds where the width is unknown, and never makes
// the printer wider than a known width it is given. A table that is wider
// than 80 columns shrinks and cuts its cells, see [Table].
//
// Statuses and live printers have no WriteTo. To send those into a file
// the same way, pin an output; the color level is a constant of the
// module atomicgo.dev/color:
//
//	out := pterm.New(file).
//		WithColorLevel(color.LevelNone). // import "atomicgo.dev/color"
//		WithGlyphs(pterm.GlyphsUnicode()).
//		WithEnvLook(false).
//		WithMode(pterm.ModeStatic).
//		WithWidth(80)
//
// Do not write String to a file: on a terminal it carries that terminal's
// colors and width. pterm.New(file) alone is not enough either: FORCE_COLOR
// colors it. Printing returns no errors, like the log package; WriteTo and
// [Output.Err] are the error paths.
//
// # Composition
//
// A [Viewer] renders itself for a [Canvas], which carries the width and
// the look of the output: glyphs, theme, colors. All printers are Viewers,
// and you can write your own. Live printers, prompts, flows and statuses
// are not: they act on an output over time.
//
// The containers [Section], [Stack], [Box], [Columns] and [Callout] take
// content operands. A content operand is a string, a Viewer, or any other
// value, which is formatted like [fmt.Sprint] does; an error shows its
// text, and a nil pointer, also one to a Viewer, shows as <nil>. A PTerm
// value that is not a Viewer, such as a [Spinner], shows as
// %!v(pterm.Spinner is not a Viewer). A status becomes content through its
// Sprint method:
//
//	pterm.NewSection("Deploy",
//		pterm.Success.Sprint("Deployed api"),
//		pterm.NewTable(rows).WithHeader(true),
//	).Render()
//
// Width flows from the outside in. Render asks the output for a Canvas and
// hands it to the outermost printer. A container subtracts what its frame,
// padding or indent needs and renders its content on a narrower Canvas, so
// a table inside a box inside columns wraps to the space it really has. A
// string operand is already laid out; it is wrapped when it is too wide. To
// keep content adaptive, pass the printer, not its String.
//
//	pterm.NewBox(
//		pterm.NewTable(rows).WithHeader(true),
//	).WithTitle("Services").Render()
//
//	pterm.NewColumns(
//		pterm.NewBox(before).WithTitle("Before"),
//		pterm.NewBox(after).WithTitle("After"),
//	).Render()
//
// A [Flow] composes differently: it is not a container you fill but a frame
// around a stretch of your program. While a flow is open, everything
// printed through its output joins the flow's rail, with no change to the
// printing code: marks sit on the rail, blocks stand behind it, and a
// section becomes a heading on it.
//
//	err := pterm.NewFlow("Deploy api").Run(func() error {
//		if err := pterm.NewSpinner("Building image").Run(build); err != nil {
//			return err
//		}
//		pterm.NewSection("Plan", pterm.NewTable(plan).WithHeader(true)).Render()
//		ok, err := pterm.NewConfirm("Deploy api to production?").Show()
//		// ...
//	})
//
// # Blank lines
//
// PTerm prints a blank line of its own in two places. A [Section] gets one
// before its heading, unless nothing was printed before it. A [Header] owes
// one after its rule: the blank line goes in front of whatever is printed
// next, so a program that ends with a header ends with its rule. A blank
// line that is there already counts: after pterm.Println() a section gets
// no second one, and pterm.Println() after a header is the blank line the
// header owes. Every other blank line is yours: pterm.Println().
//
// What was printed before is known for each destination: a terminal, a
// file or a pipe. Standard output and standard error of one terminal are
// one destination; a file or a pipe that both go to counts as two, and
// what another program printed on the terminal is unknown. Every way of
// printing on an [Output] counts: Println, Print without a line end,
// Printf, the Output as an io.Writer, WriteTo with the Output, statuses,
// live printers and prompts. A section printed while a live printer runs
// stands above it with its blank line. String and WriteTo to any other
// writer know nothing of what came before and render as at the top. After
// [Clear] on a terminal, nothing was printed before.
//
// Inside a container the same holds: operands follow each other without a
// blank line, except in front of a section that is not the first operand
// and after a header. [Stack.WithGap] sets a fixed number of blank lines
// between all operands instead. Inside an open [Flow] the flow sets the
// blank lines and the caller adds none; once it closed, its end line is
// what was printed before.
//
// # Outputs
//
// Everything prints on an [Output]. The package-level functions, Render and
// every status, live printer and prompt without an output of its own use
// [Default], which writes to os.Stdout and os.Stderr. [New] makes an
// isolated output. [Warning], [Error], [Fatal] and a [LogHandler] write to
// the stderr writer of their output, everything else to its main writer.
//
// Print through PTerm while a live printer or a flow is active: [Println],
// a printer, or the Output itself as an io.Writer. Such output appears above
// spinners and inside the rail. Text written straight to os.Stdout does
// not know about them.
//
// The usual flags of a command-line program, each as one line:
//
//	--json       pterm.SetDefault(pterm.New(os.Stderr))
//	             everything PTerm prints goes to stderr, stdout is for data
//	--quiet      pterm.SetDefault(pterm.Default().WithQuiet(true))
//	             only warnings, errors and prompts are left
//	--verbose    pterm.SetDefault(pterm.Default().WithDebug(true))
//	             pterm.Debug lines show
//	--no-color   pterm.SetDefault(pterm.Default().WithColorLevel(color.LevelMono))
//	             bold and underline stay; color.LevelNone removes them too
//	--yes        do not call the prompt; PTerm has no switch for it
//
// Several settings chain into one call: Default().WithQuiet(q).WithDebug(v).
// A program that only wants its live printers and prompts off stdout sets
// [Output.WithLiveOnStderr] instead of moving everything.
//
// An output is interactive or static, see [Mode], and has a color level
// and a table of [Glyphs]. All three are detected and can be set.
//
// # Colors and themes
//
// Printers have no colors, they have tones. A [Tone] names a role such as
// [ToneAccent] or [ToneDanger], and the [Theme] of the output gives it a
// color at print time. Body text keeps the terminal's own foreground. A
// theme also sets a few distances, see [Space], and the output's [Glyphs]
// table sets the marks.
//
// For text of your own, a helper for each tone you would use inline:
//
//	helper          tone          for
//	Primary(...)    TonePrimary   headings, the name of the thing
//	Accent(...)     ToneAccent    values worth noticing
//	Code(...)       ToneCode      commands, flags, file names, key names
//	Muted(...)      ToneMuted     labels and text that matters less
//	Faint(...)      ToneFaint     hints, units, timings; the quietest
//
// The other tones have no helper: [Tone.Sprint] colors text in any tone.
// [Bold], [Italic], [Underline] and [Strikethrough] set an attribute, a
// [Style] combines tones and attributes, and [Link] makes a hyperlink.
// These functions resolve colors for the default output when they are
// called. Inside a [Viewer], use the methods of the [Canvas] instead.
//
// PTerm has no color constants. Fixed colors, color levels and everything
// else about raw colors live in the module atomicgo.dev/color. A fixed
// color enters PTerm through [FixedTone] or [Theme.WithColor]:
//
//	pterm.NewBadge("HOT").WithTone(pterm.FixedTone(color.Hex(0xFF8C00)))
//
// # Environment variables
//
// The person running a program can adjust its output. This table is the
// one place that states what wins; "option" is a With method of [Output].
//
//	setting      option           variables                    first that applies
//	theme        WithTheme        PTERM_THEME,                 variable, option,
//	                              PTERM_THEME_<TONE>           terminal background
//	glyphs       WithGlyphs       PTERM_GLYPHS                 variable, option,
//	                                                           locale and TERM
//	mode         WithMode         PTERM_MODE, then CI,         option, variable,
//	                              AI_AGENT, TERM=dumb          is it a terminal
//	width        WithWidth        PTERM_WIDTH                  option, variable,
//	                                                           terminal
//	color level  WithColorLevel   NO_COLOR, FORCE_COLOR,       option, variables,
//	                              CLICOLOR_FORCE, CLICOLOR,    terminal
//	                              TERM=dumb
//
// Theme and glyphs are the look, and the look belongs to the person at the
// terminal: there the variable wins over the option. A program that must
// keep its look sets [Output.WithEnvLook] to false. For everything else
// the option in code wins. Every option can be put back to detection:
// WithTheme(ThemeAuto()), WithGlyphs(GlyphsAuto()), WithMode(ModeAuto),
// WithWidth(0) and [Output.WithColorLevelAuto].
//
// The variables of PTerm:
//
//	PTERM_THEME         auto, dark, light or ansi. dark and light pick that
//	                    side of the theme in use, whatever the background;
//	                    ansi draws every tone with the 16 colors of the
//	                    terminal's own palette.
//	PTERM_THEME_<TONE>  color of one tone: PTERM_THEME_ACCENT=#4fd6c8.
//	                    The value is read by color.Parse: a hex color with
//	                    six digits (#4fd6c8 or 4fd6c8) or with "#" and
//	                    three (#4dc), a color name (cyan, bright-blue), or
//	                    a palette index (0 to 255). Three hex digits need
//	                    the "#": 111 is palette entry 111. The tones are
//	                    PRIMARY, ACCENT, SUCCESS, WARNING, DANGER, INFO,
//	                    CODE, MUTED, FAINT, BORDER and BADGE_TEXT. A
//	                    FixedTone is never replaced.
//	PTERM_GLYPHS        auto, unicode or ascii
//	PTERM_MODE          auto, interactive or static
//	PTERM_WIDTH         layout width in terminal columns
//
// The common conventions, and the color level each one gives:
//
//	NO_COLOR            any value that is not empty: no colors. On a
//	                    terminal bold and underline stay (color.LevelMono),
//	                    elsewhere nothing is styled (color.LevelNone).
//	FORCE_COLOR         colors even when the writer is not a terminal: at
//	                    least 16 colors, with 2 at least 256, with 3 or
//	                    more 24-bit. 0 and false switch colors off like
//	                    NO_COLOR.
//	CLICOLOR_FORCE      anything but 0: like FORCE_COLOR=1
//	CLICOLOR            0 switches colors off like NO_COLOR
//	TERM=dumb           no styling at all, ASCII glyphs, static mode
//	CI                  static mode
//	AI_AGENT            a coding agent runs the program: static mode. The
//	                    variables that single tools set count too: AGENT,
//	                    CURSOR_AGENT, GEMINI_CLI, CODEX_CI, CODEX_THREAD_ID,
//	                    CODEX_SANDBOX, COPILOT_CLI, AUGMENT_AGENT,
//	                    CLINE_ACTIVE, QWEN_CODE, OPENCODE, GOOSE_TERMINAL,
//	                    AMP_CURRENT_THREAD_ID, ANTIGRAVITY_AGENT and
//	                    TRAE_AI_SHELL_ID.
//	COLORFGBG           hint for light or dark when the terminal is not
//	                    asked for its background
//	SSH_CONNECTION, SSH_TTY
//	                    the terminal is not asked for its background; a
//	                    late answer would land on the shell prompt
//
// Among the color variables NO_COLOR wins over FORCE_COLOR and
// CLICOLOR_FORCE, which win over CLICOLOR, which wins over what the
// terminal reports. A level set with SetLevel of the color module counts
// like the first of these variables: [Output.WithColorLevel] still wins.
// Debug output and the quiet switch have no variable; they are flags of
// the program.
//
// # Errors
//
// Printing returns no errors. Use WriteTo or [Output.Err] when a write
// error matters. Prompts return [ErrCanceled], [ErrInterrupted],
// [ErrInputClosed] and [ErrNotInteractive], and ShowContext also the cause
// of its context; test for them with [errors.Is].
//
// [ErrCanceled] and [ErrInterrupted] mean that the person left, and the
// prompt has printed its line: do not print them as an error. A timeout is
// not a PTerm error and there is no ErrTimeout: ShowContext and RunContext
// return [context.DeadlineExceeded], and the line on the screen reads
// "timed out".
//
// [Error] prints an error of yours as a block: the message, a hint and the
// errors it wraps. [ErrorWithHint] attaches the hint to the error where
// the cause is known.
//
// PTerm never panics and never ends the program, except for [Fatal], whose
// purpose that is, and for the signal handling described next.
//
// # Signals, cancel, timeout and interrupt
//
// Three words, three meanings. Canceled is a decision: the user pressed Esc
// in a prompt, the program called Cancel, or the context passed to
// StartContext, RunContext or ShowContext was canceled. Timed out is a
// deadline: that context ended because its deadline passed. Interrupted is
// a signal: SIGINT, SIGTERM, or Ctrl+C typed into a prompt.
//
// What stays on the screen is the same on every prompt, spinner, progress
// bar and flow:
//
//	canceled      ▲ text  canceled       a flow ends with "Canceled"
//	timed out     ▲ text  timed out      a flow ends with "Timed out"
//	interrupted   ▲ text  interrupted    a prompt shows "canceled" here too
//
// The words are fixed, so a test can assert on them. What is returned
// does not change with the line: ShowContext returns the cause of its
// context, which is [context.DeadlineExceeded] after a timeout, and
// RunContext returns what its function returned.
//
// On a signal PTerm puts the terminal back in order: live printers end
// with the interrupted line, the cursor returns, a prompt returns
// [ErrInterrupted]. Then it sends the signal to the process again, so a
// program without signal code ends with the usual exit status. On Windows
// a process cannot signal itself; there PTerm ends it with the exit status
// of Ctrl+C through the exit function of the output, see [Output.WithExit].
//
// A program that handles these signals itself, with signal.Notify or
// signal.NotifyContext, switches that last step off:
//
//	pterm.SetDefault(pterm.Default().WithSignalReraise(false))
//
// PTerm then only restores the terminal, also for Ctrl+C in a prompt: Show
// returns [ErrInterrupted], deferred functions run, and the process never
// ends inside a PTerm call. Pass the context of signal.NotifyContext to
// RunContext, StartContext and ShowContext, and what runs ends when the
// signal arrives.
//
// # Zero values, nil and odd arguments
//
// The zero value of a printer, a live printer or a prompt is the one its
// constructor returns for empty input: it renders nothing, or its frame
// alone. The zero value of a handle is one that has ended; every method
// does nothing. A handle must not be copied. A nil [*Output] is the
// default output, as an argument and as a receiver.
//
// An argument outside the range of an option is replaced by the nearest
// value that makes sense: a negative width, height, gap or count is 0, and
// 0 is the default where the option says so. A nil function restores the
// default of a function option. An enum value that is not one of the
// constants changes nothing. Nothing in this package panics on an argument.
//
// A printer keeps the slices and maps it is given and reads them when it
// renders. Do not change them while another goroutine uses the printer.
//
// # Concurrency
//
// PTerm never modifies a printer value, so one value is safe to share.
// The functions of this package, an [Output] and the handles of running
// live printers are safe for concurrent use.
package pterm
