package main

import (
	"fmt"
	"html"
	"image/color"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
)

// svgOptions sizes the image. All lengths are in pixels.
type svgOptions struct {
	cols     int
	font     string
	fontSize float64
	padX     float64
	padY     float64
}

func (o svgOptions) cellWidth() float64  { return o.fontSize * 0.6 }
func (o svgOptions) cellHeight() float64 { return o.fontSize * 1.2 }

// renderSVG draws lines on a grid of fixed cells. Every glyph gets its own x
// coordinate, so a fallback font with a different advance, such as the one
// that supplies CJK characters, still lands on its column. Block elements and
// box-drawing lines are drawn as shapes, the way terminals draw them, because
// font glyphs leave gaps between rows.
func renderSVG(lines []uv.Line, p *palette, o svgOptions) string {
	cw, ch := o.cellWidth(), o.cellHeight()
	width := 2*o.padX + float64(o.cols)*cw
	height := 2*o.padY + float64(len(lines))*ch

	var b strings.Builder

	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.2f" height="%.2f" viewBox="0 0 %.2f %.2f">`+"\n",
		width, height, width, height)
	fmt.Fprintf(&b, `<rect width="100%%" height="100%%" fill="%s"/>`+"\n", p.background)
	fmt.Fprintf(&b, `<g font-family="%s" font-size="%.2f" xml:space="preserve">`+"\n", html.EscapeString(o.font), o.fontSize)

	for row, line := range lines {
		top := o.padY + float64(row)*ch
		baseline := top + o.fontSize*0.95

		drawBackgrounds(&b, line, o, top)

		var run []int

		flush := func() {
			if len(run) > 0 {
				drawText(&b, line, run, o, baseline)
				run = run[:0]
			}
		}

		for x := range line {
			c := &line[x]
			if c.IsZero() || c.Content == "" {
				continue
			}

			if r := []rune(c.Content); len(r) == 1 && drawGraphic(&b, r[0], colorHex(c.Style.Fg), o.padX+float64(x)*cw, top, cw, ch) {
				flush()

				continue
			}

			if c.Content == " " && c.Style.Underline == uv.UnderlineNone && c.Style.Attrs&uv.AttrStrikethrough == 0 {
				flush()

				continue
			}

			if len(run) > 0 && !sameTextStyle(&line[run[0]].Style, &c.Style) {
				flush()
			}

			run = append(run, x)

			// SVG hands one x coordinate to each code point, so a cluster of
			// several, such as an emoji sequence, is drawn on its own and its
			// later code points follow the first.
			if len([]rune(c.Content)) > 1 {
				if len(run) > 1 {
					run = run[:len(run)-1]

					flush()

					run = append(run, x)
				}

				flush()
			}
		}

		flush()
	}

	b.WriteString("</g>\n</svg>\n")

	return b.String()
}

func drawBackgrounds(b *strings.Builder, line uv.Line, o svgOptions, top float64) {
	cw, ch := o.cellWidth(), o.cellHeight()

	for x := 0; x < len(line); {
		bg := colorHex(line[x].Style.Bg)
		if bg == "" {
			x++

			continue
		}

		end := x + 1
		for end < len(line) && colorHex(line[end].Style.Bg) == bg {
			end++
		}

		// Cells sit on fractional coordinates. Crisp edges and the extra half
		// pixel keep neighbouring cells from showing a seam between them.
		fmt.Fprintf(b, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" fill="%s" shape-rendering="crispEdges"/>`+"\n",
			o.padX+float64(x)*cw, top, float64(end-x)*cw+0.5, ch+0.5, bg)

		x = end
	}
}

func drawText(b *strings.Builder, line uv.Line, run []int, o svgOptions, baseline float64) {
	s := &line[run[0]].Style
	if s.Attrs&uv.AttrConceal != 0 {
		return
	}

	xs := make([]string, 0, len(run))

	var text strings.Builder

	for _, x := range run {
		xs = append(xs, fmt.Sprintf("%.2f", o.padX+float64(x)*o.cellWidth()))
		text.WriteString(line[x].Content)
	}

	attrs := fmt.Sprintf(`x="%s" y="%.2f" fill="%s"`, strings.Join(xs, " "), baseline, colorHex(s.Fg))

	if s.Attrs&uv.AttrBold != 0 {
		attrs += ` font-weight="bold"`
	}

	if s.Attrs&uv.AttrItalic != 0 {
		attrs += ` font-style="italic"`
	}

	if s.Attrs&uv.AttrFaint != 0 {
		attrs += ` fill-opacity="0.6"`
	}

	var deco []string

	if s.Underline != uv.UnderlineNone {
		deco = append(deco, "underline")
	}

	if s.Attrs&uv.AttrStrikethrough != 0 {
		deco = append(deco, "line-through")
	}

	if len(deco) > 0 {
		attrs += fmt.Sprintf(` text-decoration="%s"`, strings.Join(deco, " "))
	}

	fmt.Fprintf(b, "<text %s>%s</text>\n", attrs, html.EscapeString(text.String()))
}

func sameTextStyle(a, b *uv.Style) bool {
	return colorHex(a.Fg) == colorHex(b.Fg) && a.Attrs == b.Attrs && a.Underline == b.Underline
}

// drawGraphic draws r as shapes if it is a block element or a box-drawing line
// and reports whether it was one.
func drawGraphic(b *strings.Builder, r rune, fill string, x, y, w, h float64) bool {
	return drawBlock(b, r, fill, x, y, w, h) || drawBox(b, r, fill, x, y, w, h)
}

// boxArms holds the line weight of each arm of a box-drawing character, from
// the center to the top, right, bottom and left edge: 0 none, 1 light, 2 heavy.
var boxArms = map[rune][4]int{
	'─': {0, 1, 0, 1}, '━': {0, 2, 0, 2}, '│': {1, 0, 1, 0}, '┃': {2, 0, 2, 0},
	'┌': {0, 1, 1, 0}, '┐': {0, 0, 1, 1}, '└': {1, 1, 0, 0}, '┘': {1, 0, 0, 1},
	'┏': {0, 2, 2, 0}, '┓': {0, 0, 2, 2}, '┗': {2, 2, 0, 0}, '┛': {2, 0, 0, 2},
	'├': {1, 1, 1, 0}, '┤': {1, 0, 1, 1}, '┬': {0, 1, 1, 1}, '┴': {1, 1, 0, 1}, '┼': {1, 1, 1, 1},
	'┣': {2, 2, 2, 0}, '┫': {2, 0, 2, 2}, '┳': {0, 2, 2, 2}, '┻': {2, 2, 0, 2}, '╋': {2, 2, 2, 2},
	'╴': {0, 0, 0, 1}, '╵': {1, 0, 0, 0}, '╶': {0, 1, 0, 0}, '╷': {0, 0, 1, 0},
	'╸': {0, 0, 0, 2}, '╹': {2, 0, 0, 0}, '╺': {0, 2, 0, 0}, '╻': {0, 0, 2, 0},
}

// roundCorners maps the rounded corners to the two edges their arc connects,
// as x and y signs from the cell center.
var roundCorners = map[rune][2]float64{
	'╭': {1, 1}, '╮': {-1, 1}, '╯': {-1, -1}, '╰': {1, -1},
}

// drawBox draws light and heavy box-drawing lines and rounded corners. Arms
// reach past the cell edge by a fraction of a pixel, so lines join their
// neighbours without a seam.
func drawBox(b *strings.Builder, r rune, fill string, x, y, w, h float64) bool {
	light := w * 0.14
	cx, cy := x+w/2, y+h/2

	if sign, ok := roundCorners[r]; ok {
		radius := w / 2
		ex := cx + sign[0]*(w/2+0.25)
		ey := cy + sign[1]*(h/2+0.25)

		sweep := 0
		if sign[0]*sign[1] > 0 {
			sweep = 1
		}

		fmt.Fprintf(b, `<path d="M%.2f %.2fH%.2fA%.2f %.2f 0 0 %d %.2f %.2fV%.2f" fill="none" stroke="%s" stroke-width="%.2f"/>`+"\n",
			ex, cy, cx+sign[0]*radius, radius, radius, 1-sweep, cx, cy+sign[1]*radius, ey, fill, light)

		return true
	}

	arms, ok := boxArms[r]
	if !ok {
		return false
	}

	rect := func(x0, y0, x1, y1 float64) {
		fmt.Fprintf(b, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" fill="%s" shape-rendering="crispEdges"/>`+"\n",
			x0, y0, x1-x0, y1-y0, fill)
	}

	for i, weight := range arms {
		if weight == 0 {
			continue
		}

		half := light * float64(weight) / 2

		switch i {
		case 0:
			rect(cx-half, y-0.25, cx+half, cy+half)
		case 1:
			rect(cx-half, cy-half, x+w+0.25, cy+half)
		case 2:
			rect(cx-half, cy-half, cx+half, y+h+0.25)
		case 3:
			rect(x-0.25, cy-half, cx+half, cy+half)
		}
	}

	return true
}

// drawBlock draws the block elements U+2580 to U+2595 as rectangles and
// reports whether r was one of them.
func drawBlock(b *strings.Builder, r rune, fill string, x, y, w, h float64) bool {
	type box struct{ x0, y0, x1, y1, opacity float64 }

	var boxes []box

	switch {
	case r == '█':
		boxes = []box{{0, 0, 1, 1, 1}}
	case r == '▀':
		boxes = []box{{0, 0, 1, 0.5, 1}}
	case r == '▐':
		boxes = []box{{0.5, 0, 1, 1, 1}}
	case r == '▔':
		boxes = []box{{0, 0, 1, 0.125, 1}}
	case r == '▕':
		boxes = []box{{0.875, 0, 1, 1, 1}}
	case r >= '▁' && r <= '▇': // lower eighths
		boxes = []box{{0, 1 - float64(r-'▀')/8, 1, 1, 1}}
	case r >= '▉' && r <= '▏': // left eighths
		boxes = []box{{0, 0, float64(0x2590-r) / 8, 1, 1}}
	case r == '░':
		boxes = []box{{0, 0, 1, 1, 0.25}}
	case r == '▒':
		boxes = []box{{0, 0, 1, 1, 0.5}}
	case r == '▓':
		boxes = []box{{0, 0, 1, 1, 0.75}}
	default:
		return false
	}

	for _, bx := range boxes {
		opacity := ""
		if bx.opacity < 1 {
			opacity = fmt.Sprintf(` fill-opacity="%.2f"`, bx.opacity)
		}

		fmt.Fprintf(b, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" fill="%s"%s shape-rendering="crispEdges"/>`+"\n",
			x+bx.x0*w, y+bx.y0*h, (bx.x1-bx.x0)*w+0.5, (bx.y1-bx.y0)*h+0.5, fill, opacity)
	}

	return true
}

func colorHex(c color.Color) string {
	if c == nil {
		return ""
	}

	r, g, b, _ := c.RGBA()

	return fmt.Sprintf("#%02X%02X%02X", r>>8, g>>8, b>>8)
}
