# Migrate from v0.12 to v0.13

PTerm v0.13 is a rewrite with a new API. The import path is still `github.com/pterm/pterm`, but there is no compatibility layer, so code written for v0.12 does not compile until you change it.

v0.13 needs Go 1.27 or newer. To stay on v0.12 for now, pin its last release with `go get github.com/pterm/pterm@v0.12.85`.

## Prompt for a coding agent

To let a coding agent do the migration, start it in your project and paste this prompt:

```text wrap
Migrate this Go project from PTerm v0.12 to v0.13 (github.com/pterm/pterm). v0.13 is a rewrite: same import path, new API, no compatibility layer. The program must keep doing what it does today.

Prepare, before you edit any code:
1. Check that go.mod requires github.com/pterm/pterm v0.12. If it does not, stop and tell me.
2. Check that the git working tree is clean. If it is not, stop and ask me. Create a branch named pterm-v0.13.
3. Run `go version`. PTerm v0.13 needs Go 1.27. Go 1.21 and newer download it by themselves unless GOTOOLCHAIN is "local". If Go 1.27 is not available, stop and tell me.
4. Run `npx --yes skills add pterm/pterm --yes`. It writes the skills to .agents/skills/. If npx is missing or the command fails, download the files to a folder outside the project instead:
   https://raw.githubusercontent.com/pterm/pterm/main/skills/pterm-migrate-v0-13/SKILL.md
   https://raw.githubusercontent.com/pterm/pterm/main/skills/pterm/SKILL.md
   https://raw.githubusercontent.com/pterm/pterm/main/skills/pterm-testing/SKILL.md
5. Read pterm-migrate-v0-13 and pterm from the first line to the last. Read pterm-testing too if tests check what the program prints.
6. Run the build, the tests and the program, and keep the output to compare with later.
7. List every use of PTerm: all imports of pterm and pterm/putils, the project's own helpers around them, and files behind build tags. Run `go list -deps -f '{{.ImportPath}} {{.Imports}}' ./... | grep pterm/pterm` to see whether a package of another module imports PTerm. A build holds only one version of it, so if that package still uses the v0.12 API, stop and tell me.

Migrate:
8. Run `go get github.com/pterm/pterm@v0.13`. Run `go mod tidy` only when no file imports putils anymore, because that package is gone.
9. Change one package at a time, the ones that others import first. Follow the order of work in the skill, and build each package with `go build -gcflags=-e` before you start the next.
10. Raise Go versions below 1.27 in CI files and Dockerfiles.

Rules:
- Do not guess names. Look up what the skill does not answer with `go doc github.com/pterm/pterm.<Name>`.
- Change only what the migration needs. Keep texts, flags, exit codes and the order of the output.
- Do not delete a feature or a test to make the build pass. If something has no replacement, leave it for my decision and say so.
- Do not commit or push.

You are done when:
- No v0.12 name and no putils import is left.
- `go build ./...`, `go vet ./...` and `go test ./...` pass.
- You ran the program piped through cat, and in a terminal with PTERM_MODE=interactive and FORCE_COLOR=3, because PTerm prints static output without colors when an agent runs it. You compared both with the output from step 6, and nothing hangs.

Finish with a short summary: what you changed in each package, what looks different now, what I have to decide, and which checks you ran with their results. Mention the files that the skills command added.
```

## What changed

v0.12 kept its settings in package variables, and every printer had styles of its own. In v0.13 a printer is a value that you create with its input. Colors come from a theme that fits the background of the terminal, and settings belong to an output.

<!-- skill: The shape of the change -->

| v0.12 | v0.13 |
|---|---|
| `pterm.DefaultTable.WithHasHeader().WithData(d)` | `pterm.NewTable(d).WithHeader(true)`: constructors take the required input |
| `.Render()` returns `error` | `.Render()` returns nothing; `WriteTo(w)` returns the write error |
| `.Srender()` returns `(string, error)` | `.String()` |
| `.WithWriter(w)` on a printer | `pterm.New(w).Println(printer)`, or `printer.WriteTo(w)` |
| `.WithWriter(w)` on a live printer or prompt | `.WithOutput(pterm.New(w))` |
| `pterm.Info.Println` with a text prefix | the same call; a status leads with a mark (`●`, `✓`, `▲`) |
| `Start()` returns `(*Printer, error)` | `Start()` returns a handle (`*RunningSpinner`, `*RunningProgress`, `*RunningArea`) |
| `Show(text...)` returns a string | the question is a constructor argument; `Show()` returns your own type |
| `pterm.FgRed`, `pterm.NewRGB`, `Style{...}` | role tones (`pterm.ToneDanger`), fixed colors from `atomicgo.dev/color` |
| global switches (`DisableColor()`, `EnableDebugMessages()`) | an output: `pterm.SetDefault(pterm.Default().With...)` |

<!-- /skill -->

## Steps

1. Upgrade PTerm:

   ```sh
   go get github.com/pterm/pterm@v0.13
   ```

2. Run `go build -gcflags=-e ./...` to see all errors, and fix them. Start with global settings and outputs, then go on with status lines, printers, live printers, prompts, colors and logging.

   If an error is inside another module, that module still uses v0.12. A build holds only one version of PTerm, so it has to migrate first.
3. Replace what you used from `putils`. The package is gone, and the [tables](#old-and-new-names) name the replacement of each function.
4. Run `go mod tidy`. It fails while a file still imports `putils`.
5. Look for `fmt.Print` in code that runs during a spinner, a progress bar or an area. Use `pterm.Println` there, because `fmt.Print` breaks the display.
6. Read [Changed behavior](#changed-behavior), then [check the result](#check-the-result).

## Before and after

### Tables

v0.12:

```go nocompile
err := pterm.DefaultTable.WithHasHeader().WithBoxed().WithData(pterm.TableData{
	{"Name", "Status"},
	{"api", "running"},
}).Render()
```

v0.13:

```go
pterm.NewTable([][]string{
	{"Name", "Status"},
	{"api", "running"},
}).WithHeader(true).WithBorder(pterm.BorderRounded).Render()
```

### Spinners

v0.12:

```go nocompile
spinner, _ := pterm.DefaultSpinner.Start("Building")
spinner.UpdateText("Linking")
spinner.Success("Built")
```

v0.13:

```go
spinner := pterm.NewSpinner("Building").Start()
spinner.Update("Linking")
spinner.Success("Built")
```

### Progress bars

A bar does not stop at its total anymore. End it yourself:

v0.12:

```go nocompile
bar, _ := pterm.DefaultProgressbar.WithTotal(len(files)).WithTitle("Uploading").Start()
for _, file := range files {
	upload(file)
	bar.Increment()
}
```

v0.13:

```go
files := []string{"a.txt", "b.txt"}
upload := func(file string) {}

bar := pterm.NewProgress("Uploading", int64(len(files))).Start()
for _, file := range files {
	upload(file)
	bar.Add(1)
}
bar.Success("Uploaded")
```

### Prompts

v0.12:

```go nocompile
region, _ := pterm.DefaultInteractiveSelect.
	WithOptions([]string{"eu-central-1", "eu-west-1"}).
	Show("Region")
```

v0.13:

```go
region, err := pterm.NewSelect("Region", []string{"eu-central-1", "eu-west-1"}).Show()
if err != nil {
	return // canceled, interrupted, or no terminal to ask in
}

pterm.Info.Println("Deploying to", region)
```

### Colors

v0.12:

```go nocompile
pterm.Println(pterm.Red("failed"), pterm.LightCyan("api"))
```

v0.13:

```go
pterm.Println(pterm.ToneDanger.Sprint("failed"), pterm.Accent("api"))
```

### Logging

v0.12:

```go nocompile
logger := pterm.DefaultLogger.WithLevel(pterm.LogLevelDebug)
logger.Info("listening", logger.Args("port", 8080))
```

v0.13 has no logger of its own. It has a handler for `log/slog`:

```go
logger := slog.New(pterm.NewLogHandler().WithMinLevel(slog.LevelDebug))
logger.Info("listening", "port", 8080)
```

## Changed behavior

This code compiles in both versions or has an obvious replacement, but it does something else now:

<!-- skill: Behavior that changed under the same idea -->

- `Warning`, `Error` and `Fatal` print to stderr, not stdout.
- In a pipe, in CI and under a coding agent, output is static: a spinner prints a start and a final line, and a prompt returns its default or `ErrNotInteractive` instead of waiting. Under a coding agent the output also has no colors, on a terminal too, unless `FORCE_COLOR` is set.
- A progress bar does not end at its total: finish it with `Success`, `Fail`, `Warning` or `Stop`.
- `Stop` on a spinner, or on a bar short of its total, leaves a quiet "stopped" line, not a success. A bar that reached its total ends with the success line.
- `Error.Println(err)` prints a block with the hint and the wrapped causes; attach a hint with `pterm.ErrorWithHint(err, hint)`.
- A table prints its header in capitals and aligns columns of numbers right.
- Text wider than the terminal wraps and tables shrink to fit; with an unknown width (a pipe) nothing is cut.

<!-- /skill -->

## Old and new names

### Printers

<!-- skill: Printers -->

| v0.12 | v0.13 |
|---|---|
| `DefaultTable`, `WithHasHeader`, `WithData` | `NewTable(rows).WithHeader(true)` |
| `WithBoxed` | `Table.WithBorder(BorderRounded)` |
| `WithAlternateRowStyle` | `Table.WithStripes(true)` |
| `WithRowSeparator` | `Table.WithRowLines(true)` |
| `WithRightAlignment` | `Table.WithColumnAlign(column, AlignRight)`; number columns align right by themselves |
| `WithCSVReader`, `putils.TableDataFromCSV` | `NewTableFromCSV(r)`, which also returns an error |
| `putils.TableFromStructSlice` | `NewTableFromStructs(items)` |
| `DefaultBox`, `WithTitle`, `WithTitleTopCenter` | `NewBox(content...).WithTitle(t).WithTitleAlign(AlignCenter)` |
| `WithTitleBottom*` | `Box.WithFooter(t)` |
| `WithLeftPadding` and the other sides | `Box.WithPadding(vertical, horizontal)` |
| `BoxStyle` | `Box.WithTone(tone)` |
| `DefaultPanel` | `NewColumns(cells...)`, one per row; `WithBoxPrinter` becomes `NewColumns(NewBox(a), NewBox(b))` |
| `DefaultPanel.WithPanels(Panels{...})` with several rows | `NewStack(NewColumns(a, b), NewColumns(c)).WithGap(1)`: a stack of rows |
| `DefaultCenter`, `putils.CenterText` | `NewStack(content...).WithAlign(AlignCenter)`; add `WithEachLine(true)` for `WithCenterEachLineSeparately()` and `putils.CenterText`, which center every line by itself; to center live printers and prompts too, `NewInset().WithWidth(n).Start()` |
| `DefaultSection.Println(t)` | `NewSection(t, content...).Render()`; `WithLevel(n)` |
| `DefaultHeader.Println(t)` | `NewHeader(t).Render()`; `WithBadge`, `WithDescription`, `WithTone` |
| `DefaultBox.Println(t)`, `DefaultCenter.Println(t)` and other printers used as a `Println` target | the printer built from the text: `NewBox(t).Render()`, `NewStack(t).WithAlign(AlignCenter).Render()` |
| `DefaultParagraph`, `WithMaxWidth` | `NewParagraph(text).WithWidth(n)` |
| `DefaultBulletList`, `BulletListItem{Level, Text}` | `NewList(items)`, or `NewListFromNodes(nodes)` with `Node{Text, Children}` |
| `putils.BulletListFromString` | `NewListFromIndented(text)` |
| `DefaultTree`, `TreeNode`, `putils.TreeFromLeveledList` | `NewTree(roots)` with `Node`, or `NewTreeFromIndented(text)`; the children of the invisible v0.12 root become the roots |
| `DefaultBarChart`, `Bar{Label, Value}` | `NewBarChart([]DataPoint{{Label: l, Value: v}})`; horizontal is the default, `WithVertical(true)` |
| `BarChart.WithHorizontal()` | drop it: horizontal is the default. A v0.12 chart without it was vertical and needs `WithVertical(true)` |
| `BarChart.WithShowValue()` | `BarChart.WithValues(true)` |
| `DefaultHeatmap` | `NewHeatmap(data)`, `WithAxes(x, y)`, `WithLegend` |
| `DefaultBigText`, `putils.LettersFromString` | `NewBigText(text)`, `WithGradient(tones...)` |
| `DefaultBasicText.Println` | `pterm.Println` |
| `Info`, `Success`, `Warning`, `Error`, `Fatal`, `Debug` | the same names, now `Status` values |
| `Info.Printfln(f, a...)`, `Info.Sprintfln(f, a...)`, `Info.Sprintln(a...)` on any status | `Info.Printf(f, a...)`, which adds the newline; `Info.Sprintf(f, a...)`, `Info.Sprint(a...)`, both without the newline |
| `pterm.Printfln(f, a...)` | `pterm.Println(fmt.Sprintf(f, a...))`; `pterm.Printf` adds no newline |
| `PrefixPrinter{Prefix: ...}` | `NewStatus(glyph)` or `Status.WithMark(unicode, ascii)` |
| `pterm.Success.Prefix = ...` and other changes to a package printer | `GlyphsAuto().WithGlyph(GlyphSuccess, unicode, ascii)`, installed with `Output.WithGlyphs`, or a status of your own |

<!-- /skill -->

### Live printers

<!-- skill: Live printers -->

| v0.12 | v0.13 |
|---|---|
| `DefaultSpinner.Start(text)` | `NewSpinner(text).Start()`, or `.Run(fn)` to wrap a function |
| `UpdateText(t)` | `RunningSpinner.Update(t)` |
| `WithRemoveWhenDone` | `WithTransient(true)` |
| `WithSequence`, `WithDelay` | `WithFrames(unicode, ascii)`, `WithInterval(d)` |
| `WithShowTimer` | `WithTimer(on)` |
| `DefaultProgressbar.WithTotal(n).WithTitle(t).Start()` | `NewProgress(t, int64(n)).Start()` |
| `Increment()`, `Add(n)` | `RunningProgress.Add(1)`, `Add(n)` |
| `UpdateTitle(t)` | `RunningProgress.Update(t)` |
| `WithShowCount`, `WithShowPercentage`, `WithShowElapsedTime` | `Progress.WithCount(true)`, `WithPercentage(true)`, `WithTimer(true)` |
| `putils.DownloadFileWithProgressbar` | `bar := NewProgress(t, size).WithBytes(true).Start()`, then `io.Copy(dst, bar.Reader(src))`. `RunningProgress.Write` prints log lines under the bar and counts nothing |
| `DefaultArea.Start()`, `Update(s)` | `NewArea().Start()`, `RunningArea.Update(content...)` |
| `WithFullscreen()`, `WithCenter()`, `WithRemoveWhenDone()` on the area | `Area.WithFullscreen(true)`, `WithCenter(true)`, `WithTransient(true)` |
| `putils.RunWithSpinner` | `Spinner.Run(fn)` |

<!-- /skill -->

### Prompts

<!-- skill: Prompts -->

| v0.12 | v0.13 |
|---|---|
| `DefaultInteractiveConfirm.Show(q)` | `NewConfirm(q).Show()` returns `(bool, error)`; `WithDefault`, `WithAnswers(yes, no)` |
| `DefaultInteractiveTextInput.Show(q)` | `NewInput(q).Show()` |
| `WithDefaultValue(v)` on the text input | `WithInitial(v)` for editable prefilled text, or `WithDefault(v)` for the answer to an empty submit |
| `WithMask("*")` | `Input.WithSecret(true)` |
| `WithMultiLine()` | `Input.WithMultiline(true)` |
| `DefaultInteractiveSelect.WithOptions(o).Show(q)` | `NewSelect(q, options).Show()`, generic: options can be your own type, labeled by `WithOptionLabel` |
| `DefaultInteractiveMultiselect` | `NewMultiSelect(q, options)`; `WithDefault(chosen)` |
| `WithDefaultOption(o)` on the select | `Select.WithDefault(o)` |
| `WithDefaultText(q)` on the confirm, select or multiselect | the question is the constructor argument: `NewConfirm(q)`, `NewSelect(q, options)`; on the continue prompt `NewContinue().WithText(q)` |
| `WithMaxHeight`, `WithFilter`, `WithFilterInputPlaceholder` | `WithMaxRows`, `WithFilter`, `WithPlaceholder` |
| `WithKeyConfirm`, `WithKeySelect` | `KeyMap.WithBinding(ActionSubmit, keys...)`, `ActionToggle`, passed with `WithKeyMap` |
| `DefaultInteractiveContinue` | `NewSelect` or `NewConfirm`; `NewContinue()` is now the "press enter to continue" pause |
| `WithOnInterruptFunc(fn)` | `Show` returns `ErrInterrupted` on an output with `WithSignalReraise(false)`; run the cleanup there |

<!-- /skill -->

### Colors, styles and themes

<!-- skill: Colors, styles, themes -->

| v0.12 | v0.13 |
|---|---|
| `pterm.FgRed.Sprint(s)` and the other color constants | a role: `pterm.ToneDanger.Sprint(s)`, `pterm.Accent(s)`, `pterm.Muted(s)` |
| `pterm.Red(s)`, `pterm.LightMagenta(s)`, `pterm.Gray(s)` and the other color functions | a role as for the constants: `pterm.ToneDanger.Sprint(s)`, `pterm.Accent(s)`, `pterm.Muted(s)`; where the exact color matters, `pterm.FixedTone(color.Red).Sprint(s)` |
| `pterm.NewRGB(r, g, b)`, `NewRGBFromHEX` | `pterm.FixedTone(color.RGB(r, g, b))`, `color.Hex(0x8B8CF9)`, `color.Parse("#8b8cf9")` |
| `pterm.NewStyle(pterm.FgRed, pterm.Bold)` | `pterm.NewStyle(pterm.ToneDanger).WithBold(true)` |
| `pterm.Bold.Sprint(s)` | `pterm.Bold(s)` (a function now) |
| `pterm.RemoveColorFromString(s)` | `color.Strip(s)` |
| `ThemeDefault`, `With*Style` of a theme | `pterm.ThemeAuto().WithColor(tone, c)`, installed with `Output.WithTheme` |
| `Checkmark`, `Selector` | `Glyphs.WithGlyph(GlyphCheckboxOn, ...)`, `GlyphPointer`, installed with `Output.WithGlyphs` |

`color` is `atomicgo.dev/color`. The `pterm-theming` skill covers tones, themes and glyphs.

<!-- /skill -->

### Settings and logging

<!-- skill: Global settings and logging -->

| v0.12 | v0.13 |
|---|---|
| `DisableColor()` | `SetDefault(Default().WithColorLevel(color.LevelMono))`; `LevelNone` removes bold too |
| `DisableStyling()`, `RawOutput` | `SetDefault(Default().WithColorLevel(color.LevelNone).WithMode(ModeStatic))` |
| `EnableDebugMessages()`, `PrintDebugMessages = true` | `SetDefault(Default().WithDebug(true))` |
| `DisableOutput()` | `SetDefault(New(io.Discard))`, or `WithQuiet(true)` to keep warnings and errors |
| `SetDefaultOutput(w)` | `SetDefault(New(w))` |
| `GetTerminalWidth()`, `GetTerminalSize()` | `Default().Width()`, `Height()`; 0 means unknown, there is no 80 fallback |
| `SetForcedTerminalSize(w, h)` | `Default().WithWidth(w).WithHeight(h)` |
| `PrintOnError(err)` | `if err != nil { pterm.Error.Println(err) }` |
| `PrintOnErrorf(format, err)` | `if err != nil { pterm.Error.Println(fmt.Errorf(format, err)) }` |
| `DefaultLogger`, `Logger.Info(msg, args)` | `slog.New(pterm.NewLogHandler())`, `logger.Info(msg, "key", value)` |
| `pterm.NewSlogHandler(logger)` | `pterm.NewLogHandler()`, configured on the handler itself |
| `WithLevel`, `WithCaller`, `WithTime`, `WithMaxWidth` | `LogHandler.WithMinLevel`, `WithSource`, `WithTime`, `WithWidth` |
| `LogFormatterJSON` | `slog.NewJSONHandler(w, nil)` |

<!-- /skill -->

## Dropped features

<!-- skill: Dropped -->

These have no counterpart with the same shape:

| v0.12 | Use this instead |
|---|---|
| `DefaultMultiPrinter` | start several spinners and bars; they stack by themselves |
| per-printer styles (`WithHeaderStyle`, `WithBoxStyle`, ...) | the printer's tone (`WithTone`) or the theme's role |
| `pterm.Sprint`, `pterm.Sprintf`, `pterm.Sprintln(a...)`, `pterm.Sprintfln(f, a...)` | `fmt.Sprint`, `fmt.Sprintf`, `fmt.Sprintln(a...)`, `fmt.Sprintf(f+"\n", a...)` |
| `pterm.Printo(a...)`, which overwrites the line | `NewSpinner(text).Start()` with `Update`, or `NewArea().Start()` with `Update` |
| `pterm.Fprint(w, a...)`, `pterm.Fprintln(w, a...)` | `pterm.New(w).Print(a...)`, `pterm.New(w).Println(a...)` |
| `RGB.Fade(min, max, current, end...)` | `pterm.FixedTone(color.NewGradient(from, to).At((current - min) / (max - min)))`. For block letters and heatmaps, `WithGradient(tones...)` |
| `WithScope(...)`, `WithShowLineNumber()` on a status | the scope into the text or `Status.WithHint`; source lines through `slog` and `LogHandler.WithSource(true)` |
| `Info()` on a running spinner | end with `Success`, `Warning`, `Fail` or `Stop` |
| `Header.WithFullWidth()` | nothing: the rule under a header always spans the width |
| `RecalculateTerminalSize()`, `FallbackTerminalWidth` | nothing: the size is read when something prints, and an unknown width cuts nothing |
| `putils.PrintAverageExecutionTime` | `time.Since` and `pterm.Info.Println`, or a benchmark |

<!-- /skill -->

## Check the result

1. Run `go build ./...`, `go vet ./...` and your tests. A test that compares output needs new expected text. The package `ptermtest` gives it a terminal in memory, see [Testing](https://pterm.sh/docs/testing/).
2. Run the program in a terminal and in these cases, and compare the output with what v0.12 printed:

   ```sh
   go run . | cat
   CI=1 go run .
   NO_COLOR=1 go run .
   PTERM_WIDTH=40 go run .
   ```

3. Run every command that asks a question without a terminal, for example in CI. A prompt returns its default there. If it has none, `Show` returns `pterm.ErrNotInteractive` and an empty answer.

If something from v0.12 is missing here, ask in the [discussions](https://github.com/pterm/pterm/discussions) or open an [issue](https://github.com/pterm/pterm/issues).
