package pterm

import (
	"bytes"
	"io"
	"math"
	"strings"
	"testing"

	"atomicgo.dev/color"
)

// params returns the parameters of the first SGR sequence of s.
func params(s string) string {
	_, rest, ok := strings.Cut(s, "\x1b[")
	if !ok {
		return ""
	}

	p, _, _ := strings.Cut(rest, "m")

	return p
}

// The built-in palette at every color level, as the style guide lists it.
func TestPalette(t *testing.T) {
	tests := []struct {
		tone                     Tone
		dark, dark256, dark16    string
		light, light256, light16 string
	}{
		{TonePrimary, "38;2;152;145;248", "38;5;105", "94", "38;2;90;75;235", "38;5;62", "34"},
		{ToneAccent, "38;2;35;206;197", "38;5;44", "36", "38;2;0;112;122", "38;5;23", "36"},
		{ToneSuccess, "38;2;110;223;135", "38;5;78", "32", "38;2;5;121;24", "38;5;22", "32"},
		{ToneWarning, "38;2;244;182;61", "38;5;214", "33", "38;2;146;96;11", "38;5;94", "33"},
		{ToneDanger, "38;2;255;98;118", "38;5;204", "91", "38;2;209;0;86", "38;5;161", "31"},
		{ToneInfo, "38;2;88;177;255", "38;5;75", "96", "38;2;13;106;187", "38;5;25", "36"},
		{ToneCode, "38;2;230;154;216", "38;5;176", "95", "38;2;166;43;191", "38;5;127", "35"},
		{ToneMuted, "38;2;181;181;187", "38;5;249", "", "38;2;80;83;87", "38;5;239", ""},
		{ToneFaint, "38;2;147;149;154", "38;5;246", "2", "38;2;99;102;107", "38;5;241", "2"},
		{ToneBorder, "38;2;91;94;98", "38;5;241", "2", "38;2;183;185;187", "38;5;250", "2"},
		{ToneBadgeText, "38;2;8;14;44", "38;5;16", "", "38;2;255;255;255", "38;5;231", ""},
		{ToneDefault, "", "", "", "", "", ""},
	}

	for _, tt := range tests {
		for i, want := range []string{tt.dark, tt.dark256, tt.dark16, tt.light, tt.light256, tt.light16} {
			theme := ThemeDark()
			if i >= 3 {
				theme = ThemeLight()
			}

			level := []color.Level{color.LevelTrueColor, color.Level256, color.Level16}[i%3]
			c := pinned(io.Discard).WithTheme(theme).WithColorLevel(level).Canvas()

			if got := params(c.Sprint(tt.tone, "x")); got != want {
				t.Errorf("%v on %v at %v: SGR %q; want %q", tt.tone, theme.base, level, got, want)
			}
		}

		// Without colors a tone is nothing, with or without attributes.
		for _, level := range []color.Level{color.LevelMono, color.LevelNone} {
			c := pinned(io.Discard).WithColorLevel(level).Canvas()

			if got := c.Sprint(tt.tone, "x"); got != "x" {
				t.Errorf("%v at %v = %q; want plain text", tt.tone, level, got)
			}
		}
	}
}

func TestStyle(t *testing.T) {
	badge := NewStyle(ToneBadgeText).WithBackground(ToneWarning).WithBold(true)
	all := NewStyle(ToneDefault).WithForeground(ToneAccent).WithBold(true).WithItalic(true).
		WithUnderline(true).WithStrikethrough(true).WithReverse(true)

	tests := []struct {
		name  string
		style Style
		level color.Level
		want  string
	}{
		{"the zero style", Style{}, color.LevelTrueColor, "x"},
		{"every attribute", all, color.LevelTrueColor, "\x1b[1;3;4;7;9;38;2;35;206;197mx\x1b[22;23;24;27;29;39m"},
		{"attributes without colors", all, color.LevelMono, "\x1b[1;3;4;7;9mx\x1b[22;23;24;27;29m"},
		{"nothing without styling", all, color.LevelNone, "x"},
		{"a badge", badge, color.LevelTrueColor, "\x1b[1;38;2;8;14;44;48;2;244;182;61mx\x1b[22;39;49m"},
		{"a badge at 256 colors", badge, color.Level256, "\x1b[1;38;5;16;48;5;214mx\x1b[22;39;49m"},
		// Reverse video with the role color: the pair the terminal theme
		// was designed around.
		{"a badge at 16 colors", badge, color.Level16, "\x1b[1;7;33mx\x1b[22;27;39m"},
		{"a neutral badge at 16 colors", NewStyle(ToneBadgeText).WithBackground(ToneMuted), color.Level16, "\x1b[7mx\x1b[27m"},
		{"a fixed color", NewStyle(FixedTone(color.Hex(0xFF8C00))), color.LevelTrueColor, "\x1b[38;2;255;140;0mx\x1b[39m"},
		{"a fixed color at 256 colors", NewStyle(FixedTone(color.Hex(0xFF8C00))), color.Level256, "\x1b[38;5;208mx\x1b[39m"},
		{"a fixed color with its own fallback", NewStyle(FixedTone(color.Hex(0xFF8C00).With16(color.Red))), color.Level16, "\x1b[31mx\x1b[39m"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := pinned(io.Discard).WithColorLevel(tt.level).Canvas()

			if got := c.SprintStyle(tt.style, "x"); got != tt.want {
				t.Errorf("SprintStyle = %q; want %q", got, tt.want)
			}
		})
	}

	if got := c16().SprintStyle(Style{}, ""); got != "" {
		t.Errorf("SprintStyle of no text = %q; want nothing", got)
	}
}

func c16() Canvas { return pinned(io.Discard).WithColorLevel(color.Level16).Canvas() }

func TestThemeOptions(t *testing.T) {
	brand := color.Adaptive{Light: color.Hex(0x111111), Dark: color.Hex(0xEEEEEE)}
	theme := ThemeAuto().
		WithAdaptive(TonePrimary, brand).
		WithColor(ToneAccent, color.Hex(0x0000FF).With16(color.Magenta)).
		WithColor(ToneDefault, color.Red).
		WithColor(FixedTone(color.Blue), color.Red).
		WithSpace(SpaceColumnGap, 2).
		WithSpace(SpaceIndent, -4).
		WithSpace(Space(0), 9).
		WithSpace(Space(42), 9)

	on := func(base Theme, level color.Level) Canvas {
		base.colors, base.custom, base.spaces, base.spaced = theme.colors, theme.custom, theme.spaces, theme.spaced

		return pinned(io.Discard).WithTheme(base).WithColorLevel(level).Canvas()
	}

	if got := params(on(ThemeDark(), color.LevelTrueColor).Sprint(TonePrimary, "x")); got != "38;2;238;238;238" {
		t.Errorf("adaptive color on the dark theme: SGR %q; want the dark color", got)
	}

	if got := params(on(ThemeLight(), color.LevelTrueColor).Sprint(TonePrimary, "x")); got != "38;2;17;17;17" {
		t.Errorf("adaptive color on the light theme: SGR %q; want the light color", got)
	}

	if got := params(on(ThemeDark(), color.Level16).Sprint(ToneAccent, "x")); got != "35" {
		t.Errorf("a theme color with a 16-color fallback: SGR %q; want 35", got)
	}

	if got := on(ThemeDark(), color.LevelTrueColor).Sprint(ToneDefault, "x"); got != "x" {
		t.Errorf("ToneDefault after WithColor(ToneDefault, red) = %q; want plain text", got)
	}

	c := on(ThemeDark(), color.LevelNone)
	if c.Space(SpaceColumnGap) != 2 || c.Space(SpaceIndent) != 0 || c.Space(SpaceBlockGap) != 4 {
		t.Errorf("spaces = %d, %d, %d; want 2, 0, 4", c.Space(SpaceColumnGap), c.Space(SpaceIndent), c.Space(SpaceBlockGap))
	}

	// The theme of the table changes the gap of every table.
	var buf bytes.Buffer

	pinned(&buf).WithTheme(ThemeDark().WithSpace(SpaceColumnGap, 1)).Println(NewTable([][]string{{"a", "b"}}))

	if got, want := buf.String(), "a b\n"; got != want {
		t.Errorf("a table with a column gap of 1 printed %q; want %q", got, want)
	}

	if ThemeAuto() != (Theme{}) {
		t.Errorf("ThemeAuto() is not the zero Theme")
	}
}

func TestGlyphs(t *testing.T) {
	base := GlyphsAuto().WithGlyph(GlyphError, "×", "X")
	derived := base.WithGlyph(GlyphSuccess, "√", "v").WithGlyph(Glyph(0), "?", "?").WithGlyph(Glyph(99), "?", "?")

	unicode := pinned(io.Discard).WithGlyphs(derived).Canvas()
	ascii := pinned(io.Discard).WithGlyphs(GlyphsASCII().WithGlyph(GlyphError, "×", "X")).Canvas()

	if got := unicode.Glyph(GlyphError) + unicode.Glyph(GlyphSuccess) + unicode.Glyph(GlyphWarning); got != "×√▲" {
		t.Errorf("Unicode forms of a changed table = %q; want %q", got, "×√▲")
	}

	if got := ascii.Glyph(GlyphError) + ascii.Glyph(GlyphSuccess) + ascii.Glyph(GlyphEllipsis); got != "X+..." {
		t.Errorf("ASCII forms of a changed table = %q; want %q", got, "X+...")
	}

	// WithGlyph copies: the table it was called on keeps its marks.
	if got := pinned(io.Discard).WithGlyphs(base).Canvas().Glyph(GlyphSuccess); got != "✓" {
		t.Errorf("the base table draws success as %q after a copy changed it; want ✓", got)
	}

	// Every mark has both forms, and no Unicode form is wider than a cell.
	for g := GlyphSuccess; g < glyphCount; g++ {
		forms := builtinGlyphs[g]
		if forms.unicode == "" || forms.ascii == "" || glyphNames[g] == "" {
			t.Errorf("glyph %d lacks a form or a name: %+v %q", g, forms, glyphNames[g])
		}

		if w := unicode.Cells(forms.unicode); w != 1 {
			t.Errorf("glyph %v: Unicode form %q is %d cells wide; want 1", g, forms.unicode, w)
		}

		for _, r := range forms.ascii {
			if r > 0x7e {
				t.Errorf("glyph %v: ASCII form %q is not ASCII", g, forms.ascii)
			}
		}
	}

	if got := unicode.line(lineRule) + unicode.line(lineBar) + ascii.line(lineRule) + ascii.line(lineBar) + ascii.line(line(-1)); got != "─┃-|" {
		t.Errorf("line glyphs = %q; want %q", got, "─┃-|")
	}
}

func TestReduce(t *testing.T) {
	tests := []struct {
		name  string
		in    string
		level color.Level
		want  string
	}{
		{"plain text", "plain", color.LevelNone, "plain"},
		{"24-bit stays at 24-bit", "\x1b[38;2;1;2;3mx\x1b[0m", color.LevelTrueColor, "\x1b[38;2;1;2;3mx\x1b[0m"},
		{"24-bit to 256", "\x1b[1;38;2;255;0;0mx\x1b[0m", color.Level256, "\x1b[1;38;5;196mx\x1b[0m"},
		{"24-bit to 16", "\x1b[38;2;255;0;0;4mx\x1b[0m", color.Level16, "\x1b[91;4mx\x1b[0m"},
		{"24-bit background to 16", "\x1b[48;2;0;0;255mx\x1b[49m", color.Level16, "\x1b[104mx\x1b[49m"},
		{"palette entry to 16", "\x1b[38;5;196mx\x1b[39m", color.Level16, "\x1b[91mx\x1b[39m"},
		{"palette entry stays at 256", "\x1b[38;5;105mx", color.Level256, "\x1b[38;5;105mx"},
		{"basic colors stay at 16", "\x1b[31;42mx\x1b[0m", color.Level16, "\x1b[31;42mx\x1b[0m"},
		{"colors go at mono, attributes stay", "\x1b[1;31;48;5;9mx\x1b[22;39;49m", color.LevelMono, "\x1b[1mx\x1b[22m"},
		{"a sequence that only colors goes at mono", "\x1b[38;2;1;2;3mx\x1b[39m", color.LevelMono, "x"},
		{"an empty sequence is a reset and stays", "\x1b[1mx\x1b[m", color.LevelMono, "\x1b[1mx\x1b[m"},
		{"everything goes without styling", "\x1b[1;31mx\x1b[0m \x1b]8;;https://a.b\x1b\\link\x1b]8;;\x1b\\", color.LevelNone, "x link"},
		{"a hyperlink stays", "\x1b]8;;https://a.b\x1b\\link\x1b]8;;\x1b\\", color.Level16, "\x1b]8;;https://a.b\x1b\\link\x1b]8;;\x1b\\"},
		{"a hyperlink ended by BEL stays", "\x1b]8;;u\alink\x1b]8;;\a", color.LevelMono, "\x1b]8;;u\alink\x1b]8;;\a"},
		{"underline color goes below 256", "\x1b[4;58;2;1;2;3mx", color.Level16, "\x1b[4mx"},
		{"underline color to 256", "\x1b[58;2;255;0;0mx", color.Level256, "\x1b[58;5;196mx"},
		{"underline color of a basic color", "\x1b[58;5;1mx", color.Level256, "\x1b[58;5;1mx"},
		{"underline palette color stays at 256", "\x1b[58;5;105mx", color.Level256, "\x1b[58;5;105mx"},
		{"256 background to 16", "\x1b[48;5;21mx", color.Level16, "\x1b[104mx"},
		{"24-bit background to 256", "\x1b[48;2;255;0;0mx", color.Level256, "\x1b[48;5;196mx"},
		{"colon form goes below 256", "\x1b[38:2::1:2:3;1mx", color.Level16, "\x1b[1mx"},
		{"colon palette form stays at 256", "\x1b[38:5:9mx", color.Level256, "\x1b[38:5:9mx"},
		{"a color without arguments", "\x1b[38mx", color.Level16, "x"},
		{"a color with too few arguments", "\x1b[38;2;1mx\x1b[38;5mx", color.Level16, "xx"},
		{"a color of an unknown kind", "\x1b[38;9;1mx", color.Level16, "\x1b[1mx"},
		{"a parameter that is no number", "\x1b[1;?mx", color.Level16, "\x1b[1;?mx"},
		{"other sequences pass", "\x1b[2Kx\x1b7", color.Level16, "\x1b[2Kx\x1b7"},
		{"an unfinished sequence passes", "x\x1b[38;2", color.Level16, "x\x1b[38;2"},
		{"a lone escape passes", "x\x1b", color.Level16, "x\x1b"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := reduce(tt.in, tt.level); got != tt.want {
				t.Errorf("reduce(%q, %v) = %q; want %q", tt.in, tt.level, got, tt.want)
			}
		})
	}
}

func TestUpper(t *testing.T) {
	for in, want := range map[string]string{
		"name":                             "NAME",
		"\x1b[1mname\x1b[22m of it":        "\x1b[1mNAME\x1b[22m OF IT",
		"\x1b]8;;http://x\amore\x1b]8;;\a": "\x1b]8;;http://x\aMORE\x1b]8;;\a",
	} {
		if got := upper(in); got != want {
			t.Errorf("upper(%q) = %q; want %q", in, got, want)
		}
	}
}

// The helpers resolve for the default output when they are called.
func TestHelpers(t *testing.T) {
	old := Default()

	t.Cleanup(func() { SetDefault(old) })

	SetDefault(pinned(io.Discard).WithColorLevel(color.LevelTrueColor).WithMode(ModeInteractive))

	tests := []struct {
		name, got, want string
	}{
		{"Bold", Bold("a", 1), "\x1b[1ma1\x1b[22m"},
		{"Italic", Italic("a"), "\x1b[3ma\x1b[23m"},
		{"Underline", Underline("a"), "\x1b[4ma\x1b[24m"},
		{"Strikethrough", Strikethrough("a"), "\x1b[9ma\x1b[29m"},
		{"Primary", Primary("a"), "\x1b[38;2;152;145;248ma\x1b[39m"},
		{"Accent", Accent("a"), "\x1b[38;2;35;206;197ma\x1b[39m"},
		{"Code", Code("a"), "\x1b[38;2;230;154;216ma\x1b[39m"},
		{"Muted", Muted("a"), "\x1b[38;2;181;181;187ma\x1b[39m"},
		{"Faint", Faint("a"), "\x1b[38;2;147;149;154ma\x1b[39m"},
		{"Tone.Sprint", ToneDanger.Sprint("a", "b"), "\x1b[38;2;255;98;118mab\x1b[39m"},
		{"Tone.Sprintf", ToneDanger.Sprintf("%d%%", 5), "\x1b[38;2;255;98;118m5%\x1b[39m"},
		{"Style.Sprint", NewStyle(ToneInfo).WithBold(true).Sprint("a"), "\x1b[1;38;2;88;177;255ma\x1b[22;39m"},
		{"Style.Sprintf", NewStyle(ToneInfo).Sprintf("%s", "a"), "\x1b[38;2;88;177;255ma\x1b[39m"},
		{
			"Link", Link("the guide", "https://pterm.sh"),
			"\x1b]8;;https://pterm.sh\x1b\\\x1b[4;38;2;88;177;255mthe guide\x1b[24;39m\x1b]8;;\x1b\\",
		},
	}

	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%s = %q; want %q", tt.name, tt.got, tt.want)
		}
	}

	// Where nobody can click, the URL follows the text.
	SetDefault(pinned(io.Discard))

	for _, tt := range []struct{ text, url, want string }{
		{"the guide", "https://pterm.sh", "the guide (https://pterm.sh)"},
		{"", "https://pterm.sh", "https://pterm.sh"},
		{"https://pterm.sh", "https://pterm.sh", "https://pterm.sh"},
	} {
		if got := Link(tt.text, tt.url); got != tt.want {
			t.Errorf("Link(%q, %q) on a static output = %q; want %q", tt.text, tt.url, got, tt.want)
		}
	}

	if FixedTone(color.None) != ToneDefault {
		t.Errorf("FixedTone(color.None) != ToneDefault")
	}
}

func TestThemeSpaceIsCapped(t *testing.T) {
	theme := ThemeDark().WithSpace(SpaceIndent, math.MaxInt)

	var buf bytes.Buffer

	out := pinned(&buf).WithTheme(theme)
	if got := out.Canvas().Space(SpaceIndent); got != 4096 {
		t.Errorf("Space(SpaceIndent) after WithSpace(SpaceIndent, MaxInt) = %d; want 4096", got)
	}

	// The section must not try to allocate an indent of MaxInt columns.
	out.Println(NewSection("Heading", "text"))

	if buf.Len() == 0 {
		t.Error("section with the largest indent printed nothing")
	}
}
