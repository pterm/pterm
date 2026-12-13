package pterm

import (
	"fmt"
	"maps"

	"atomicgo.dev/color"
)

// A Theme maps every role tone, [TonePrimary] to [ToneBadgeText], to a
// color. Printers never hold colors, they hold tones, so one theme
// restyles all output. A theme also holds a few
// spacing tokens, see [Space].
//
// The built-in themes are [ThemeAuto], [ThemeDark], [ThemeLight] and
// [ThemeANSI]. Derive your own with [Theme.WithColor], [Theme.WithAdaptive]
// and [Theme.WithSpace], and install it with [Output.WithTheme]. Each
// built-in theme carries hand-tuned colors for 24-bit, 256-color and
// 16-color terminals.
//
//	brand := pterm.ThemeAuto().WithColor(pterm.TonePrimary, color.Hex(0x7C5CFF))
//	pterm.SetDefault(pterm.Default().WithTheme(brand))
//
// A theme recolors a role for the whole program. For one color that must
// not follow any theme, see [FixedTone].
//
// The person at the terminal can pick the base theme with PTERM_THEME and
// single tones with PTERM_THEME_<TONE>, unless the output turns that off
// with [Output.WithEnvLook].
//
// The zero Theme is [ThemeAuto].
type Theme struct {
	base themeBase

	// colors holds the colors that replace those of the base palette, by
	// role, and custom has a bit for each role that has one.
	colors [roleCount]color.Adaptive
	custom uint16

	// spaces holds the distances that replace the defaults, by token, and
	// spaced has a bit for each token that has one.
	spaces [spaceCount]int
	spaced uint8
}

// A themeBase names the palette a theme starts from.
type themeBase uint8

const (
	themeAuto themeBase = iota
	themeDark
	themeLight
	themeANSI
)

// ThemeAuto returns the default theme. It is [ThemeDark] on a dark terminal
// background and [ThemeLight] on a light one.
//
// PTerm asks the terminal for its background color once per process,
// before the first colored output, and waits at most 50ms for the answer.
// It asks only on an interactive output and not over SSH (SSH_CONNECTION
// or SSH_TTY set), where a late answer would land on the shell prompt.
// Without an answer it reads COLORFGBG, and failing that ThemeAuto is dark.
// Set PTERM_THEME to skip the question.
func ThemeAuto() Theme {
	return Theme{}
}

// ThemeDark returns PTerm's palette for dark backgrounds.
func ThemeDark() Theme {
	return Theme{base: themeDark}
}

// ThemeLight returns PTerm's palette for light backgrounds.
func ThemeLight() Theme {
	return Theme{base: themeLight}
}

// ThemeANSI returns a theme that uses only the 16 colors of the terminal's
// own palette, so output follows the color scheme the user configured in
// their terminal.
func ThemeANSI() Theme {
	return Theme{base: themeANSI}
}

// WithColor returns a copy of the theme in which tone has the color c, on
// dark and on light backgrounds alike. A theme is keyed by the role tones,
// the variables [TonePrimary] to [ToneBadgeText]. Setting [ToneDefault]
// has no effect, because body text always uses the terminal's own
// foreground, and neither has a [FixedTone], which is a color already and
// no role of a theme.
//
// Terminals with fewer colors get the nearest color they support, or the
// fallbacks c carries, see [color.Color.With256] and [color.Color.With16].
func (t Theme) WithColor(tone Tone, c color.Color) Theme {
	return t.WithAdaptive(tone, color.Adaptive{Light: c, Dark: c})
}

// WithAdaptive returns a copy of the theme in which tone has one color on
// light backgrounds and another on dark ones. [ThemeAuto] picks between
// them with the terminal; [ThemeDark] and [ThemeLight] take their side.
// The tone is a role tone, as for [Theme.WithColor].
//
//	brand := color.Adaptive{Light: color.Hex(0x5B4FE0), Dark: color.Hex(0x8B8CF9)}
//	theme := pterm.ThemeAuto().WithAdaptive(pterm.TonePrimary, brand)
func (t Theme) WithAdaptive(tone Tone, pair color.Adaptive) Theme {
	if tone.role == roleNone || tone.role >= roleCount {
		return t
	}

	t.colors[tone.role] = pair
	t.custom |= 1 << tone.role

	return t
}

// A Space is one of the distances a theme defines, in terminal columns.
// Change one with [Theme.WithSpace] and read one with [Canvas.Space].
//
// The zero Space names no distance: it measures 0 and setting it changes
// nothing.
type Space int

// The spacing tokens of a theme.
const (
	// SpaceIndent is the indent of content under the heading of a
	// [Section] and of each level of a nested [List]. The default is 2.
	SpaceIndent Space = iota + 1

	// SpaceColumnGap is the distance between columns of data: in a
	// [Table], a [KeyValue] list, [Definitions], the rows of a [Select]
	// and between the label and the bar of a chart. The default is 3.
	SpaceColumnGap

	// SpaceBlockGap is the distance between blocks set side by side with
	// [Columns]. The default is 4.
	SpaceBlockGap

	// SpacePadding is the blank space between a frame and its content on
	// the left and the right, as in a [Box]. The default is 1.
	SpacePadding

	spaceCount
)

// spaceNames are the names of the tokens as [Space.String] returns them,
// and spaceDefaults the distances of a theme that sets none.
var (
	spaceNames    = [spaceCount]string{SpaceIndent: "indent", SpaceColumnGap: "column_gap", SpaceBlockGap: "block_gap", SpacePadding: "padding"}
	spaceDefaults = [spaceCount]int{SpaceIndent: 2, SpaceColumnGap: 3, SpaceBlockGap: 4, SpacePadding: 1}
)

// String returns the name of the constant in lower case, such as "indent",
// and a text like Space(42) for a value that is none of them.
func (s Space) String() string {
	if s > 0 && s < spaceCount {
		return spaceNames[s]
	}

	return fmt.Sprintf("Space(%d)", int(s))
}

// WithSpace returns a copy of the theme in which the spacing token s is
// columns terminal columns wide. Printers with a spacing option of their
// own, such as [Columns.WithGap] and [Box.WithPadding], override the theme.
// It is the way to change the distance between the columns of every table
// and key-value list at once:
//
//	tight := pterm.ThemeAuto().WithSpace(pterm.SpaceColumnGap, 2)
//
// A distance lies within one line, so one above 4096 columns, wider than
// any terminal, counts as 4096.
func (t Theme) WithSpace(s Space, columns int) Theme {
	if s <= 0 || s >= spaceCount {
		return t
	}

	t.spaces[s] = capped(columns)
	t.spaced |= 1 << s

	return t
}

// Glyphs is the table of marks PTerm draws with: status marks, bullets,
// check boxes, the pointer of a list, arrows and separators. Every mark has
// a name, see [Glyph], and exists in a Unicode and an ASCII form. The
// Unicode forms need no special font and are never drawn as emoji.
//
// The built-in tables are [GlyphsAuto], [GlyphsUnicode] and [GlyphsASCII].
// Replace single marks with [Glyphs.WithGlyph] and install the table with
// [Output.WithGlyphs]. Lines (rules, frames, the rail of a [Flow], tree
// branches) and the blocks of bars and charts are not in the table; they
// switch to ASCII together with it.
//
// The zero Glyphs is [GlyphsAuto].
type Glyphs struct {
	set glyphSet

	// custom holds the marks that replace those of the built-in table. A
	// Glyphs value never writes into the map it shares with its copies.
	custom map[Glyph]glyphForms
}

// A glyphSet says which form of each mark a table draws.
type glyphSet uint8

const (
	glyphsAuto glyphSet = iota
	glyphsUnicode
	glyphsASCII
)

// glyphForms are the two forms of one mark.
type glyphForms struct {
	unicode, ascii string
}

// GlyphsAuto returns the default table. It draws the Unicode form of each
// mark, or the ASCII form where Unicode is unlikely to render: TERM=dumb,
// a locale that is not UTF-8, or a legacy Windows console. PTERM_GLYPHS
// set to unicode or ascii overrides the choice, for this table and for
// every other one.
func GlyphsAuto() Glyphs {
	return Glyphs{}
}

// GlyphsUnicode returns the table that always draws the Unicode forms.
func GlyphsUnicode() Glyphs {
	return Glyphs{set: glyphsUnicode}
}

// GlyphsASCII returns the table that always draws the ASCII forms, and
// lines and blocks in ASCII as well.
func GlyphsASCII() Glyphs {
	return Glyphs{set: glyphsASCII}
}

// WithGlyph returns a copy of the table in which the mark name is drawn as
// unicode where the Unicode forms are in use and as ascii where the ASCII
// forms are. Always give both, so the fallback keeps working. A mark
// should be one terminal cell wide, or columns that hold it lose their
// alignment.
//
//	marks := pterm.GlyphsAuto().WithGlyph(pterm.GlyphError, "×", "x")
func (g Glyphs) WithGlyph(name Glyph, unicode, ascii string) Glyphs {
	if name <= 0 || name >= glyphCount {
		return g
	}

	custom := make(map[Glyph]glyphForms, len(g.custom)+1)
	maps.Copy(custom, g.custom)
	custom[name] = glyphForms{unicode: unicode, ascii: ascii}
	g.custom = custom

	return g
}

// A Glyph names one mark of a [Glyphs] table. [Canvas.Glyph] returns the
// mark as an output draws it.
//
// The zero Glyph names no mark and is drawn as nothing.
type Glyph int

// The marks of a table, with their default Unicode and ASCII forms.
const (
	// GlyphSuccess marks what worked: [Success], a finished spinner, an
	// answered prompt. Default: ✓ and +.
	GlyphSuccess Glyph = iota + 1

	// GlyphError marks what failed: the title of an error block, a failed
	// spinner, a validation message. Default: ✗ and x.
	GlyphError

	// GlyphWarning marks what needs attention: [Warning], a canceled
	// prompt. Default: ▲ and !.
	GlyphWarning

	// GlyphInfo marks a neutral note: [Info]. Default: ● and *.
	GlyphInfo

	// GlyphDebug marks a diagnostic line: [Debug]. Default: ○ and ~.
	GlyphDebug

	// GlyphPending marks what has not happened yet: a pending item of a
	// [Checklist], the start line of a live printer on a static output, an
	// [EmptyState]. Default: ○ and o.
	GlyphPending

	// GlyphSkipped marks what was left out on purpose. Default: – and -.
	GlyphSkipped

	// GlyphQuestion leads the question of an open prompt. Default: ? in
	// both forms.
	GlyphQuestion

	// GlyphPointer points at the focused option of a [Select] or a
	// [MultiSelect] and leads a [Continue]. Default: ❯ and >.
	GlyphPointer

	// GlyphBullet leads the items of a [List]. Default: • and -.
	GlyphBullet

	// GlyphBulletSecond leads list items of the second level. Default: –
	// and -.
	GlyphBulletSecond

	// GlyphBulletThird leads list items of the third level and deeper.
	// Default: · and -.
	GlyphBulletThird

	// GlyphSeparator joins the parts of a [Summary] and of [KeyHints].
	// Default: · and a comma.
	GlyphSeparator

	// GlyphEllipsis ends text that was cut to fit. Default: … and three
	// dots.
	GlyphEllipsis

	// GlyphArrow leads the hint of an error block. Default: → and ->.
	GlyphArrow

	// GlyphArrowUp stands for the up key in key hints. Default: ↑ and
	// the word up.
	GlyphArrowUp

	// GlyphArrowDown stands for the down key in key hints. Default: ↓ and
	// the word down.
	GlyphArrowDown

	// GlyphCheckboxOn marks a ticked option of a [MultiSelect]. Default:
	// ◉ and [x].
	GlyphCheckboxOn

	// GlyphCheckboxOff marks an option that is not ticked. Default: ○ and
	// [ ].
	GlyphCheckboxOff

	// GlyphMask stands for each character of a secret [Input]. Default: •
	// and *.
	GlyphMask

	// GlyphSwatch is the color sample in the legend of a chart. Default:
	// ■ and #.
	GlyphSwatch

	glyphCount
)

// String returns the name of the constant in lower case, such as "success",
// and a text like Glyph(42) for a value that is none of them.
func (g Glyph) String() string {
	if g > 0 && g < glyphCount {
		return glyphNames[g]
	}

	return fmt.Sprintf("Glyph(%d)", int(g))
}

// glyphNames are the names of the marks as [Glyph.String] returns them.
var glyphNames = [glyphCount]string{
	GlyphSuccess:      "success",
	GlyphError:        "error",
	GlyphWarning:      "warning",
	GlyphInfo:         "info",
	GlyphDebug:        "debug",
	GlyphPending:      "pending",
	GlyphSkipped:      "skipped",
	GlyphQuestion:     "question",
	GlyphPointer:      "pointer",
	GlyphBullet:       "bullet",
	GlyphBulletSecond: "bullet_second",
	GlyphBulletThird:  "bullet_third",
	GlyphSeparator:    "separator",
	GlyphEllipsis:     "ellipsis",
	GlyphArrow:        "arrow",
	GlyphArrowUp:      "arrow_up",
	GlyphArrowDown:    "arrow_down",
	GlyphCheckboxOn:   "checkbox_on",
	GlyphCheckboxOff:  "checkbox_off",
	GlyphMask:         "mask",
	GlyphSwatch:       "swatch",
}

// builtinGlyphs are the default forms of the marks. Every Unicode form is
// one code point outside the Emoji property, so no terminal swaps in a
// color emoji, and none is East Asian Wide.
var builtinGlyphs = [glyphCount]glyphForms{
	GlyphSuccess:      {"✓", "+"},
	GlyphError:        {"✗", "x"},
	GlyphWarning:      {"▲", "!"},
	GlyphInfo:         {"●", "*"},
	GlyphDebug:        {"○", "~"},
	GlyphPending:      {"○", "o"},
	GlyphSkipped:      {"–", "-"},
	GlyphQuestion:     {"?", "?"},
	GlyphPointer:      {"❯", ">"},
	GlyphBullet:       {"•", "-"},
	GlyphBulletSecond: {"–", "-"},
	GlyphBulletThird:  {"·", "-"},
	GlyphSeparator:    {"·", ","},
	GlyphEllipsis:     {"…", "..."},
	GlyphArrow:        {"→", "->"},
	GlyphArrowUp:      {"↑", "up"},
	GlyphArrowDown:    {"↓", "down"},
	GlyphCheckboxOn:   {"◉", "[x]"},
	GlyphCheckboxOff:  {"○", "[ ]"},
	GlyphMask:         {"•", "*"},
	GlyphSwatch:       {"■", "#"},
}

// form returns the mark name in its ASCII or its Unicode form.
func (g Glyphs) form(name Glyph, ascii bool) string {
	if name <= 0 || name >= glyphCount {
		return ""
	}

	forms, ok := g.custom[name]
	if !ok {
		forms = builtinGlyphs[name]
	}

	if ascii {
		return forms.ascii
	}

	return forms.unicode
}

// A line names one of the glyphs that draw structure: rules, bars, the
// rail of a flow and the branches of a tree. They are not in the [Glyphs]
// table, because the shape of a frame is not a mark a program replaces;
// they turn ASCII together with it.
type line int

const (
	// lineRule is the hairline of a rule and of the rule under a table
	// header.
	lineRule line = iota

	// lineBar is the heavy bar in front of a callout and of an error block.
	lineBar

	// lineRailTop, lineRailMid and lineRailBottom are the start, the rail
	// and the end of a [Flow].
	lineRailTop
	lineRailMid
	lineRailBottom

	// lineTreeBranch leads a tree entry that has siblings below it, and
	// lineTreeLast the last entry of its parent. lineTreeStem passes an
	// entry whose parent has siblings below it, and lineTreeGap one whose
	// parent was the last. Each is three cells wide.
	lineTreeBranch
	lineTreeLast
	lineTreeStem
	lineTreeGap

	lineCount
)

// lines are the Unicode and ASCII forms of the structure glyphs. The ASCII
// ends of a rail are a dot and an apostrophe, so that they cannot be taken
// for the success mark.
var lines = [lineCount]glyphForms{
	lineRule:       {"─", "-"},
	lineBar:        {"┃", "|"},
	lineRailTop:    {"┌", "."},
	lineRailMid:    {"│", "|"},
	lineRailBottom: {"└", "'"},
	lineTreeBranch: {"├─ ", "|- "},
	lineTreeLast:   {"└─ ", "`- "},
	lineTreeStem:   {"│  ", "|  "},
	lineTreeGap:    {"   ", "   "},
}

// A grid is the set of glyphs that frames and rules a table or a box.
type grid struct {
	h, v                      string
	topLeft, top, topRight    string
	left, cross, right        string
	botLeft, bottom, botRight string
}

// grids are the Unicode forms of the border styles, and asciiGrid the one
// ASCII form of them all.
var (
	grids = [...]grid{
		BorderRounded: {"─", "│", "╭", "┬", "╮", "├", "┼", "┤", "╰", "┴", "╯"},
		BorderSquare:  {"─", "│", "┌", "┬", "┐", "├", "┼", "┤", "└", "┴", "┘"},
		BorderHeavy:   {"━", "┃", "┏", "┳", "┓", "┣", "╋", "┫", "┗", "┻", "┛"},
		BorderDouble:  {"═", "║", "╔", "╦", "╗", "╠", "╬", "╣", "╚", "╩", "╝"},
	}
	asciiGrid = grid{"-", "|", "+", "+", "+", "+", "+", "+", "+", "+", "+"}
)

// A blockSet is the set of block glyphs that draw data: bars, columns,
// tiles and letters. Like the lines, they are not in the [Glyphs] table and
// turn ASCII together with it.
type blockSet struct {
	// fill is the half-height block of a bar or a tile, track the hairline
	// a bar stands on, full the whole block of a column or a letter.
	fill, track, full string

	// upper is the upper half block, the top half of a cell of a pie disc
	// and the end of a column that hangs below the zero line.
	upper string

	// top and bottom are the upper and the lower half of a cell in a big
	// letter. ASCII has no half cells, so it draws the marks that sit high
	// and low in a cell.
	top, bottom string

	// ramp holds the eight heights of a sparkline and the tops of columns,
	// lowest first.
	ramp [8]string

	// heights stand in for the colors of a heatmap on an output with few
	// colors or none, lowest first.
	heights [5]string

	// shades tell the series of a grouped chart apart where colors cannot.
	shades [4]string

	// parts says whether the set draws parts of a cell, the eighths of
	// ramp and the half blocks, which the top of a column and a pie disc
	// need. ASCII draws a cell whole or not at all.
	parts bool
}

// blockSets are the Unicode and the ASCII blocks. ASCII has no half block,
// so a cell is either drawn or empty.
var blockSets = [2]blockSet{
	{
		fill: "▄", track: "▁", full: "█", upper: "▀",
		top: "▀", bottom: "▄",
		ramp:    [8]string{"▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"},
		heights: [5]string{"▁", "▂", "▄", "▆", "█"},
		shades:  [4]string{"█", "▓", "▒", "░"},
		parts:   true,
	},
	{
		fill: "=", track: "-", full: "#", upper: "#",
		top: "'", bottom: ".",
		ramp:    [8]string{"_", ".", ":", "-", "=", "+", "*", "#"},
		heights: [5]string{".", ":", "=", "*", "#"},
		shades:  [4]string{"=", "#", "+", ":"},
	},
}

// A swatch is one role of a palette: its color on a dark and on a light
// background. Each color carries the 256-color and the 16-color value that
// was chosen for it by eye, because the automatic conversion misses the
// contrast a text color needs on some of them.
type swatch struct {
	dark, light color.Color
}

// ink returns the 24-bit color rgb with the palette entry for 256 colors and
// the basic color for 16.
func ink(rgb uint32, index uint8, basic color.Color) color.Color {
	return color.Hex(rgb).With256(color.Index(index)).With16(basic)
}

// palette is the built-in palette of [ThemeDark] and [ThemeLight].
//
// The grays and the badge text have no basic color: any gray of the 16 is
// either the body color or unreadable on some terminal theme. Faint and
// border are drawn dim there and a badge in reverse video, see [look.ink]
// and [look.apply].
var palette = [roleCount]swatch{
	rolePrimary:   {ink(0x9891F8, 105, color.BrightBlue), ink(0x5A4BEB, 62, color.Blue)},
	roleAccent:    {ink(0x23CEC5, 44, color.Cyan), ink(0x00707A, 23, color.Cyan)},
	roleSuccess:   {ink(0x6EDF87, 78, color.Green), ink(0x057918, 22, color.Green)},
	roleWarning:   {ink(0xF4B63D, 214, color.Yellow), ink(0x92600B, 94, color.Yellow)},
	roleDanger:    {ink(0xFF6276, 204, color.BrightRed), ink(0xD10056, 161, color.Red)},
	roleInfo:      {ink(0x58B1FF, 75, color.BrightCyan), ink(0x0D6ABB, 25, color.Cyan)},
	roleCode:      {ink(0xE69AD8, 176, color.BrightMagenta), ink(0xA62BBF, 127, color.Magenta)},
	roleMuted:     {ink(0xB5B5BB, 249, color.None), ink(0x505357, 239, color.None)},
	roleFaint:     {ink(0x93959A, 246, color.None), ink(0x63666B, 241, color.None)},
	roleBorder:    {ink(0x5B5E62, 241, color.None), ink(0xB7B9BB, 250, color.None)},
	roleBadgeText: {ink(0x080E2C, 16, color.None), ink(0xFFFFFF, 231, color.None)},
}

// The ends of the lightness scale that the steps of a heat ramp blend
// toward. They are not printed.
var (
	rampBlack = color.RGB(0, 0, 0)
	rampWhite = color.RGB(255, 255, 255)
)

// heatRamp256 holds the 256-color entries of the heat ramp of the built-in
// primary color, lowest step first, on a light and on a dark background.
// They were checked by eye like the palette: the automatic conversion
// turns a dark step purple and gives two light steps neighbors that are
// hard to tell apart.
var heatRamp256 = [2][heatSteps]uint8{
	{189, 147, 105, 63, 56},
	{237, 60, 61, 105, 147},
}

// heatRamp returns the five steps of the primary color that a [Heatmap]
// draws with, lowest first: on a dark background three darker steps, the
// primary color and a lighter one, on a light background the other way
// round. The steps are blended in Oklab, so a theme with another primary
// color gets a ramp in its own hue.
func (t Theme) heatRamp(dark, ansi bool) [heatSteps]color.Color {
	p := t.color(rolePrimary, dark, ansi)

	steps := [heatSteps]color.Color{p.Mix(rampWhite, 0.79), p.Mix(rampWhite, 0.57), p.Mix(rampWhite, 0.32), p, p.Mix(rampBlack, 0.19)}
	if dark {
		steps = [heatSteps]color.Color{p.Mix(rampBlack, 0.49), p.Mix(rampBlack, 0.33), p.Mix(rampBlack, 0.18), p, p.Mix(rampWhite, 0.43)}
	}

	if t.custom&(1<<rolePrimary) != 0 || ansi {
		return steps
	}

	side := 0
	if dark {
		side = 1
	}

	for i, index := range heatRamp256[side] {
		steps[i] = steps[i].With256(color.Index(index))
	}

	return steps
}

// color returns the color of role r on a dark or a light background. With
// ansi it is the basic color of the role, at every color level.
func (t Theme) color(r role, dark, ansi bool) color.Color {
	if r == roleNone || r >= roleCount {
		return color.None
	}

	c := palette[r].light
	if dark {
		c = palette[r].dark
	}

	if t.custom&(1<<r) != 0 {
		c = t.colors[r].Pick(dark)
	}

	if ansi {
		return c.Convert(color.Level16)
	}

	return c
}

// space returns the distance s of the theme.
func (t Theme) space(s Space) int {
	if s <= 0 || s >= spaceCount {
		return 0
	}

	if t.spaced&(1<<s) != 0 {
		return t.spaces[s]
	}

	return spaceDefaults[s]
}
