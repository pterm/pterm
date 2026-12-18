package pterm

import (
	"io"
	"strings"

	"github.com/pterm/pterm/internal/layout"
)

// An EmptyState tells the user that there is nothing to show and, with a
// hint, what to do next. Use it where a list or a table has no rows.
//
//	○ No deployments yet
//	  Create the first one with acme deploy <service>
//
// The zero EmptyState has no text and prints the mark alone.
type EmptyState struct {
	text, hint string
}

// NewEmptyState returns an empty state with the message text.
// [EmptyState.WithHint] adds what the reader can do next.
//
//	pterm.NewEmptyState("No deployments yet").
//		WithHint("Create the first one with acme deploy <service>").
//		Render()
func NewEmptyState(text string) EmptyState {
	return EmptyState{text: text}
}

// WithHint returns a copy of the empty state that prints hint in the faint
// tone under the text, usually the next step for the reader. Styled text
// in the hint keeps its style, so a command can stand out:
// "Create one with " + pterm.Code("acme deploy").
func (e EmptyState) WithHint(hint string) EmptyState {
	e.hint = hint

	return e
}

// Render prints the empty state on the default output. See "Printing" in the package doc.
func (e EmptyState) Render() { render(e) }

// String returns what Render would print. See "Printing" in the package doc.
func (e EmptyState) String() string { return sprint(e) }

// WriteTo writes the empty state to w. See "Printing" in the package doc.
func (e EmptyState) WriteTo(w io.Writer) (int64, error) { return writeTo(e, w) }

// View returns the empty state laid out for c. It makes EmptyState a [Viewer].
func (e EmptyState) View(c Canvas) string {
	// A view ends without a newline, so line breaks at the end go.
	text := strings.TrimRight(c.clean(e.text), "\n")
	hint := strings.TrimRight(c.clean(e.hint), "\n")

	line := markLine(c, c.Glyph(GlyphPending), ToneFaint, true, text, "")

	// Lines after the first stand under the text, as those of a status do.
	indent := c.Cells(line.Mark)
	first, rest, more := strings.Cut(line.Text, "\n")

	out := strings.TrimRight(line.Mark+first, " ")
	if more {
		out += "\n" + layout.Indent(rest, indent)
	}

	if hint != "" {
		under := strings.Repeat(" ", indent)
		out += "\n" + c.lk().laid(c.lk().ruler.WrapPrefix(c.Sprint(ToneFaint, hint), proseWidth(c), layout.KeepSpaces, under, under))
	}

	// The mark and the indent are wider than a canvas of one cell, and the
	// clip leaves the indent as spaces at the end of a line.
	return finish(c, out, c.Width())
}
