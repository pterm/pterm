package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image/color"
	"io"
	"os"
	"strings"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// palette is a terminal color scheme: the default colors and the 16 ANSI
// colors. Indexes 16 to 255 follow the xterm cube and gray ramp.
type palette struct {
	name       string
	background string
	foreground string
	cursor     string
	ansi       [16]string
}

// The dark palette is Catppuccin Macchiato. The light one is Catppuccin Latte
// on a near-white background, with the blacks of GitHub Light: Latte's gray
// black leaves black text on a colored badge unreadable. Bright colors differ
// from the normal ones, because PTerm uses both and a screenshot should show
// which one a printer picked.
var palettes = map[string]palette{
	"dark": {
		name:       "dark",
		background: "#24273A",
		foreground: "#CAD3F5",
		cursor:     "#F4DBD6",
		ansi: [16]string{
			"#494D64", "#ED8796", "#A6DA95", "#EED49F", "#8AADF4", "#F5BDE6", "#8BD5CA", "#B8C0E0",
			"#6E738D", "#F4A8B3", "#C0E6B3", "#F5E3BF", "#AFC8F8", "#F8D4EE", "#ADE3DA", "#E4E8FA",
		},
	},
	"light": {
		name:       "light",
		background: "#FAFAFA",
		foreground: "#4C4F69",
		cursor:     "#DC8A78",
		ansi: [16]string{
			"#24292F", "#D20F39", "#40A02B", "#DF8E1D", "#1E66F5", "#EA76CB", "#179299", "#ACB0BE",
			"#57606A", "#DE293E", "#49AF3D", "#EEA02D", "#456EFF", "#FE85D8", "#2D9FA8", "#BCC0CC",
		},
	},
}

func lookupPalette(name string) (*palette, error) {
	p, ok := palettes[name]
	if !ok {
		return nil, fmt.Errorf("unknown palette %q (use dark or light)", name)
	}

	return &p, nil
}

func hexColor(s string) color.RGBA {
	var r, g, b uint8

	// Every input is one of the literals above.
	_, _ = fmt.Sscanf(strings.TrimPrefix(s, "#"), "%02x%02x%02x", &r, &g, &b)

	return color.RGBA{R: r, G: g, B: b, A: 0xff}
}

// indexed returns the true color of a 256 color index.
func (p *palette) indexed(i int) color.RGBA {
	if i < 16 {
		return hexColor(p.ansi[i])
	}

	// The xterm 6x6x6 cube and the 24 step gray ramp.
	if i < 232 {
		i -= 16
		level := func(v int) uint8 {
			if v == 0 {
				return 0
			}

			return uint8(55 + v*40) //nolint:gosec // at most 255
		}

		return color.RGBA{R: level(i / 36), G: level(i / 6 % 6), B: level(i % 6), A: 0xff}
	}

	v := uint8(8 + (i-232)*10) //nolint:gosec // at most 238

	return color.RGBA{R: v, G: v, B: v, A: 0xff}
}

// trueColor maps an indexed color to the palette and keeps true colors.
func (p *palette) trueColor(c color.Color) color.Color {
	switch c := c.(type) {
	case ansi.BasicColor:
		return p.indexed(int(c))
	case ansi.IndexedColor:
		return p.indexed(int(c))
	default:
		return c
	}
}

// resolve rewrites the cells of line so that every color is explicit: no
// indexes, no default colors and no reverse video, which each renderer would
// otherwise draw with colors of its own.
func (p *palette) resolve(line uv.Line) {
	fg, bg := hexColor(p.foreground), hexColor(p.background)

	for i := range line {
		s := &line[i].Style

		s.Fg = p.trueColor(s.Fg)
		s.Bg = p.trueColor(s.Bg)
		s.UnderlineColor = p.trueColor(s.UnderlineColor)

		if s.Fg == nil {
			s.Fg = fg
		}

		if s.Attrs&uv.AttrReverse != 0 {
			back := s.Bg
			if back == nil {
				back = bg
			}

			s.Fg, s.Bg = back, s.Fg
			s.Attrs &^= uv.AttrReverse
		}
	}
}

func (p *palette) fgSequence() string {
	c := hexColor(p.foreground)

	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", c.R, c.G, c.B)
}

func paintCommand(args []string) error {
	fs := flag.NewFlagSet("paint", flag.ExitOnError)
	name := fs.String("palette", "dark", "palette: dark or light")
	cols := fs.Int("cols", 100, "width of the image in columns")
	font := fs.String("font", "DejaVu Sans Mono, Noto Sans Mono CJK SC, Noto Color Emoji", "font-family list")
	fontSize := fs.Float64("font-size", 14, "font size in pixels")
	padX := fs.Float64("pad-x", 20, "horizontal padding in pixels")
	padY := fs.Float64("pad-y", 16, "vertical padding in pixels")
	format := fs.String("format", "svg", "output: svg, or ansi for text with true colors")
	in := fs.String("in", "", "styled text to paint (default stdin)")
	out := fs.String("out", "", "file to write to (default stdout)")

	if err := fs.Parse(args); err != nil {
		return err
	}

	p, err := lookupPalette(*name)
	if err != nil {
		return err
	}

	var r io.Reader = os.Stdin

	if *in != "" {
		f, err := os.Open(*in)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }() // read only, nothing to flush

		r = f
	}

	// Replaying through a terminal as tall as the text keeps every line on
	// screen, so nothing reaches scrollback.
	var text []string

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 1<<20), 1<<24)

	for scanner.Scan() {
		text = append(text, scanner.Text())
	}

	if err := scanner.Err(); err != nil {
		return err
	}

	term := cvt.NewEmulator(*cols, max(len(text), 1))
	// Nobody answers the emulator's replies; the goroutine ends when Close
	// ends its Read. Writes to an open emulator do not fail.
	defer func() { _ = term.Close() }()

	go func() { _, _ = io.Copy(io.Discard, term) }()

	_, _ = term.WriteString(strings.Join(text, "\r\n"))

	lines := screenLines(term, false)

	switch *format {
	case "ansi":
		return writeOutput(*out, renderLines(lines, p, *cols))
	case "svg":
		lines = trimBlank(lines)
		for _, line := range lines {
			p.resolve(line)
		}

		return writeOutput(*out, renderSVG(lines, p, svgOptions{
			cols: *cols, font: *font, fontSize: *fontSize, padX: *padX, padY: *padY,
		}))

	default:
		return fmt.Errorf("unknown format %q (use svg or ansi)", *format)
	}
}

// vhsTheme is the theme format of VHS's Set Theme command.
type vhsTheme struct {
	Name          string `json:"name"`
	Black         string `json:"black"`
	Red           string `json:"red"`
	Green         string `json:"green"`
	Yellow        string `json:"yellow"`
	Blue          string `json:"blue"`
	Magenta       string `json:"magenta"`
	Cyan          string `json:"cyan"`
	White         string `json:"white"`
	BrightBlack   string `json:"brightBlack"`
	BrightRed     string `json:"brightRed"`
	BrightGreen   string `json:"brightGreen"`
	BrightYellow  string `json:"brightYellow"`
	BrightBlue    string `json:"brightBlue"`
	BrightMagenta string `json:"brightMagenta"`
	BrightCyan    string `json:"brightCyan"`
	BrightWhite   string `json:"brightWhite"`
	Background    string `json:"background"`
	Foreground    string `json:"foreground"`
	Selection     string `json:"selection"`
	Cursor        string `json:"cursor"`
}

func themeCommand(args []string) error {
	fs := flag.NewFlagSet("theme", flag.ExitOnError)
	name := fs.String("palette", "dark", "palette: dark or light")

	if err := fs.Parse(args); err != nil {
		return err
	}

	p, err := lookupPalette(*name)
	if err != nil {
		return err
	}

	if fs.NArg() > 0 {
		return errors.New("theme: unexpected arguments")
	}

	a := p.ansi

	return json.NewEncoder(os.Stdout).Encode(vhsTheme{
		Name: "pterm-" + p.name, Black: a[0], Red: a[1], Green: a[2], Yellow: a[3], Blue: a[4],
		Magenta: a[5], Cyan: a[6], White: a[7], BrightBlack: a[8], BrightRed: a[9],
		BrightGreen: a[10], BrightYellow: a[11], BrightBlue: a[12], BrightMagenta: a[13],
		BrightCyan: a[14], BrightWhite: a[15], Background: p.background, Foreground: p.foreground,
		Selection: a[8], Cursor: p.cursor,
	})
}
