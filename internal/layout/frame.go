package layout

import "strings"

// Border is the set of glyphs that draws a frame. A glyph may be styled and
// may be wider than one column; an empty glyph draws nothing. When all three
// glyphs of the top or bottom edge are empty and there is no title, that edge
// is left out.
type Border struct {
	TopLeft, Top, TopRight          string
	Left, Right                     string
	BottomLeft, Bottom, BottomRight string
}

// Frame describes a frame around a block of text for [Ruler.Frame]. The zero
// value draws no border, so the content comes back padded to its widest line.
type Frame struct {
	Border Border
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
	// are cut. Below 1, the frame fits the content and the title.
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

	title := r.normalize(strings.ReplaceAll(f.Title, "\n", " "))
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

	var lines []string

	if bd.TopLeft != "" || bd.Top != "" || bd.TopRight != "" || title != "" {
		lines = append(lines, r.Pad(bd.TopLeft, leftW, End)+
			r.edge(bd.Top, topW, inner, title, f.TitleAlign)+
			r.Pad(bd.TopRight, rightW, Start))
	}

	blank := r.Pad(bd.Left, leftW, End) + strings.Repeat(" ", inner) + r.Pad(bd.Right, rightW, Start)
	for range max(f.PaddingY, 0) {
		lines = append(lines, blank)
	}

	pad := strings.Repeat(" ", padX)
	for line := range strings.SplitSeq(r.normalize(content), "\n") {
		cell := strings.Repeat(" ", contentW)
		if contentW > 0 {
			cell = r.Pad(line, contentW, Start)
		}

		lines = append(lines, r.Pad(bd.Left, leftW, End)+pad+cell+pad+r.Pad(bd.Right, rightW, Start))
	}

	for range max(f.PaddingY, 0) {
		lines = append(lines, blank)
	}

	if bd.BottomLeft != "" || bd.Bottom != "" || bd.BottomRight != "" {
		lines = append(lines, r.Pad(bd.BottomLeft, leftW, End)+
			r.edge(bd.Bottom, bottomW, inner, "", Start)+
			r.Pad(bd.BottomRight, rightW, Start))
	}

	return strings.Join(lines, "\n")
}

// edge returns a horizontal edge of n columns drawn with glyph, which is gw
// columns wide, with title set into it. Columns that a wide glyph cannot fill
// become spaces next to the title, so the glyphs still meet the corners.
func (r Ruler) edge(glyph string, gw, n int, title string, a Align) string {
	if title == "" || n < 2*gw+3 {
		return fill(glyph, gw, n) + strings.Repeat(" ", n%gw)
	}

	title = r.Truncate(title, n-2*gw-2, "", End)
	seg := r.Width(title) + 2

	before := gw

	switch a {
	case Center:
		before = (n - seg) / 2
	case End:
		before = n - seg - gw
	}

	after := n - before - seg

	return fill(glyph, gw, before) + strings.Repeat(" ", before%gw+1) +
		title + strings.Repeat(" ", after%gw+1) + fill(glyph, gw, after)
}

// fill repeats glyph, which is gw columns wide, as often as it fits into n
// columns. An empty glyph fills with spaces.
func fill(glyph string, gw, n int) string {
	if glyph == "" {
		glyph = " "
	}

	return strings.Repeat(glyph, n/gw)
}
