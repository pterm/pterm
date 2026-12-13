package layout

import "strings"

// Border is the set of glyphs that draws a frame. A glyph may be wider than
// one column; an empty glyph draws nothing. When all three glyphs of the top
// or bottom edge are empty and there is no title, that edge is left out.
//
// A glyph may carry escape sequences of its own. It is then written as it is
// for every cell it fills, so color a border with [Frame.BorderStyle] instead.
type Border struct {
	TopLeft, Top, TopRight          string
	Left, Right                     string
	BottomLeft, Bottom, BottomRight string
}

// Frame describes a frame around a block of text for [Ruler.Frame]. The zero
// value draws no border, so the content comes back padded to its widest line.
type Frame struct {
	Border Border
	// BorderStyle is the SGR sequences that style the border, such as the
	// sequence that opens a color. It is written once in front of every run
	// of border glyphs, and a reset follows the run. Everything in it that
	// is no SGR sequence is ignored, and a glyph that carries escape
	// sequences of its own is left without it.
	BorderStyle string
	// Title is shown in the top edge, one space away from the glyphs around
	// it. It is cut without a mark when it does not fit, so callers that
	// want an ellipsis truncate it first.
	Title string
	// TitleAlign places the title at the start, center or end of the edge.
	TitleAlign Align
	// PaddingX is the number of spaces between the sides and the content.
	// With a fixed Width it shrinks to leave the content at least one
	// column where possible.
	PaddingX int
	// PaddingY is the number of empty lines above and below the content.
	PaddingY int
	// Width is the width of the whole frame. Content lines that are too wide
	// are cut. Below 1, the frame fits the content and the title. A frame
	// is never narrower than its two sides: a smaller Width is raised to
	// their width, which leaves no room for content.
	Width int
}

// Frame draws f around content and returns the lines of the frame. The
// inner width is rounded up to a multiple of the width of the top and bottom
// glyphs, so a glyph that is two columns wide in the current [Ruler] still
// lines up with the corners. The glyphs of each side are aligned towards the
// content when their widths differ.
func (r Ruler) Frame(content string, f Frame) string {
	bd := f.Border
	leftW := max(r.Width(bd.TopLeft), r.Width(bd.Left), r.Width(bd.BottomLeft))
	rightW := max(r.Width(bd.TopRight), r.Width(bd.Right), r.Width(bd.BottomRight))
	topW, bottomW := r.Width(bd.Top), r.Width(bd.Bottom)

	// An edge glyph that takes no columns cannot fill an edge.
	if topW == 0 {
		bd.Top, topW = "", 1
	}

	if bottomW == 0 {
		bd.Bottom, bottomW = "", 1
	}

	guard := hasEscape(content, f.Title, f.BorderStyle)
	title := r.normalize(strings.ReplaceAll(f.Title, "\n", " "), guard)
	padX := max(f.PaddingX, 0)

	var inner, contentW int

	if f.Width > 0 {
		inner = max(f.Width-leftW-rightW, 0)
		padX = min(padX, inner/2)
		contentW = inner - 2*padX
	} else {
		contentW = r.Width(content)
		inner = contentW + 2*padX

		if title != "" {
			inner = max(inner, r.Width(title)+2+2*topW)
		}

		for inner%topW != 0 || inner%bottomW != 0 {
			inner++
		}

		contentW = inner - 2*padX
	}

	fw := frameWriter{r: r, style: sgrOnly(f.BorderStyle), leftW: leftW, rightW: rightW}

	if bd.TopLeft != "" || bd.Top != "" || bd.TopRight != "" || title != "" {
		fw.left(bd.TopLeft)
		fw.edge(bd.Top, topW, inner, title, f.TitleAlign)
		fw.right(bd.TopRight)
	}

	for range max(f.PaddingY, 0) {
		fw.left(bd.Left)
		fw.text(spaces(inner))
		fw.right(bd.Right)
	}

	pad := spaces(padX)
	for line := range strings.SplitSeq(r.normalize(content, guard), "\n") {
		cell := spaces(contentW)
		if contentW > 0 {
			cell = r.pad(line, contentW, Start, guard)
		}

		fw.left(bd.Left)
		fw.text(pad + cell + pad)
		fw.right(bd.Right)
	}

	for range max(f.PaddingY, 0) {
		fw.left(bd.Left)
		fw.text(spaces(inner))
		fw.right(bd.Right)
	}

	if bd.BottomLeft != "" || bd.Bottom != "" || bd.BottomRight != "" {
		fw.left(bd.BottomLeft)
		fw.edge(bd.Bottom, bottomW, inner, "", Start)
		fw.right(bd.BottomRight)
	}

	return fw.b.String()
}

// sgrOnly returns the SGR sequences of s in the form that restores their
// combined state, or "" when they set nothing.
func sgrOnly(s string) string {
	var st style

	for i := 0; i < len(s); {
		if s[i] != esc {
			i++

			continue
		}

		n := escapeLen(s[i:])
		if params, ok := sgrParams(s[i : i+n]); ok {
			st.applySGR(params)
		}

		i += n
	}

	var b strings.Builder

	st.writeSGR(&b)

	return b.String()
}

// frameWriter writes the lines of a frame. It opens the border style once
// for each run of border glyphs that stand next to each other and closes it
// before any other text.
type frameWriter struct {
	r             Ruler
	b             strings.Builder
	style         string // the sequences that open the border style
	leftW, rightW int    // the widths of the two sides
	open          bool   // the border style is open
}

// glyphs writes border glyphs.
func (fw *frameWriter) glyphs(s string) {
	switch {
	case s == "":
		return
	case strings.IndexByte(s, esc) >= 0:
		// A glyph with escape sequences of its own ends in a reset, which
		// would end the border style for the glyphs after it as well.
		fw.text(fw.r.normalize(s, true))

		return

	case fw.style != "" && !fw.open:
		fw.b.WriteString(fw.style)
		fw.open = true
	}

	fw.b.WriteString(s)
}

// text writes text that is not part of the border.
func (fw *frameWriter) text(s string) {
	if s == "" {
		return
	}

	if fw.open {
		fw.b.WriteString(sgrReset)
		fw.open = false
	}

	fw.b.WriteString(s)
}

// left starts a line with the glyph of the left side, moved towards the
// content when the side is wider than the glyph.
func (fw *frameWriter) left(glyph string) {
	if fw.b.Len() > 0 {
		fw.b.WriteByte('\n')
	}

	fw.text(spaces(fw.leftW - fw.r.Width(glyph)))
	fw.glyphs(glyph)
}

// right ends a line with the glyph of the right side.
func (fw *frameWriter) right(glyph string) {
	fw.glyphs(glyph)
	fw.text(spaces(fw.rightW - fw.r.Width(glyph)))

	if fw.open {
		fw.b.WriteString(sgrReset)
		fw.open = false
	}
}

// edge writes a horizontal edge of n columns drawn with glyph, which is gw
// columns wide, with title set into it. Columns that a wide glyph cannot fill
// become spaces next to the title, so the glyphs still meet the corners.
func (fw *frameWriter) edge(glyph string, gw, n int, title string, a Align) {
	if title == "" || n < 2*gw+3 {
		fw.fill(glyph, gw, n)
		fw.text(spaces(n % gw))

		return
	}

	title = fw.r.Truncate(title, n-2*gw-2, "", End)
	seg := fw.r.Width(title) + 2

	before := gw

	switch a {
	case Center:
		before = (n - seg) / 2
	case End:
		before = n - seg - gw
	}

	after := n - before - seg

	fw.fill(glyph, gw, before)
	fw.text(spaces(before%gw+1) + title + spaces(after%gw+1))
	fw.fill(glyph, gw, after)
}

// fill writes glyph, which is gw columns wide, as often as it fits into n
// columns. An empty glyph fills with spaces.
func (fw *frameWriter) fill(glyph string, gw, n int) {
	if glyph == "" {
		fw.text(spaces(n / gw))

		return
	}

	fw.glyphs(strings.Repeat(glyph, n/gw))
}

// spaces returns n spaces, and no text for an n below 1.
func spaces(n int) string {
	return strings.Repeat(" ", max(n, 0))
}
