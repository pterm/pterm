---
name: add-printer
description: Recipe and review checklist for a new PTerm printer, from the config type and its View to tests, golden files, examples and the contract registration. Load when adding a printer or component type to the root package, and when reviewing one.
metadata:
  internal: true
---

# Add a printer

A printer is one config type in one file, built like `Table`. Load `go-style` first; this skill adds the printer pattern on top of it. Then read the pattern in the code, which is the source of truth:

- `printer.go`, the comment "How a printer is built": the rules of a View.
- `table.go` with `table_test.go`: the reference static printer.
- `status.go`: a printer that leads with a mark and is no Viewer.
- `spinner.go` with its tests: a live printer.

## Steps

1. **Files.** `<name>.go` and `<name>_test.go` in the root package, named after the type (`badge.go`). Godoc examples go where the `writing-examples` skill says.
2. **Type.** An opaque struct of unexported fields. The doc comment shows the output as an indented block, one line of use, the fit rules, and ends with what the zero value does. The constructor is `New<Name>(required input)`. It keeps the slices and maps it gets without copying, and its doc says so.
3. **Options.** `With*` methods on value receivers that return the changed copy. Each doc comment names the default. Clamp, never fail:
   - a negative size becomes 0: `t.width = max(columns, 0)`;
   - an enum value outside its constants returns the receiver unchanged;
   - an option that writes into a slice or map copies it first, as `Table.withColumn` does.
4. **View.** `View(c Canvas) string` is the printer. Everything that depends on the output comes from `c`:

   | Need | Call |
   |---|---|
   | width, 0 meaning unknown | `c.Width()`, or `ownWidth(c, own)` with a `WithWidth` of its own |
   | a color | `c.Sprint(tone, ...)`, `c.SprintStyle(style, ...)` |
   | a mark | `c.Glyph(GlyphSuccess)` |
   | a rule or a bar | `c.line(lineRule)`, `c.line(lineBar)` |
   | a distance | `c.Space(SpaceColumnGap)` |
   | display width, cutting | `c.Cells(s)`, `c.Truncate(s, n)`, `c.lk().ruler` |

   Caller text goes through `c.clean` once, where View takes it (`c.lk().cleanLine` for text that must stay on one line). Text the view made itself is not cleaned. A view never asks for the color level, the glyph set or the mode, holds no color or glyph literal, never prints and calls no function the caller passed in. It returns lines joined by `"\n"` without a trailing newline.
5. **Fit.** No line is wider than the width the view gets, down to width 1; the contract test checks 40, 20, 13, 7, 3 and 1. At width 0 nothing is wrapped, cut, padded or aligned. A frame that cannot fit a tiny width is cut with `clip(c, s, width)` as the last resort. Decide in which order the printer gives width up and write that order into its doc comment, as `Table` does.
6. **Verbs.** Three one-liners, with the doc line `See "Printing" in the package doc.`:

   ```go
   func (b Badge) Render()                            { render(b) }
   func (b Badge) String() string                     { return sprint(b) }
   func (b Badge) WriteTo(w io.Writer) (int64, error) { return writeTo(b, w) }
   ```

7. **Zero value.** It renders `""` or its frame alone and never panics.

## Printers that are no Viewer

A status line, a live printer and a prompt act on an output over time. They hand mark and text to the screen separately (see `Status` and `Spinner`) and get no View.

- `internal/screen` decides live or static and owns the cursor. A printer writes no cursor sequence of its own.
- Code on the screen's goroutine that calls caller code recovers, as `viewSafely` in `area.go` does: nothing else could.
- Ask the terminal anything (a size, a color) before a prompt starts reading keys. The key reader drops terminal answers while it listens.
- Every blocking call comes as a pair with a `Context` variant; a handle is a pointer whose zero value has ended and whose final methods are idempotent.

## Tests and the rest of the change

Every printer change ships all of these (AGENTS.md rule 9). The `internal-tests` skill has the how; the `writing-examples` skill has the rules for both kinds of example.

- **Snapshots.** `snapshot(t, name, show)` or `snapshotView(t, name, v)` from `main_test.go` in a `Test<Name>Snapshots` function: one golden file per variant of the standard matrix under `testdata/Test<Name>Snapshots/<case>/`. Read every golden file you commit.
- **Unit tests.** A table test of `View` on `Canvas{}.WithWidth(w)` per option, plus edge input: empty, one item, very many, very long, wide characters, styled input, a nested Viewer, control characters.
- **Contract.** Add the printer to `contractViewers` with content that stresses it, and its zero value to `zeroViewers`, both in `contract_test.go`.
- **Fuzz.** `Fuzz<Name>` over the caller text, run 30 s clean.
- **Live or interactive.** Tests on the virtual terminal under `testing/synctest`: frames, final lines, other output during the run, static mode, cancel, timeout, no goroutine left.
- **Godoc example.** `Example<Name>`, written as the `writing-examples` skill says.
- **Program.** `_examples/<name>/demo/main.go`, plus one folder per notable variant.
- **Screenshots.** Before and after, see the `change-printer-look` skill.
- **API baseline.** Where `testdata/api/pterm.txt` exists, a new exported name fails `task api-diff`: run `task api-update` and commit the changed baseline with the printer.

## Review checklist

Run the go-style review checks, then these:

1. The doc comment shows the output, names every default and states what the zero value does.
2. View takes width, tones, glyphs, lines, distances and widths from the canvas only; no literal color or glyph, no check of level, glyph set or mode.
3. Caller text is cleaned exactly once, where View takes it.
4. Width 0 cuts and wraps nothing; no line is wider than the canvas down to width 1.
5. Out-of-range option arguments clamp or are ignored; nothing panics.
6. The printer is in `contractViewers` and `zeroViewers`; snapshots, fuzz target, godoc example and `_examples/` program exist.
7. Every committed golden file was read, and the screenshots were compared before and after.
8. `task test`, `task lint`, `task examples` and `task api-diff` pass.
