---
name: pterm
description: Use PTerm v0.13 (github.com/pterm/pterm) for terminal output in Go, from picking the printer for a task to output modes, composition and the mistakes to avoid. Load when a Go program prints status lines, tables, trees, charts, spinners, progress bars or prompts with PTerm, or should.
---

# PTerm

PTerm prints good-looking terminal output with one import and no setup. This skill covers v0.13. Read the API of the version the program uses with `go doc`, which is always current:

```sh
go doc github.com/pterm/pterm          # the task map and the rules of the API
go doc github.com/pterm/pterm.Table    # one type, its output and options
```

Other skills: `pterm-testing` for tests of a program that prints with PTerm, `pterm-theming` for colors, themes and glyphs, `pterm-migrate-v0-13` for code written against v0.12 (`DefaultTable`, `Srender`, `InteractiveSelectPrinter` and the like).

## Pick the printer

| The program wants to say | Use |
|---|---|
| what happened, in one line | `Info`, `Success`, `Warning`, `Debug` |
| an error, with hint and causes | `Error` (a block), `Fatal` (and exit) |
| one failed item among many | `NewStatus(GlyphError)` |
| a heading with content under it | `NewSection` |
| a banner at the top | `NewHeader` |
| a note, a tip, an alert | `NewCallout` |
| rows of data, CSV, a slice of structs | `NewTable`, `NewTableFromCSV`, `NewTableFromStructs` |
| the properties of one thing | `NewKeyValue` |
| flags and their help, a glossary | `NewDefinitions` |
| a hierarchy | `NewTree`, `NewTreeFromIndented` |
| a list, a task list with states | `NewList`, `NewChecklist` |
| numbers as a picture | `NewBarChart`, `NewPieChart`, `NewMeter`, `NewSparkline`, `NewHeatmap` |
| counts at the end of a run | `NewSummary` |
| work of unknown length | `NewSpinner` |
| work of known length | `NewProgress` |
| a run in steps, a wizard | `NewFlow` |
| a region that redraws | `NewArea` |
| everything in a centered column, live printers and prompts included | `NewInset` |
| a fresh screen for each step of a show | `Clear` |
| yes or no | `NewConfirm` |
| text, a password | `NewInput`, `Input.WithSecret` |
| a number | `NewNumberInput` |
| one or several of a list | `NewSelect`, `NewMultiSelect` |
| logs through `slog` | `slog.New(pterm.NewLogHandler())` |

The package doc has the full table, with a line for every word people search for.

## The API at a glance

```go
rows := [][]string{{"Name", "Status"}, {"api", "running"}}

pterm.Success.Println("Deployed", pterm.Accent("api"), "to production") // statuses print like fmt
table := pterm.NewTable(rows).WithHeader(true)                          // New + required input, With* options
table.Render()                                                          // print on the default output
text := table.String()                                                  // the rendering, without the newline
_, err := table.WriteTo(os.Stdout)                                      // any writer, with the write error
err = pterm.NewSpinner("Building").Run(func() error { return nil })    // live: Run wraps a function
bar := pterm.NewProgress("Uploading", 10).Start()                       // or Start returns a handle
bar.Add(1)                                                              // count work done
_, err = io.Copy(io.Discard, bar.Reader(strings.NewReader("data")))     // or count bytes read through it, with WithBytes(true)
bar.Success()                                                           // final methods are idempotent
ok, err := pterm.NewConfirm("Deploy?").WithDefault(false).Show()        // prompts: Show returns (T, error)
if errors.Is(err, pterm.ErrCanceled) {                                  // errors are sentinels
	return
}

_, _ = text, ok
```

- Options are `With*` methods that return a changed copy; a configured value can be kept and reused.
- `Render`, `Println` and the statuses return no error. `WriteTo` and `Output.Err` are the error paths.
- Every blocking call has a `Context` variant: `RunContext`, `StartContext`, `ShowContext`.
- Everything prints on an `Output`. `pterm.Default()` writes to stdout and stderr; `pterm.New(w)` makes an isolated one. To print on another output, hand the printer to it: `out.Println(table)`. Statuses, live printers and prompts take it with `WithOutput(out)`.

## Output modes

An output is interactive or static, and PTerm decides by itself:

| Where it runs | What PTerm does |
|---|---|
| a terminal | colors that fit the background, spinners and prompts live |
| a pipe or a file | static, no escape sequences unless `FORCE_COLOR` is set, unknown width: nothing wrapped or cut |
| CI (`CI` is set) | static; colors only where the writer is a terminal or `FORCE_COLOR` asks |
| a coding agent (`AI_AGENT`, `AGENT` and the variables of single tools) | static, no escape sequences unless `FORCE_COLOR` is set, also on a terminal |
| `TERM=dumb` | static, no styling, ASCII glyphs |

Static means: a spinner or a progress bar prints one start line and one final line, an area prints its last content when it stops, and a prompt returns its default answer or `ErrNotInteractive`. Nothing waits for a key. A program that runs unattended gives every prompt a default, or asks only when `out.Interactive()` is true.

`Warning`, `Error`, `Fatal` and a `LogHandler` write to stderr; everything else to stdout. For a program whose stdout carries data:

```go
pterm.SetDefault(pterm.New(os.Stderr))                       // --json: everything PTerm prints goes to stderr
pterm.SetDefault(pterm.Default().WithLiveOnStderr(true))     // or only live printers and prompts
pterm.SetDefault(pterm.Default().WithQuiet(true))            // --quiet: warnings, errors and prompts stay
pterm.SetDefault(pterm.Default().WithDebug(true))            // --verbose: pterm.Debug lines show
pterm.SetDefault(pterm.Default().WithColorLevel(color.LevelMono)) // --no-color: bold and underline stay
```

`color` is `atomicgo.dev/color`. The environment variables a user can set (`PTERM_THEME`, `PTERM_GLYPHS`, `PTERM_MODE`, `PTERM_WIDTH`, `NO_COLOR`, `FORCE_COLOR`) and what wins are in the `pterm-theming` skill and the package doc.

## Composition

Every static printer is a `Viewer`: `View(c Canvas) string`. The containers `NewSection`, `NewStack`, `NewBox`, `NewColumns` and `NewCallout` take strings and Viewers as content, and width flows from the outside in, so a table in a box in columns wraps to the space it has. Pass the printer, not its `String()`, or it loses that.

```go
rows := [][]string{{"Name", "Status"}, {"api", "running"}, {"worker", "stopped"}}

pterm.NewSection("Services",
	pterm.Success.Sprint("2 services checked"),
	pterm.NewTable(rows).WithHeader(true),
).Render()

pterm.NewColumns(
	pterm.NewBox("eu-central-1").WithTitle("Primary"),
	pterm.NewBox("eu-west-1").WithTitle("Fallback"),
).Render()
```

A component of your own implements `Viewer` and takes everything that depends on the output from the canvas: `c.Width()`, `c.Sprint(tone, ...)`, `c.Glyph(...)`, `c.Cells(s)`, `c.Truncate(s, n)`. It renders what is inside it with the same canvas, narrowed with `c.WithWidth`. It never prints and never panics.

```go
type quota struct {
	team        string
	used, limit float64
}

func (q quota) View(c pterm.Canvas) string {
	mark := c.Sprint(pterm.ToneSuccess, c.Glyph(pterm.GlyphSuccess))
	if q.used > q.limit {
		mark = c.Sprint(pterm.ToneDanger, c.Glyph(pterm.GlyphError))
	}

	head := mark + " " + q.team + "  "

	return head + pterm.NewMeter(q.used, q.limit).View(c.WithWidth(c.Width()-c.Cells(head)))
}

func main() {
	pterm.NewBox(quota{"build", 412, 500}, quota{"deploy", 96, 90}).Render()
}
```

A `Flow` composes differently: it takes no content, and everything printed through its output while it is open joins its rail, with no change to the printing code. Live printers, prompts, flows and statuses are not Viewers and cannot be content.

```go
err := pterm.NewFlow("Deploy api").Run(func() error {
	if err := pterm.NewSpinner("Building image").Run(func() error { return nil }); err != nil {
		return err
	}

	ok, err := pterm.NewConfirm("Deploy to production?").WithDefault(true).Show()
	if err != nil {
		return err // Esc and Ctrl+C end the flow as canceled
	}

	if !ok {
		return pterm.ErrCanceled
	}

	pterm.Success.Println("Rolled out 5 replicas")

	return nil
})
if err != nil && !errors.Is(err, pterm.ErrCanceled) {
	pterm.Error.Println(err)
}
```

## Mistakes to avoid

- **Printing past PTerm while something is live.** `fmt.Println` during a spinner or a flow tears the line and misses the rail. Print with `pterm.Println`, a printer, or the `Output` as an `io.Writer`.
- **A prompt without a default in a program that runs in CI or under an agent.** It returns `ErrNotInteractive` there. Set `WithDefault`, or skip the prompt when `pterm.Default().Interactive()` is false.
- **Reporting a cancel as an error.** `ErrCanceled` and `ErrInterrupted` mean the person left, and the prompt has printed its line. Check them with `errors.Is` and return quietly.
- **`os.Exit` inside a prompt's validator or option function.** The terminal stays without echo. Return the error, and exit after `Show` returns.
- **Signal handling of your own without telling PTerm.** PTerm restores the terminal on SIGINT and SIGTERM, then sends the signal again so the program ends. A program with `signal.NotifyContext` calls `pterm.SetDefault(pterm.Default().WithSignalReraise(false))` and passes its context to `RunContext`, `StartContext` and `ShowContext`.
- **`String()` into a file.** It carries the colors and width of the terminal. Use `WriteTo(file)`, or `pterm.NewStack(v).WithWidth(80).WriteTo(file)` for a fixed width; `pterm.New(file)` alone still colors when `FORCE_COLOR` is set.
- **A blank line by hand around a section or a header.** A section gets one in front of it, unless nothing was printed before, and a header one behind it, also at the top level. A `pterm.Println()` there is not doubled, but it says nothing; keep `Println()` for the space between two tables, two boxes or two error blocks.
- **Centering a logo line by line.** `NewStack(...).WithAlign(pterm.AlignCenter)` centers each operand as one block, so a `BigText` keeps its shape; `WithEachLine(true)` is for plain text whose lines may each move.
- **Colors by hand.** PTerm has no color constants and printers take tones: `pterm.ToneSuccess.Sprint("running")`, `pterm.Accent(...)`, `WithTone(pterm.ToneWarning)`. Raw escape codes and hard-coded colors ignore the theme and the light background; keep `pterm.FixedTone` for a brand color that must not change.
- **Copying a handle.** `*RunningSpinner`, `*RunningProgress`, `*RunningArea`, `*RunningFlow` and `*RunningInset` are pointers; pass them, and `defer h.Stop()` right after `Start`.
- **v0.12 habits.** There is no `DefaultX` printer, no `Srender`, and `Render` returns no error. See `pterm-migrate-v0-13`.

## Known limits

- PTerm renders no Markdown and has no full-screen application loop. An `Area` redraws a region; it is no TUI framework.
- A prompt holds the terminal in raw mode. Ctrl+Z does not suspend the program while a prompt is open, and a signal that cannot be caught (SIGKILL) leaves the terminal without echo; the shell command `reset` repairs it.
- Where no theme is set, the first output on a terminal asks it for its background color. A Windows console that does not answer can stall that question; set `PTERM_THEME=dark` or a theme built on `ThemeDark()` or `ThemeLight()` (see `pterm-theming`).
- On Windows a process cannot signal itself: after Ctrl+C PTerm ends the program with the exit status of Ctrl+C through the output's exit function (`Output.WithExit`).
- A custom `Viewer` must not panic. Inside an `Area`, PTerm catches the panic and shows `%!v(PANIC=View method: ...)` in place of the content; elsewhere the panic reaches your code.
