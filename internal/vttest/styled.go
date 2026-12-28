package vttest

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// glyphs returns the cells of line that start a character. The cells a wide
// character covers after its first one are skipped, and a cell that was
// never written shows a space.
func glyphs(line uv.Line) []uv.Cell {
	cells := make([]uv.Cell, 0, len(line))

	for x := 0; x < len(line); x += max(line[x].Width, 1) {
		c := line[x]
		if c.Content == "" {
			c.Content = " "
		}

		cells = append(cells, c)
	}

	return cells
}

func plainLine(line uv.Line) string {
	var b strings.Builder
	for _, c := range glyphs(line) {
		b.WriteString(c.Content)
	}

	return strings.TrimRight(b.String(), " ")
}

func styledLine(line uv.Line) string {
	cells := glyphs(line)

	// Cut trailing cells that look blank, so the line ends where its
	// visible content ends.
	for len(cells) > 0 && cells[len(cells)-1].Content == " " && styleKey(&cells[len(cells)-1]) == "" {
		cells = cells[:len(cells)-1]
	}

	var b strings.Builder

	open := ""

	for i := range cells {
		if key := styleKey(&cells[i]); key != open {
			fmt.Fprintf(&b, "‹%s›", key)
			open = key
		}

		b.WriteString(cells[i].Content)
	}

	if open != "" {
		b.WriteString("‹›")
	}

	return b.String()
}

// styleKey returns the visible style of a cell in the notation documented on
// [Terminal.StyledScreen], or "" for the default style.
func styleKey(c *uv.Cell) string {
	s := c.Style
	blank := strings.TrimSpace(c.Content) == ""

	var parts []string

	if !blank {
		if fg := colorName(s.Fg); fg != "" {
			parts = append(parts, "fg="+fg)
		}
	}

	if bg := colorName(s.Bg); bg != "" {
		parts = append(parts, "bg="+bg)
	}

	attrs := []struct {
		bit     uint8
		name    string
		onBlank bool
	}{
		{uv.AttrBold, "bold", false},
		{uv.AttrFaint, "faint", false},
		{uv.AttrItalic, "italic", false},
		{uv.AttrBlink, "blink", false},
		{uv.AttrRapidBlink, "rapid-blink", false},
		{uv.AttrReverse, "reverse", true},
		{uv.AttrConceal, "conceal", false},
		{uv.AttrStrikethrough, "strike", true},
	}
	for _, a := range attrs {
		if s.Attrs&a.bit != 0 && (a.onBlank || !blank) {
			parts = append(parts, a.name)
		}
	}

	switch s.Underline {
	case uv.UnderlineNone:
	case uv.UnderlineSingle:
		parts = append(parts, "underline")
	default:
		parts = append(parts, "underline="+underlineNames[s.Underline])
	}

	if ul := colorName(s.UnderlineColor); ul != "" && s.Underline != uv.UnderlineNone {
		parts = append(parts, "ul="+ul)
	}

	if c.Link.URL != "" {
		link := "link=" + c.Link.URL
		if c.Link.Params != "" {
			link += " link-params=" + c.Link.Params
		}

		parts = append(parts, link)
	}

	return strings.Join(parts, " ")
}

var underlineNames = map[uv.Underline]string{
	uv.UnderlineDouble: "double",
	uv.UnderlineCurly:  "curly",
	uv.UnderlineDotted: "dotted",
	uv.UnderlineDashed: "dashed",
}

var basicColorNames = [16]string{
	"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white",
	"bright-black", "bright-red", "bright-green", "bright-yellow",
	"bright-blue", "bright-magenta", "bright-cyan", "bright-white",
}

func colorName(c color.Color) string {
	switch c := c.(type) {
	case nil:
		return ""
	case ansi.BasicColor:
		if int(c) < len(basicColorNames) {
			return basicColorNames[c]
		}

		return strconv.Itoa(int(c))

	case ansi.IndexedColor:
		return strconv.Itoa(int(c))
	default:
		r, g, b, _ := c.RGBA()
		return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
	}
}
