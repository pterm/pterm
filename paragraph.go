package pterm

import (
	"io"
	"strings"
)

// A Paragraph is running text that wraps at word boundaries to fit the
// width. Styled text inside it keeps its style across line breaks.
//
// The zero Paragraph is empty and prints an empty line.
type Paragraph struct {
	text  string
	width int
}

// NewParagraph returns a paragraph of text that wraps at 80 columns, or at
// the width of the output when that is narrower. Line breaks in text are
// kept, and a blank line starts a new paragraph.
//
//	pterm.NewParagraph(longDescription).Render()
func NewParagraph(text string) Paragraph {
	return Paragraph{text: text}
}

// WithWidth returns a copy of the paragraph that fits into columns terminal
// columns instead of the reading width of 80. It never gets wider than the
// width it is given. With an unknown output width and no WithWidth,
// nothing wraps.
func (p Paragraph) WithWidth(columns int) Paragraph {
	p.width = max(columns, 0)

	return p
}

// Render prints the paragraph on the default output. See "Printing" in the package doc.
func (p Paragraph) Render() { render(p) }

// String returns what Render would print. See "Printing" in the package doc.
func (p Paragraph) String() string { return sprint(p) }

// WriteTo writes the paragraph to w. See "Printing" in the package doc.
func (p Paragraph) WriteTo(w io.Writer) (int64, error) { return writeTo(p, w) }

// View returns the paragraph laid out for c. It makes Paragraph a [Viewer].
func (p Paragraph) View(c Canvas) string {
	width := proseWidth(c)
	if p.width > 0 {
		width = ownWidth(c, p.width)
	}

	// A view ends without a newline, so line breaks at the end go.
	return fitText(c, strings.TrimRight(c.clean(p.text), "\n"), width)
}
