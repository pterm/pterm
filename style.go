package pterm

import (
	"fmt"

	"atomicgo.dev/color"
)

// A Tone names a color by its role, not by its hue. The output's [Theme]
// turns a tone into a color when something is printed, so the same program
// fits dark and light terminals and follows a theme the user sets.
//
// Printers take tones in their WithTone option. For text of your own, use
// [Tone.Sprint], the helpers such as [Accent] and [Muted], or a [Style].
// Inside a [Viewer], use [Canvas.Sprint].
//
// A tone is one of two things: a role of the theme, which are the
// variables [TonePrimary], [ToneAccent] and the others below, or a fixed
// color, which [FixedTone] makes from a color of the module
// atomicgo.dev/color for the cases where a color must not follow the
// theme. PTerm has no color constants of its own.
//
// Tones are small values. Pass them by value and compare them with ==;
// they work as map keys and in a switch:
//
//	switch tone {
//	case pterm.ToneSuccess:
//		// ...
//	case pterm.ToneWarning, pterm.ToneDanger:
//		// ...
//	}
//
// The zero Tone is [ToneDefault], the terminal's own foreground color.
type Tone struct {
	role  role
	fixed color.Color
}

// A role is a slot of a theme. The zero role is the terminal's own
// foreground.
type role uint8

const (
	roleNone role = iota
	rolePrimary
	roleAccent
	roleSuccess
	roleWarning
	roleDanger
	roleInfo
	roleCode
	roleMuted
	roleFaint
	roleBorder
	roleBadgeText

	roleCount
)

// roleNames are the names of the roles as [Tone.String] returns them and as
// PTERM_THEME_<TONE> takes them in upper case.
var roleNames = [roleCount]string{
	roleNone:      "default",
	rolePrimary:   "primary",
	roleAccent:    "accent",
	roleSuccess:   "success",
	roleWarning:   "warning",
	roleDanger:    "danger",
	roleInfo:      "info",
	roleCode:      "code",
	roleMuted:     "muted",
	roleFaint:     "faint",
	roleBorder:    "border",
	roleBadgeText: "badge_text",
}

// The tones every theme defines. They are variables because a struct
// cannot be a constant. Treat them as constants: a program must not assign
// to one, which would change the color of that role for every package in
// the process. To change what a role looks like, change the theme, see
// [Theme.WithColor].
var (
	// ToneDefault is the terminal's own foreground color. Body text uses
	// it, and it is the zero value.
	ToneDefault = Tone{}

	// TonePrimary is the brand color: titles and headings.
	TonePrimary = Tone{role: rolePrimary}

	// ToneAccent marks a value worth noticing.
	ToneAccent = Tone{role: roleAccent}

	// ToneSuccess marks what worked.
	ToneSuccess = Tone{role: roleSuccess}

	// ToneWarning marks what needs attention.
	ToneWarning = Tone{role: roleWarning}

	// ToneDanger marks what failed or destroys something.
	ToneDanger = Tone{role: roleDanger}

	// ToneInfo marks neutral information.
	ToneInfo = Tone{role: roleInfo}

	// ToneCode marks inline code, commands, file names and key names, and
	// the arrow in front of the hint of an error block. Text set with a
	// WithHint option is not drawn in this tone; it is faint.
	ToneCode = Tone{role: roleCode}

	// ToneMuted is for quieter text that still has to be read: the labels
	// of key-value rows and charts, the text of debug and pending lines.
	ToneMuted = Tone{role: roleMuted}

	// ToneFaint is for the least important text: hints, timestamps,
	// placeholders. PTerm uses it where other libraries use the dim
	// attribute, which many terminals ignore.
	ToneFaint = Tone{role: roleFaint}

	// ToneBorder is for borders, rules and the empty part of bars.
	ToneBorder = Tone{role: roleBorder}

	// ToneBadgeText is for text on a filled background, as in a [Badge].
	ToneBadgeText = Tone{role: roleBadgeText}
)

// FixedTone returns a tone that is always the color c, whatever the theme:
// a brand color that must not change with the terminal or with
// PTERM_THEME. It goes wherever a tone goes, and colors text of your own:
//
//	orange := pterm.FixedTone(color.Hex(0xFF5F00)) // import "atomicgo.dev/color"
//	pterm.Println(orange.Sprint("Acme Cloud"))
//
// The color module makes colors with color.Hex and color.RGB.
//
// To recolor a role for the whole program, such as every heading, change
// the theme with [Theme.WithColor] instead.
//
// Terminals with fewer colors get the nearest color they support, or the
// fallbacks c carries, see [color.Color.With256] and [color.Color.With16].
//
// The color that is none, color.None, is the terminal's own foreground:
// FixedTone(color.None) is [ToneDefault] and compares equal to it.
//
// A tone is one color. Where a fixed color must differ between dark and
// light backgrounds, put the pair into the theme with [Theme.WithAdaptive]
// and use the tone it belongs to.
func FixedTone(c color.Color) Tone {
	return Tone{fixed: c}
}

// String returns the name of a role in lower case, such as "accent" or
// "badge_text", "default" for [ToneDefault], and the color of a
// [FixedTone] as the color module writes it, such as "#7c5cff". The role
// names are the ones PTERM_THEME_<TONE> takes in upper case.
func (t Tone) String() string {
	if t.role != roleNone && t.role < roleCount {
		return roleNames[t.role]
	}

	if t.fixed == color.None {
		return roleNames[roleNone]
	}

	return t.fixed.String()
}

// Sprint formats its operands like [fmt.Sprint] and returns the result in
// the tone's color.
//
// The color is resolved for the default output when Sprint is called. An
// output with fewer colors reduces or removes it when the string is
// printed, but a theme of its own does not reach the string any more. In a
// [Viewer], which can be rendered for any output, use [Canvas.Sprint].
func (t Tone) Sprint(a ...any) string {
	return Default().Canvas().Sprint(t, a...)
}

// Sprintf formats like [fmt.Sprintf] and returns the result in the tone's
// color, see [Tone.Sprint].
func (t Tone) Sprintf(format string, a ...any) string {
	return Default().Canvas().Sprint(t, fmt.Sprintf(format, a...))
}

// A Style is a foreground tone, a background tone and text attributes. Use
// it for text that needs more than one of the helpers [Bold], [Accent] and
// friends.
//
//	title := pterm.NewStyle(pterm.TonePrimary).WithBold(true)
//	pterm.Println(title.Sprint("Release notes"))
//
// A Style holds tones, so it follows the theme. Its counterpart with fixed
// colors and the full set of attributes is [color.Style] in the module
// atomicgo.dev/color; text styled with that module prints through PTerm
// unchanged.
//
// The zero Style changes nothing: default colors, no attributes.
type Style struct {
	fg, bg Tone

	bold, italic, underline, strike, reverse bool
}

// NewStyle returns a style with the foreground tone foreground, the default
// background and no attributes.
func NewStyle(foreground Tone) Style {
	return Style{fg: foreground}
}

// WithForeground returns a copy of the style with the text color tone.
func (s Style) WithForeground(tone Tone) Style {
	s.fg = tone

	return s
}

// WithBackground returns a copy of the style with the background color
// tone. [ToneDefault] means no background.
func (s Style) WithBackground(tone Tone) Style {
	s.bg = tone

	return s
}

// WithBold returns a copy of the style with bold text switched on or off.
func (s Style) WithBold(on bool) Style {
	s.bold = on

	return s
}

// WithItalic returns a copy of the style with italic text switched on or
// off.
func (s Style) WithItalic(on bool) Style {
	s.italic = on

	return s
}

// WithUnderline returns a copy of the style with underlined text switched
// on or off.
func (s Style) WithUnderline(on bool) Style {
	s.underline = on

	return s
}

// WithStrikethrough returns a copy of the style with struck-through text
// switched on or off.
func (s Style) WithStrikethrough(on bool) Style {
	s.strike = on

	return s
}

// WithReverse returns a copy of the style with foreground and background
// swapped when on is true.
func (s Style) WithReverse(on bool) Style {
	s.reverse = on

	return s
}

// Sprint formats its operands like [fmt.Sprint] and returns the result in
// this style. Styled text inside the operands keeps its own style.
//
// Colors are resolved for the default output when Sprint is called. An
// output with fewer colors reduces or removes them when the string is
// printed. In a [Viewer], use [Canvas.SprintStyle].
func (s Style) Sprint(a ...any) string {
	return Default().Canvas().SprintStyle(s, a...)
}

// Sprintf formats like [fmt.Sprintf] and returns the result in this style,
// see [Style.Sprint].
func (s Style) Sprintf(format string, a ...any) string {
	return Default().Canvas().SprintStyle(s, fmt.Sprintf(format, a...))
}

// Bold formats its operands like [fmt.Sprint] and returns the result in
// bold. An output without styling prints the text plain.
func Bold(a ...any) string {
	return Style{bold: true}.Sprint(a...)
}

// Italic formats its operands like [fmt.Sprint] and returns the result in
// italics.
func Italic(a ...any) string {
	return Style{italic: true}.Sprint(a...)
}

// Underline formats its operands like [fmt.Sprint] and returns the result
// underlined.
func Underline(a ...any) string {
	return Style{underline: true}.Sprint(a...)
}

// Strikethrough formats its operands like [fmt.Sprint] and returns the
// result struck through.
func Strikethrough(a ...any) string {
	return Style{strike: true}.Sprint(a...)
}

// Primary formats its operands like [fmt.Sprint] and returns the result in
// [TonePrimary]. It is short for TonePrimary.Sprint, and like it resolves
// the color for the default output.
//
// The text tones have such a helper, named like the tone: [Primary],
// [Accent], [Code], [Muted] and [Faint]. The status tones do not, because
// [Success], [Warning] and [Info] are the status printers. Write
// pterm.ToneSuccess.Sprint("ok") for those.
func Primary(a ...any) string {
	return TonePrimary.Sprint(a...)
}

// Accent formats its operands like [fmt.Sprint] and returns the result in
// [ToneAccent]. It is short for ToneAccent.Sprint.
func Accent(a ...any) string {
	return ToneAccent.Sprint(a...)
}

// Code formats its operands like [fmt.Sprint] and returns the result in
// [ToneCode], the tone of inline code, commands and file names. It is
// short for ToneCode.Sprint.
//
//	pterm.Info.Println("Run", pterm.Code("acme login"), "first")
func Code(a ...any) string {
	return ToneCode.Sprint(a...)
}

// Muted formats its operands like [fmt.Sprint] and returns the result in
// [ToneMuted], the tone of quieter text. It is short for ToneMuted.Sprint.
func Muted(a ...any) string {
	return ToneMuted.Sprint(a...)
}

// Faint formats its operands like [fmt.Sprint] and returns the result in
// [ToneFaint], the tone of the least important text. It is short for
// ToneFaint.Sprint.
func Faint(a ...any) string {
	return ToneFaint.Sprint(a...)
}

// Link returns text as a hyperlink to url. Terminals that support
// hyperlinks make text clickable. Where PTerm cannot expect that (static
// output, no colors), the result is "text (url)", or just the URL when text
// is empty or equal to url. The text may be styled, and may hold a link of
// its own, which keeps its target.
func Link(text, url string) string {
	return Default().link(text, url)
}
