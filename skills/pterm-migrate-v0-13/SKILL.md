---
name: pterm-migrate-v0-13
description: Move a Go program from PTerm v0.12 to v0.13, with the mapping of old printers, options and colors to the new API, what was dropped and its replacement, a mechanical order of work and how to verify. Load when upgrading github.com/pterm/pterm to v0.13, or when code uses DefaultTable, DefaultSpinner, Srender, PrefixPrinter, InteractiveSelectPrinter, putils or other v0.12 names.
---

# Migrate from PTerm v0.12 to v0.13

v0.13 is a rewrite with a new API and no compatibility layer. The import path stays `github.com/pterm/pterm`; the module needs Go 1.27. Load the `pterm` skill for the new API itself; this skill maps the old one onto it. When a name is not below, `go doc github.com/pterm/pterm.<Type>` of the new version shows what exists.

## The shape of the change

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

### Before and after

```go nocompile
// v0.12
pterm.DefaultTable.WithHasHeader().WithBoxed().WithData(rows).Render()
s, _ := pterm.DefaultSpinner.Start("Building")
s.UpdateText("Linking")
s.Success("Built")
choice, _ := pterm.DefaultInteractiveSelect.WithOptions(regions).Show("Region")
```

```go
rows := [][]string{{"Name", "Status"}, {"api", "running"}}
regions := []string{"eu-central-1", "eu-west-1"}

pterm.NewTable(rows).WithHeader(true).WithBorder(pterm.BorderRounded).Render()

s := pterm.NewSpinner("Building").Start()
s.Update("Linking")
s.Success("Built")

choice, err := pterm.NewSelect("Region", regions).Show()
if err != nil {
	return
}

pterm.Info.Println("Deploying to", choice)
```

## Printers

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

## Live printers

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

## Prompts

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

## Colors, styles, themes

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

## Global settings and logging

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

## Dropped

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

## Behavior that changed under the same idea

- `Warning`, `Error` and `Fatal` print to stderr, not stdout.
- In a pipe, in CI and under a coding agent, output is static: a spinner prints a start and a final line, and a prompt returns its default or `ErrNotInteractive` instead of waiting. Under a coding agent the output also has no colors, on a terminal too, unless `FORCE_COLOR` is set.
- A progress bar does not end at its total: finish it with `Success`, `Fail`, `Warning` or `Stop`.
- `Stop` on a spinner, or on a bar short of its total, leaves a quiet "stopped" line, not a success. A bar that reached its total ends with the success line.
- `Error.Println(err)` prints a block with the hint and the wrapped causes; attach a hint with `pterm.ErrorWithHint(err, hint)`.
- A table prints its header in capitals and aligns columns of numbers right.
- Text wider than the terminal wraps and tables shrink to fit; with an unknown width (a pipe) nothing is cut.

## Order of work

1. Upgrade the module: `go get github.com/pterm/pterm@v0.13` (or the version the user names). It raises the `go` directive to 1.27. Leave `go mod tidy` for later: it fails while a file imports `putils`, which is gone.
2. Run `go build -gcflags=-e ./...`, which lists all compile errors and not only the first ten of a package. They are the work list. An error inside another module means that it still uses the v0.12 API; a build holds one version of PTerm, so that module has to migrate first. The calls that still compile (`Println`, `Printf` and `Sprint` of the six statuses, `pterm.Println`, `pterm.Printf`) keep their meaning.
3. Fix them in this order, so later steps compile against settled code: global settings and outputs, then statuses, then static printers, then live printers, then prompts, then colors and styles, then logging and `putils`.
4. Search for what compiles but reads wrong: `grep -rn 'fmt.Print' --include=*.go .` and check each print that can run while a spinner, a progress bar or an area is live. It must go through PTerm (`pterm.Println`, or the `Output` as an `io.Writer`), because a direct write breaks the live line.
5. Check every `Show()` whose error was ignored. Without a terminal it now returns `ErrNotInteractive` and an empty answer, so set a safe `WithDefault` or handle the error.
6. Run `go mod tidy`.
7. Delete what v0.13 does by itself: width fallbacks, `RecalculateTerminalSize` calls, CI checks that only turned spinners off, `MultiPrinter` setup.

## Verify

- `go build ./...` and `go vet ./...` pass.
- The tests pass. Tests that compared v0.12 output need new expected text; rewrite them with `ptermtest` (see the `pterm-testing` skill) instead of comparing raw escape codes.
- Run the program in a terminal, piped through `cat`, with `NO_COLOR=1`, with `CI=1` and at a narrow width (`PTERM_WIDTH=40`), and read each output: every status, table and prompt is where it was, and nothing waits for a key without a terminal.
