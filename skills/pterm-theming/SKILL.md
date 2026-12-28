---
name: pterm-theming
description: Colors, themes, tones and glyphs in PTerm v0.13, with the PTERM_THEME, PTERM_GLYPHS, NO_COLOR and FORCE_COLOR variables and their precedence. Load when a program that uses PTerm needs brand colors, a light or dark look, custom marks, ASCII output, or fixed colors, or when its colors look wrong somewhere.
---

# Theming PTerm

PTerm has no color constants. Printers hold **tones**, which name a role (`ToneAccent`, `ToneDanger`), and the output's **theme** gives each role a color when something prints. So one program fits a dark and a light terminal, and a theme restyles every printer at once. Raw colors come from `atomicgo.dev/color`. The `pterm` skill covers the library as a whole; `go doc github.com/pterm/pterm` has the full tables under "Colors and themes" and "Environment variables". Complete programs are in the module: `_examples/theme/demo`, `_examples/theme/custom` and `_examples/theme/glyphs` below `go list -mod=readonly -m -f '{{.Dir}}' github.com/pterm/pterm`.

## Role tone or fixed color

| You want | Use |
|---|---|
| text that means something (ok, failed, a value, a command) | a role tone: `pterm.ToneSuccess.Sprint(...)`, `pterm.Accent(...)`, `pterm.Code(...)` |
| a printer in a role | its `WithTone` option: `pterm.NewBox(v).WithTone(pterm.ToneWarning)` |
| every heading in the brand color | the theme: `Theme.WithColor(pterm.TonePrimary, brand)` |
| one color that must never change (a logo, a brand name) | `pterm.FixedTone(color.Hex(0xFF5F00))` |

Prefer a role. A role follows the light background, the 16-color fallback and the user's `PTERM_THEME`; a fixed tone ignores all three, and a dark fixed color is unreadable on a dark terminal. Body text keeps the terminal's own foreground; leave it unstyled.

The roles: `TonePrimary` (titles, headings), `ToneAccent` (a value worth noticing), `ToneSuccess`, `ToneWarning`, `ToneDanger`, `ToneInfo`, `ToneCode` (commands, file names, keys), `ToneMuted` (labels), `ToneFaint` (hints, timings), `ToneBorder` (frames, rules), `ToneBadgeText` (text on a filled badge). `ToneDefault` is the terminal's foreground.

```go
title := pterm.NewStyle(pterm.TonePrimary).WithBold(true)
pterm.Println(title.Sprint("Release notes"))
pterm.Println("Run", pterm.Code("acme deploy"), "to ship", pterm.Accent("1.4.2"))
```

Inside a `Viewer`, color through the canvas (`c.Sprint(tone, ...)`, `c.SprintStyle(style, ...)`), so the text fits the output it renders for. The package helpers resolve for the default output.

## Themes

| Theme | Look |
|---|---|
| `pterm.ThemeAuto()` | the default: dark or light after the terminal's background |
| `pterm.ThemeDark()`, `pterm.ThemeLight()` | one side, whatever the background |
| `pterm.ThemeANSI()` | every role in the 16 colors of the terminal's own palette |

A brand theme starts from one of them and changes roles:

```go
brand := pterm.ThemeAuto().
	WithColor(pterm.TonePrimary, color.Hex(0x7C5CFF)).
	WithAdaptive(pterm.ToneAccent, color.Adaptive{Light: color.Hex(0x00707A), Dark: color.Hex(0x23CEC5)})

pterm.SetDefault(pterm.Default().WithTheme(brand))
pterm.NewSection("Deploy", "api 1.4.2 to production").Render()
```

- `WithColor` sets one color for both backgrounds. Use `WithAdaptive` for a color that needs a lighter and a darker form; check both on a real terminal.
- Terminals with fewer colors get the nearest color they show. A color can carry its own fallbacks: `color.Hex(0x7C5CFF).With256(color.Index(99)).With16(color.BrightBlue)`.
- `Theme.WithSpace(pterm.SpaceColumnGap, 2)` changes a distance for every printer.

### How the background is found

`ThemeAuto` asks the terminal for its background color once per process, before the first colored output, and waits at most 50 ms. It asks only on an interactive output, never over SSH (`SSH_CONNECTION` or `SSH_TTY`), where a late answer would land on the shell prompt. Without an answer it reads `COLORFGBG`; failing that it is dark. A signal during the question waits until the terminal is back in order. `PTERM_THEME=dark` or `light`, or a theme built on `ThemeDark()` or `ThemeLight()`, skips the question; do that where a terminal does not answer such queries, as some Windows consoles do, which can stall the first output.

## Environment variables and what wins

The look belongs to the person at the terminal: for theme and glyphs the variable wins over the option in code. For everything else the code wins.

| Setting | Option on `Output` | Variables | First that applies |
|---|---|---|---|
| theme | `WithTheme` | `PTERM_THEME`, `PTERM_THEME_<TONE>` | variable, option, terminal background |
| glyphs | `WithGlyphs` | `PTERM_GLYPHS` | variable, option, locale and `TERM` |
| mode | `WithMode` | `PTERM_MODE`, then `CI`, `AI_AGENT`, `TERM=dumb` | option, variable, is it a terminal |
| width | `WithWidth` | `PTERM_WIDTH` | option, variable, terminal |
| color level | `WithColorLevel` | `NO_COLOR`, `FORCE_COLOR`, `CLICOLOR_FORCE`, `CLICOLOR`, `AI_AGENT`, `TERM=dumb` | option, variables, terminal |

- `PTERM_THEME`: `auto`, `dark`, `light` or `ansi`. `PTERM_THEME_ACCENT=#4fd6c8` recolors one role (`PRIMARY`, `ACCENT`, `SUCCESS`, `WARNING`, `DANGER`, `INFO`, `CODE`, `MUTED`, `FAINT`, `BORDER`, `BADGE_TEXT`); the value is a hex color, a color name or a palette index. A `FixedTone` is never replaced.
- `PTERM_GLYPHS`: `auto`, `unicode` or `ascii`.
- Among the color variables `NO_COLOR` wins over `FORCE_COLOR` and `CLICOLOR_FORCE`, which win over `CLICOLOR`. `NO_COLOR` on a terminal keeps bold and underline (`color.LevelMono`); elsewhere nothing is styled.
- A program whose look must not change (brand output, a fixed report) sets `WithEnvLook(false)`: then `PTERM_THEME`, `PTERM_THEME_<TONE>` and `PTERM_GLYPHS` have no say.
- Every option goes back to detection with `WithTheme(pterm.ThemeAuto())`, `WithGlyphs(pterm.GlyphsAuto())`, `WithMode(pterm.ModeAuto)`, `WithWidth(0)` and `WithColorLevelAuto()`.

## Glyphs

Marks come from a `Glyphs` table, each in a Unicode and an ASCII form: `GlyphsAuto()` (the default: ASCII under `TERM=dumb`, a locale that is not UTF-8 or a legacy Windows console, Unicode elsewhere), `GlyphsUnicode()`, `GlyphsASCII()`. Replace a mark for the whole program, always with both forms and one cell wide:

```go
marks := pterm.GlyphsAuto().
	WithGlyph(pterm.GlyphError, "×", "x").
	WithGlyph(pterm.GlyphPointer, "›", ">")

pterm.SetDefault(pterm.Default().WithGlyphs(marks))
pterm.NewStatus(pterm.GlyphError).Println("api  health check failed")
```

`go doc github.com/pterm/pterm.Glyph` lists every mark. Lines, frames and the blocks of bars are not in the table; they turn ASCII together with it. A single status takes its own mark with `Status.WithMark(unicode, ascii)`.

## Check the result

Look at the output in each of these, on a dark and on a light terminal:

```sh
go run . | cat                     # static, no colors
NO_COLOR=1 go run .                # no colors, bold stays
PTERM_THEME=light go run .
PTERM_THEME=ansi go run .          # the terminal's 16 colors
PTERM_GLYPHS=ascii go run .
```

Every state must still read without color, from its mark and its words. For tests of colored output, see the `pterm-testing` skill (`StyledScreen`).
