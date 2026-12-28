package pterm

import (
	"io"
	"strings"
)

// A Rule is a horizontal line across the width, optionally with a bold
// title set into it.
//
//	── Results ───────────────────────────
//
// The zero Rule is a plain rule, the same as [NewRule] returns.
type Rule struct {
	title string
	width int

	tone    Tone
	hasTone bool
}

// ruleWidth is the width of a rule where neither the canvas nor the rule
// sets one.
const ruleWidth = 80

// NewRule returns a rule in [ToneBorder] that spans the width: a divider.
// [Rule.WithTitle] sets a title into it.
//
//	pterm.NewRule().WithTitle("Results").Render()
func NewRule() Rule {
	return Rule{}
}

// WithTitle returns a copy of the rule with title set into the line near
// its left end. A title that does not fit is cut with an ellipsis, and on
// a rule too narrow for any of it the title goes.
func (r Rule) WithTitle(title string) Rule {
	r.title = title

	return r
}

// WithTone returns a copy of the rule drawn in the color tone.
func (r Rule) WithTone(tone Tone) Rule {
	r.tone, r.hasTone = tone, true

	return r
}

// WithWidth returns a copy of the rule that is columns terminal columns
// wide at most. The default of 0 spans the width it is given, or 80
// columns when that is unknown.
func (r Rule) WithWidth(columns int) Rule {
	r.width = max(columns, 0)

	return r
}

// Render prints the rule on the default output. See "Printing" in the package doc.
func (r Rule) Render() { render(r) }

// String returns what Render would print. See "Printing" in the package doc.
func (r Rule) String() string { return sprint(r) }

// WriteTo writes the rule to w. See "Printing" in the package doc.
func (r Rule) WriteTo(w io.Writer) (int64, error) { return writeTo(r, w) }

// View returns the rule laid out for c. It makes Rule a [Viewer].
func (r Rule) View(c Canvas) string {
	tone := ToneBorder
	if r.hasTone {
		tone = r.tone
	}

	width := ownWidth(c, r.width)
	if width <= 0 {
		width = ruleWidth
	}

	line := c.line(lineRule)
	fill := func(cells int) string {
		return c.Sprint(tone, strings.Repeat(line, max(cells, 0)/max(c.Cells(line), 1)))
	}

	title := c.lk().cleanLine(r.title)
	if title == "" {
		return fill(width)
	}

	// Two rule characters, a space, the title, a space and at least one
	// rule character to its right.
	lead := 2 * c.Cells(line)

	// A title cut to its ellipsis says nothing, so it needs two cells.
	room := width - lead - 3
	if room < 2 {
		return fill(width)
	}

	// On a canvas of unknown width nothing is cut: a long title makes the
	// rule longer.
	if c.Width() > 0 || r.width > 0 {
		title = c.Truncate(title, room)
	}

	head := fill(lead) + " " + c.SprintStyle(Style{bold: true}, title) + " "

	return head + fill(max(width-c.Cells(head), c.Cells(line)))
}
