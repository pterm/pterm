//nolint:revive // stub bodies leave their parameters unused; remove with the implementation
package pterm

import "atomicgo.dev/color"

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
	name string
}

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
	return Theme{name: "auto"}
}

// ThemeDark returns PTerm's palette for dark backgrounds.
func ThemeDark() Theme {
	return Theme{name: "dark"}
}

// ThemeLight returns PTerm's palette for light backgrounds.
func ThemeLight() Theme {
	return Theme{name: "light"}
}

// ThemeANSI returns a theme that uses only the 16 colors of the terminal's
// own palette, so output follows the color scheme the user configured in
// their terminal.
func ThemeANSI() Theme {
	return Theme{name: "ansi"}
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
	return t
}

// WithAdaptive returns a copy of the theme in which tone has one color on
// light backgrounds and another on dark ones. [ThemeAuto] picks between
// them with the terminal; [ThemeDark] and [ThemeLight] take their side.
// The tone is a role tone, as for [Theme.WithColor].
//
//	brand := color.Adaptive{Light: color.Hex(0x5B4FE0), Dark: color.Hex(0x8B8CF9)}
//	theme := pterm.ThemeAuto().WithAdaptive(pterm.TonePrimary, brand)
func (t Theme) WithAdaptive(tone Tone, pair color.Adaptive) Theme {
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
)

// String returns the name of the constant in lower case, such as "indent",
// and a text like Space(42) for a value that is none of them.
func (s Space) String() string {
	return ""
}

// WithSpace returns a copy of the theme in which the spacing token s is
// columns terminal columns wide. Printers with a spacing option of their
// own, such as [Columns.WithGap] and [Box.WithPadding], override the theme.
// It is the way to change the distance between the columns of every table
// and key-value list at once:
//
//	tight := pterm.ThemeAuto().WithSpace(pterm.SpaceColumnGap, 2)
func (t Theme) WithSpace(s Space, columns int) Theme {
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
	set int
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
	return Glyphs{set: 1}
}

// GlyphsASCII returns the table that always draws the ASCII forms, and
// lines and blocks in ASCII as well.
func GlyphsASCII() Glyphs {
	return Glyphs{set: 2}
}

// WithGlyph returns a copy of the table in which the mark name is drawn as
// unicode where the Unicode forms are in use and as ascii where the ASCII
// forms are. Always give both, so the fallback keeps working. A mark
// should be one terminal cell wide, or columns that hold it lose their
// alignment.
//
//	marks := pterm.GlyphsAuto().WithGlyph(pterm.GlyphError, "×", "x")
func (g Glyphs) WithGlyph(name Glyph, unicode, ascii string) Glyphs {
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
)

// String returns the name of the constant in lower case, such as "success",
// and a text like Glyph(42) for a value that is none of them.
func (g Glyph) String() string {
	return ""
}
