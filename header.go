package pterm

import (
	"io"

	"github.com/pterm/pterm/internal/layout"
)

// A Header is the banner at the top of a program's output: an optional
// badge with the program name, the title in bold, a description and a rule
// across the width.
//
//	 ACME   deploy  Roll out a service to a cluster
//	────────────────────────────────────────────────
//
// A header is meant for the top of the output, not for the inside of a
// [Flow]. One blank line follows it, on the output and in a container, see
// "Blank lines" in the package doc.
//
// The zero Header has no title and prints the rule alone.
type Header struct {
	title, badge, description string

	tone    Tone
	hasTone bool
}

// NewHeader returns a header with the given title. Options add the badge
// in front of it and the description behind it.
//
//	pterm.NewHeader("deploy").WithBadge("ACME").WithDescription("Roll out a service").Render()
func NewHeader(title string) Header {
	return Header{title: title}
}

// WithBadge returns a copy of the header with a badge in front of the
// title, usually the name of the program.
func (h Header) WithBadge(label string) Header {
	h.badge = label

	return h
}

// WithDescription returns a copy of the header that says in one sentence
// what the program or command does, in [ToneMuted] behind the title. A
// description that does not fit on the line moves to lines of its own
// below the title.
func (h Header) WithDescription(description string) Header {
	h.description = description

	return h
}

// WithTone returns a copy of the header whose badge and title use tone. The
// default is [TonePrimary].
func (h Header) WithTone(tone Tone) Header {
	h.tone, h.hasTone = tone, true

	return h
}

// Render prints the header on the default output. See "Printing" in the package doc.
func (h Header) Render() { render(h) }

// String returns what Render would print. See "Printing" in the package doc.
func (h Header) String() string { return sprint(h) }

// WriteTo writes the header to w. See "Printing" in the package doc.
func (h Header) WriteTo(w io.Writer) (int64, error) { return writeTo(h, w) }

// View returns the header laid out for c. It makes Header a [Viewer].
func (h Header) View(c Canvas) string {
	tone := TonePrimary
	if h.hasTone {
		tone = h.tone
	}

	head := NewBadge(h.badge).WithTone(tone).View(c.WithWidth(0))

	if title := c.lk().cleanLine(h.title); title != "" {
		if head != "" {
			head += hintGap
		}

		head += c.SprintStyle(Style{fg: tone, bold: true}, title)
	}

	width := c.Width()
	description := c.lk().cleanLine(h.description)

	var lines string

	switch {
	case description == "":
		lines = fitText(c, head, width)
	case head == "":
		lines = fitText(c, c.Sprint(ToneMuted, description), proseWidth(c))
	case width <= 0 || c.Cells(head)+len(hintGap)+c.Cells(description) <= width:
		lines = head + hintGap + c.Sprint(ToneMuted, description)
	default:
		lines = fitText(c, head, width) + "\n" + fitText(c, c.Sprint(ToneMuted, description), proseWidth(c))
	}

	// A view ends no line in spaces, not even those the caller wrote.
	lines = layout.TrimRight(lines)

	rule := NewRule().View(c)
	if lines == "" {
		return rule
	}

	return lines + "\n" + rule
}
