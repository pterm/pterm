package pterm

import (
	"io"
	"strings"

	"github.com/pterm/pterm/internal/layout"
)

// A Box draws a border around its content, with an optional title and
// footer. For a list of facts, a [KeyValue] list is usually easier to read,
// and for a note a [Callout].
//
//	╭─ Release 1.4.2 ───────────╮
//	│ 5 of 5 replicas healthy   │
//	╰───────────────────────────╯
//
// A box is as wide as its content and at most as wide as the output. The
// content gets the width that is left inside the frame, so a table or a
// paragraph in a box wraps to fit. A title or a footer that is wider than
// the content makes the box wider, up to that width, and is cut with an
// ellipsis beyond it.
//
// Content that aligns itself, such as a centered [Stack], counts as wide
// as it is without the move and is aligned inside the frame. With
// [Box.WithExpand], or with [Box.WithWidth] around such content, the box
// is as wide as that width and the content aligns within it.
//
// The zero Box is an empty frame.
type Box struct {
	content []any

	title, footer string
	titleAlign    Alignment

	border    Border
	hasBorder bool

	tone    Tone
	hasTone bool

	padY, padX int
	hasPad     bool

	expand bool
	width  int
}

// NewBox returns a box around content, with a [BorderRounded] frame in
// [ToneBorder] and one column of padding left and right.
//
//	pterm.NewBox("5 of 5 replicas healthy").WithTitle("Release 1.4.2").Render()
//
// The operands are content operands: strings and Viewers, and any other
// value formatted like [fmt.Sprint] does. Each operand starts on a new
// line, as in a [Stack]. Options give the box a title and a footer in its
// edges.
func NewBox(content ...any) Box {
	return Box{content: content}
}

// WithTitle returns a copy of the box with title set into its top edge, in
// bold.
func (b Box) WithTitle(title string) Box {
	b.title = title

	return b
}

// WithTitleAlign returns a copy of the box that places the title and the
// footer at the left, the center or the right of their edge. The default is
// [AlignLeft].
func (b Box) WithTitleAlign(alignment Alignment) Box {
	if alignment < AlignLeft || alignment > AlignRight {
		return b
	}

	b.titleAlign = alignment

	return b
}

// WithFooter returns a copy of the box with footer set into its bottom
// edge.
func (b Box) WithFooter(footer string) Box {
	b.footer = footer

	return b
}

// WithBorder returns a copy of the box framed in the given border style.
// With [BorderNone] only the padding remains.
func (b Box) WithBorder(border Border) Box {
	if border < BorderNone || border > BorderDouble {
		return b
	}

	b.border, b.hasBorder = border, true

	return b
}

// WithTone returns a copy of the box whose frame is drawn in tone. The
// default is [ToneBorder]. The title stays bold default text and the
// content keeps its own colors.
func (b Box) WithTone(tone Tone) Box {
	b.tone, b.hasTone = tone, true

	return b
}

// WithPadding returns a copy of the box with vertical blank rows above and
// below the content and horizontal blank columns left and right of it. The
// default is 0 rows and the theme's [SpacePadding], 1 column. In a narrow
// width, horizontal padding beyond one column gives way before the
// content does. A padding above 4096 counts as 4096.
func (b Box) WithPadding(vertical, horizontal int) Box {
	b.padY, b.padX, b.hasPad = capped(vertical), capped(horizontal), true

	return b
}

// WithExpand returns a copy of the box that fills the width it is given
// when on is true: the width of the output, or its cell in [Columns]. The
// default is false: the box is as wide as its content. On an output of
// unknown width the box stays as wide as its content.
func (b Box) WithExpand(on bool) Box {
	b.expand = on

	return b
}

// WithWidth returns a copy of the box that fits into columns terminal
// columns, frame included, instead of the width it is given. It holds
// where that width is unknown and never makes the box wider than a known
// width. The default is 0, the width it is given. A width above 4096
// columns counts as 4096.
func (b Box) WithWidth(columns int) Box {
	b.width = capped(columns)

	return b
}

// Render prints the box on the default output. See "Printing" in the package doc.
func (b Box) Render() {
	render(b)
}

// String returns what Render would print. See "Printing" in the package doc.
func (b Box) String() string {
	return sprint(b)
}

// View returns the box laid out for c. It makes Box a [Viewer].
func (b Box) View(c Canvas) string {
	avail := ownWidth(c, b.width)
	edges := frameOf(c, b.borderStyle())

	sides := 0
	if edges.Left != "" {
		sides = c.Cells(edges.Left) + c.Cells(edges.Right)
	}

	padX, padY := c.Space(SpacePadding), 0
	if b.hasPad {
		padX, padY = b.padX, b.padY
	}

	// Where the width is known, padding beyond one column gives way before
	// the content gets narrower than it needs, or than 12 columns. The last
	// column of padding goes only where the content would have none left:
	// its width must stay above 0, which would mean unknown. So content of
	// three columns gets one column in a box 5 columns wide, and two in a
	// box 4 columns wide, which has no padding left.
	//
	// The content is measured only where the padding can give way, and the
	// measured rendering is kept where it fits, so a box renders its
	// content once in most layouts and nested boxes do not double the work
	// at every level.
	contentWidth := 0
	unaligned, aligns := unalignedAll(b.content)

	var body string

	if avail > 0 {
		room := max(avail-sides, 1)

		var measured string

		if room-2*padX < layout.FitFloor {
			measured = stacked(c.WithWidth(room), b.content, 0, false)
			need := min(c.Cells(measured), layout.FitFloor)

			keep := min(padX, 1)
			if room-2*keep < 1 {
				keep = 0
			}

			padX = max(min(padX, (room-need)/2), keep)
		}

		contentWidth = max(room-2*padX, 1)

		// Content that aligns itself moved within the room, not within the
		// content width.
		if measured != "" && !aligns && c.Cells(measured) <= contentWidth {
			body = measured
		}
	}

	title, footer := c.lk().cleanLine(b.title), c.lk().cleanLine(b.footer)

	// The inner width runs between the two sides. A title in an edge needs
	// two edge glyphs and a space on both sides of it; without a border it
	// stands where the content does.
	titleCost := 4
	if sides == 0 {
		titleCost = 2 * padX
	}

	// A box as wide as its content measures content that aligns itself,
	// such as a centered stack, without the move, and aligns it within the
	// width it then draws, which a title may widen. With a width of its
	// own the box is that wide, and the content aligns within it.
	fill := b.expand || aligns && b.width > 0

	if aligns && !fill && contentWidth > 0 {
		natural := c.Cells(stacked(c.WithWidth(contentWidth), unaligned, 0, false))

		for _, text := range []string{title, footer} {
			if text != "" {
				natural = max(natural, c.Cells(text)+titleCost-2*padX)
			}
		}

		if natural < contentWidth {
			body = stacked(c.WithWidth(max(natural, 1)), b.content, 0, false)
		}
	}

	if body == "" {
		body = stacked(c.WithWidth(contentWidth), b.content, 0, false)
	}

	inner := c.Cells(body) + 2*padX

	for _, text := range []string{title, footer} {
		if text != "" {
			inner = max(inner, c.Cells(text)+titleCost)
		}
	}

	if avail > 0 {
		if fill {
			inner = avail - sides
		}

		inner = max(min(inner, avail-sides), 0)
	}

	frame := layout.Frame{
		Border:      edges,
		BorderStyle: opener(c, b.frameTone()),
		Title:       c.SprintStyle(Style{bold: true}, edgeText(c, title, inner-titleCost)),
		TitleAlign:  layoutAlign(b.titleAlign),
		PaddingX:    padX,
		PaddingY:    padY,
		Width:       inner + sides,
	}

	ruler := c.lk().ruler

	if sides == 0 {
		return clip(c, c.lk().laid(b.unframed(c, body, title, footer, frame)), avail)
	}

	out := ruler.Frame(body, frame)

	if footer = edgeText(c, footer, inner-titleCost); footer != "" {
		out = withFooter(ruler, out, frame, footer)
	}

	return clip(c, c.lk().laid(out), avail)
}

// unframed returns the box without a border: the padded content, with the
// title on a line above and the footer on a line below, both aligned within
// the content as the box aligns them in an edge.
func (b Box) unframed(c Canvas, body, title, footer string, frame layout.Frame) string {
	frame.Title = ""
	ruler := c.lk().ruler
	contentWidth := max(frame.Width-2*frame.PaddingX, 0)

	edge := func(text string, style Style) string {
		text = edgeText(c, text, contentWidth)
		if text == "" {
			return ""
		}

		at := frame.PaddingX + offset(contentWidth-c.Cells(text), b.titleAlign)

		return strings.Repeat(" ", at) + c.SprintStyle(style, text)
	}

	parts := []string{ruler.Frame(body, frame)}

	if top := edge(title, Style{bold: true}); top != "" {
		parts = append([]string{top}, parts...)
	}

	if bottom := edge(footer, Style{}); bottom != "" {
		parts = append(parts, bottom)
	}

	return strings.Join(parts, "\n")
}

// WriteTo writes the box to w. See "Printing" in the package doc.
func (b Box) WriteTo(w io.Writer) (int64, error) {
	return writeTo(b, w)
}

// borderStyle returns the border style of the box: [BorderRounded] unless
// an option set another.
func (b Box) borderStyle() Border {
	if b.hasBorder {
		return b.border
	}

	return BorderRounded
}

// frameTone returns the tone of the frame: [ToneBorder] unless an option
// set another.
func (b Box) frameTone() Tone {
	if b.hasTone {
		return b.tone
	}

	return ToneBorder
}

// frameOf returns the glyphs of the border style border as c draws them.
// [BorderNone] has none.
func frameOf(c Canvas, border Border) layout.Border {
	g := c.grid(border)

	return layout.Border{
		TopLeft: g.topLeft, Top: g.h, TopRight: g.topRight,
		Left: g.v, Right: g.v,
		BottomLeft: g.botLeft, Bottom: g.h, BottomRight: g.botRight,
	}
}

// opener returns the escape sequences that switch to tone on c: what
// c.Sprint puts in front of a text in that tone.
func opener(c Canvas, tone Tone) string {
	const mark = "|"

	styled := c.Sprint(tone, mark)

	return styled[:max(strings.Index(styled, mark), 0)]
}

// edgeText returns text cut with an ellipsis to fit room columns of an
// edge, or nothing where the edge has no room for one character and the
// ellipsis.
func edgeText(c Canvas, text string, room int) string {
	// A title cut down to its ellipsis says nothing.
	if text == "" || room < 1 || c.Cells(text) > room && room <= c.Cells(c.Glyph(GlyphEllipsis)) {
		return ""
	}

	return c.Truncate(text, room)
}

// withFooter returns the framed lines out with footer set into the bottom
// edge. The edge is drawn as the top edge of an empty frame whose top
// glyphs are the bottom ones, which places the footer as a title is placed.
func withFooter(ruler layout.Ruler, out string, frame layout.Frame, footer string) string {
	bd := frame.Border

	edge := layout.Frame{
		Border:      layout.Border{TopLeft: bd.BottomLeft, Top: bd.Bottom, TopRight: bd.BottomRight},
		BorderStyle: frame.BorderStyle,
		Title:       footer,
		TitleAlign:  frame.TitleAlign,
		Width:       frame.Width,
	}

	bottom, _, _ := strings.Cut(ruler.Frame("", edge), "\n")
	body := out[:strings.LastIndexByte(out, '\n')+1]

	return body + bottom
}
