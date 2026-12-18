---
name: change-printer-look
description: How to change what an existing PTerm printer prints, from where the look is decided to the golden diff and the before/after screenshots. Load when changing colors, glyphs, spacing, wording or layout of output, when golden files change, and when reviewing such a change.
metadata:
  internal: true
---

# Change the look of a printer

A change to output is done when the code, the golden files and the screenshots agree and every output mode still reads. Load `go-style` before touching Go code and `frontend-design` before deciding anything visual.

## Where the look is decided

Change the look at the narrowest place that owns it. A change in a shared table restyles every printer, so it needs screenshots of all of them.

| What | Where | Reaches |
|---|---|---|
| the color of a role, per background and color level | `palette` in `theme.go` | every printer |
| a mark and its ASCII form | `builtinGlyphs` in `theme.go`, named by the `Glyph` constants | every printer that draws it |
| rule and bar lines | `lines` in `theme.go` | rules, table rules, callout and error bars |
| indent, column gap, block gap, padding | `spaceDefaults` in `theme.go`, read through `c.Space` | every printer |
| how 16 colors and no colors stand in for a color (dim, reverse, bold) | `look.ink` and `look.apply` in `look.go` | every printer |
| which part of one printer takes which tone, its spacing and wording | that printer's `View` | that printer |

A printer chooses tones, never colors: to make a part stand out, change the tone it uses, or the palette entry of that tone. Each palette entry carries a 24-bit color plus a 256-color and a 16-color pick made by eye; change all three together and check each one in its screenshot.

## House rules of the look

- The terminal owns body text: it stays in the default foreground. Color goes to marks, accents, borders and quiet text.
- Shape first, color second. Every state reads from a glyph, a word or bold before color; the no-color and 16-color outputs are designed, not leftovers.
- A mark sits in column 0 with a space after it, so text starts at column 2. A finished live printer, an answered prompt and a flow step all collapse into one status line: mark, text, two spaces, faint hint.
- Two spaces between a text and its hint, three between data columns (`SpaceColumnGap`), four between blocks side by side (`SpaceBlockGap`).
- Blank lines belong to the caller, except the two the package doc lists under "Blank lines". No printer ends in a blank line.
- Bold is for headings, titles, marks, the question and the focused option of a prompt, badge text, summary values and the end line of a flow.
- Built-in words are sentence case, American spelling (`canceled`), no trailing period, lowercase key names (`enter`, `ctrl+c`). The fixed words of endings (`canceled`, `timed out`, `interrupted`) are API: tests and users assert on them.

## What stays true in every mode

The snapshot matrix (`vttest.Variants`) is the list: true color on dark and on light, 256 colors, 16 colors, no color, ASCII glyphs, and 40 columns. Plus width 0 and static mode. After the change:

- Without color the output still tells success, warning and failure apart, by glyph and word.
- With 16 colors the grays are drawn dim and a badge in reverse; nothing depends on a gray of the 16.
- Every glyph and line has an ASCII form, and the ASCII output uses nothing else.
- At 40 columns and narrower nothing wraps under a mark; at width 0 nothing is cut, wrapped or aligned.
- On a light background every text role is as readable as on a dark one.

## Steps

1. Capture the before screenshots of the printer from the unchanged tree:

   ```sh
   task screenshots -- --example <printer> --out /tmp/look-before
   ```

2. Make the change at the place the table above names. Keep the doc comment's drawing of the output in step with it.
3. Rewrite the golden files of the printer as the `internal-tests` skill says, and read `git diff testdata/`. Every changed file must be one you expected; an unexpected golden change is a regression until you can explain it.
4. Update the `// Output:` blocks of the godoc examples that print this printer (`go test . -run Example` names them).
5. Capture the after screenshots with `--out /tmp/look-after` and compose the sheet:

   ```sh
   task screenshots -- --sheet <printer> --before /tmp/look-before --after /tmp/look-after --out /tmp/<printer>.png
   ```

   Look at it in dark and light. Screenshots never enter the repository; `.screenshots/`, the default output, is ignored by git.
6. Run `task test`, `task lint` and `task examples`.

`task screenshots -- --help` lists the other options, such as `--env PTERM_THEME={theme}` or a contact sheet of several printers.

## Review

A reviewer of a look change checks the golden diff file by file against the intent, opens the before/after sheet, and runs the checks of "What stays true in every mode" on the no-color, 16-color and ASCII golden files.
