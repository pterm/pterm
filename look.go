package pterm

import (
	"strconv"
	"strings"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/layout"
)

// A look is everything about one output that changes what a rendering
// looks like: the color level, the side of the theme, the glyph forms and
// how wide characters count. An output resolves it once per print and
// hands it to the printers inside a [Canvas].
//
// A look is immutable once it is built, so canvases share it by pointer.
type look struct {
	level color.Level

	// dark picks the side of the theme.
	dark bool

	// ansi draws every tone with the 16 colors of the terminal's palette,
	// whatever the level allows.
	ansi bool

	theme  Theme
	glyphs Glyphs

	// ascii picks the ASCII forms of marks, lines and blocks.
	ascii bool

	ruler layout.Ruler
}

// plainLook is the look of the zero [Canvas] and of a writer that is no
// output: no escape sequences, Unicode glyphs, the default distances.
var plainLook = look{dark: true}

// roleLevel returns the level that role colors are converted for: the level
// of the output, or 16 colors where the theme asks for the terminal's own
// palette.
func (l *look) roleLevel() color.Level {
	if l.ansi && l.level > color.Level16 {
		return color.Level16
	}

	return l.level
}

// blends reports whether this look shows the colors between two tones,
// which a gradient and a color ramp need. With 16 colors or none it does
// not, and neither where the theme asks for the terminal's own palette.
func (l *look) blends() bool {
	return l.roleLevel() > color.Level16
}

// ink returns the color of tone on this look, converted to what the output
// shows, and the attribute that stands in for a color the level lacks.
func (l *look) ink(t Tone) (color.Color, color.Attr) {
	if t.role == roleNone {
		return t.fixed.Convert(l.level), 0
	}

	level := l.roleLevel()
	c := l.theme.color(t.role, l.dark, l.ansi).Convert(level)

	// The grays of the palette have no safe match among 16 colors: bright
	// black vanishes on some themes. Dim is derived from the terminal's own
	// foreground, so it cannot disappear.
	if c == color.None && level == color.Level16 && (t.role == roleFaint || t.role == roleBorder) {
		return c, color.Dim
	}

	return c, 0
}

// distinct reports whether this look shows each of tones in a color of its
// own. It does not without colors, at 16 colors where two roles share a
// basic color, and wherever tones repeat. A chart then tells its series
// apart by shape instead.
func (l *look) distinct(tones []Tone) bool {
	if l.level == color.LevelNone {
		return false
	}

	type ink struct {
		c color.Color
		a color.Attr
	}

	seen := make(map[ink]bool, len(tones))

	for _, t := range tones {
		col, attr := l.ink(t)

		key := ink{col, attr}
		if seen[key] {
			return false
		}

		seen[key] = true
	}

	return true
}

// apply returns text in style s as this look draws it.
func (l *look) apply(s Style, text string) string {
	if l.level == color.LevelNone || text == "" {
		return text
	}

	fg, attrs := l.ink(s.fg)
	bg, _ := l.ink(s.bg)

	if s.bold {
		attrs |= color.Bold
	}

	if s.italic {
		attrs |= color.Italic
	}

	if s.underline {
		attrs |= color.Underline
	}

	if s.strike {
		attrs |= color.Strikethrough
	}

	if s.reverse {
		attrs |= color.Reverse
	}

	// Text on a filled background has no safe color among 16: the black of
	// many themes is a gray. Reverse video shows the role color as the
	// background and the terminal's background as the text, the pair the
	// terminal theme was designed around.
	if s.fg.role == roleBadgeText && s.bg != ToneDefault && fg == color.None && l.roleLevel() == color.Level16 {
		attrs |= color.Reverse
		fg, bg = bg, color.None
	}

	return color.NewStyle().WithForeground(fg).WithBackground(bg).WithAttrs(attrs).Apply(l.level, text)
}

// clean is the boundary for text that comes from the caller: it returns s
// safe to lay out and to print on this look. Tabs become spaces, control
// characters and escape sequences other than SGR and hyperlinks go, every
// line closes the styles and the hyperlink it leaves open, and the colors
// that are left are reduced to what the output shows.
//
// Every printer passes caller text through clean exactly once, when it lays
// the text out, and hands the result on as it is. Nothing behind a printer
// cleans again: the output writes renderings unchanged, and the screen gets
// no sanitizer of its own.
func (l *look) clean(s string) string {
	return reduce(l.closed(l.ruler.Sanitize(s, 0)), l.level)
}

// closed returns s with every line self-contained, see [layout.CloseLines],
// so that caller text styles nothing after it.
func (l *look) closed(s string) string {
	return layout.CloseLines(s)
}

// laid returns s, which a layout function made, as it is. The layout
// writes no escape sequence into text that came without one, so its result
// prints on every look unchanged.
func (l *look) laid(s string) string {
	return s
}

// cleanLine is [look.clean] for text that must stay on one line: line
// breaks become spaces.
func (l *look) cleanLine(s string) string {
	return reduce(l.closed(l.ruler.SanitizeLine(s, 0)), l.level)
}

const esc = '\x1b'

// spans calls visit for each stretch of s that is text and each that is an
// escape sequence, in order. It knows the sequences that survive
// [layout.Ruler.Sanitize], which are SGR and OSC 8, and passes anything
// else that starts with ESC on as a sequence of two bytes.
func spans(s string, visit func(part string, escape bool)) {
	for s != "" {
		i := strings.IndexByte(s, esc)
		if i < 0 {
			visit(s, false)

			return
		}

		if i > 0 {
			visit(s[:i], false)
		}

		s = s[i:]
		n := sequenceLen(s)
		visit(s[:n], true)
		s = s[n:]
	}
}

// sequenceLen returns the length of the escape sequence at the start of s,
// which begins with ESC.
func sequenceLen(s string) int {
	if len(s) < 2 {
		return len(s)
	}

	switch s[1] {
	case '[':
		for i := 2; i < len(s); i++ {
			if s[i] >= 0x40 && s[i] <= 0x7e {
				return i + 1
			}
		}

		return len(s)

	case ']':
		for i := 2; i < len(s); i++ {
			if s[i] == '\a' {
				return i + 1
			}

			if s[i] == esc && i+1 < len(s) && s[i+1] == '\\' {
				return i + 2
			}
		}

		return len(s)
	}

	return 2
}

// reduce returns s with its colors brought down to level: an output with
// fewer colors gets the nearest color it shows, one without colors keeps
// the text attributes, and one without styling gets no escape sequence at
// all. Styled strings come from the helpers and from the color module, which
// resolve for the default output, and may be printed anywhere.
func reduce(s string, level color.Level) string {
	if level == color.LevelTrueColor || strings.IndexByte(s, esc) < 0 {
		return s
	}

	if level == color.LevelNone {
		return layout.Strip(s)
	}

	var b strings.Builder

	spans(s, func(part string, escape bool) {
		if escape && strings.HasPrefix(part, "\x1b[") && strings.HasSuffix(part, "m") {
			part = reduceSGR(part, level)
		}

		b.WriteString(part)
	})

	return b.String()
}

// reduceSGR returns the SGR sequence seq with the colors that level cannot
// show converted or removed. A sequence that loses all its parameters is
// dropped, because an empty one would reset the style.
func reduceSGR(seq string, level color.Level) string {
	body := seq[2 : len(seq)-1]
	if body == "" {
		return seq
	}

	params := strings.Split(body, ";")
	out := make([]string, 0, len(params))

	for i := 0; i < len(params); i++ {
		p := params[i]

		// The colon forms of extended colors are rare; they stay only
		// where the level shows every color they can name.
		if strings.Contains(p, ":") {
			if level >= color.Level256 && !strings.HasPrefix(p, "38:2") && !strings.HasPrefix(p, "48:2") {
				out = append(out, p)
			}

			continue
		}

		n, err := strconv.Atoi(p)
		if err != nil {
			out = append(out, p)

			continue
		}

		switch {
		case n == 38 || n == 48 || n == 58:
			c, used := extendedColor(params[i+1:])
			i += used

			if n == 58 {
				// Underline colors have no form in 16 colors.
				if level >= color.Level256 {
					out = append(out, underlineCodes(c.Convert(level))...)
				}

				continue
			}

			out = append(out, colorCodes(c.Convert(level), n == 48)...)

		case isBasicColor(n) || n == 39 || n == 49 || n == 59:
			if level >= color.Level16 {
				out = append(out, p)
			}

		default:
			out = append(out, p)
		}
	}

	if len(out) == 0 {
		return ""
	}

	return "\x1b[" + strings.Join(out, ";") + "m"
}

// isBasicColor reports whether n is an SGR parameter that sets one of the
// 16 basic colors.
func isBasicColor(n int) bool {
	return (n >= 30 && n <= 37) || (n >= 40 && n <= 47) || (n >= 90 && n <= 97) || (n >= 100 && n <= 107)
}

// extendedColor reads the arguments behind SGR 38, 48 or 58 and returns the
// color and how many parameters it took. Arguments that are missing or
// malformed give no color and are consumed as far as they go.
func extendedColor(args []string) (c color.Color, used int) {
	if len(args) == 0 {
		return color.None, 0
	}

	num := func(i int) (uint8, bool) {
		if i >= len(args) {
			return 0, false
		}

		n, err := strconv.ParseUint(args[i], 10, 8)

		return uint8(n), err == nil
	}

	switch args[0] {
	case "5":
		n, ok := num(1)
		if !ok {
			return color.None, min(len(args), 2)
		}

		return color.Index(n), 2

	case "2":
		r, okR := num(1)
		g, okG := num(2)
		b, okB := num(3)

		if !okR || !okG || !okB {
			return color.None, min(len(args), 4)
		}

		return color.RGB(r, g, b), 4
	}

	return color.None, 1
}

// basicColors are the 16 basic colors in the order of their SGR codes.
var basicColors = [16]color.Color{
	color.Black, color.Red, color.Green, color.Yellow, color.Blue, color.Magenta, color.Cyan, color.White,
	color.BrightBlack, color.BrightRed, color.BrightGreen, color.BrightYellow,
	color.BrightBlue, color.BrightMagenta, color.BrightCyan, color.BrightWhite,
}

// colorCodes returns the SGR parameters that set c as the foreground or the
// background, or none for the absent color.
func colorCodes(c color.Color, background bool) []string {
	switch c.Level() {
	case color.Level16:
		for i, basic := range basicColors {
			if c != basic {
				continue
			}

			code := 30 + i
			if i >= 8 {
				code = 90 + i - 8
			}

			if background {
				code += 10
			}

			return []string{strconv.Itoa(code)}
		}

	case color.Level256:
		lead := "38"
		if background {
			lead = "48"
		}

		// A palette entry is written as its index by the color module.
		return []string{lead, "5", c.String()}

	case color.LevelTrueColor:
		lead := "38"
		if background {
			lead = "48"
		}

		r, g, b := c.RGB()

		return []string{lead, "2", strconv.Itoa(int(r)), strconv.Itoa(int(g)), strconv.Itoa(int(b))}
	}

	return nil
}

// underlineCodes returns the SGR parameters that set c as the color of the
// underline. Basic colors are written as their palette entry, the only form
// SGR 58 has for them.
func underlineCodes(c color.Color) []string {
	switch c.Level() {
	case color.Level16:
		for i, basic := range basicColors {
			if c == basic {
				return []string{"58", "5", strconv.Itoa(i)}
			}
		}

	case color.Level256:
		return []string{"58", "5", c.String()}
	case color.LevelTrueColor:
		r, g, b := c.RGB()

		return []string{"58", "2", strconv.Itoa(int(r)), strconv.Itoa(int(g)), strconv.Itoa(int(b))}
	}

	return nil
}

// upper returns s in upper case and leaves its escape sequences alone,
// whose letters carry meaning.
func upper(s string) string {
	if strings.IndexByte(s, esc) < 0 {
		return strings.ToUpper(s)
	}

	var b strings.Builder

	spans(s, func(part string, escape bool) {
		if !escape {
			part = strings.ToUpper(part)
		}

		b.WriteString(part)
	})

	return b.String()
}
