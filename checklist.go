package pterm

import (
	"io"
	"strings"
)

// A Checklist prints the state of a list of tasks, one status line each. It
// only shows state. To let the user tick items, ask with a [MultiSelect].
//
//	✓ Lint
//	✗ Integration tests  2 of 86 failed
//	● Publish
//	○ Deploy
//	– Smoke tests  skipped
//
// Pending and skipped entries are printed in quieter colors than the
// others. A text that does not fit wraps and continues under itself.
//
// The zero Checklist has no entries and prints nothing.
type Checklist struct {
	items []CheckItem
}

// NewChecklist returns a checklist of items, in order. An entry whose
// State is none of the constants is pending.
//
//	pterm.NewChecklist([]pterm.CheckItem{
//		{Text: "Lint", State: pterm.CheckDone},
//		{Text: "Deploy"}, // pending
//	}).Render()
func NewChecklist(items []CheckItem) Checklist {
	return Checklist{items: items}
}

// Render prints the checklist on the default output. See "Printing" in the package doc.
func (cl Checklist) Render() {
	render(cl)
}

// String returns what Render would print. See "Printing" in the package doc.
func (cl Checklist) String() string {
	return sprint(cl)
}

// View returns the checklist laid out for c. It makes Checklist a [Viewer].
func (cl Checklist) View(c Canvas) string {
	if len(cl.items) == 0 {
		return ""
	}

	lk := c.lk()
	out := make([]string, len(cl.items))

	for i, item := range cl.items {
		glyph, tone, muted := item.State.look()
		line := markLine(c, c.Glyph(glyph), tone, muted, lk.clean(item.Text), lk.cleanLine(item.Hint))

		// Further lines of the text stand under the text, not under the
		// mark.
		under := "\n" + strings.Repeat(" ", c.Cells(line.Mark))
		out[i] = line.Mark + strings.ReplaceAll(line.Text, "\n", under)
	}

	return finish(c, strings.Join(out, "\n"), c.Width())
}

// WriteTo writes the checklist to w. See "Printing" in the package doc.
func (cl Checklist) WriteTo(w io.Writer) (int64, error) {
	return writeTo(cl, w)
}

// look returns the mark of the state, its tone and whether the text of the
// entry is quieter than body text.
func (s CheckState) look() (glyph Glyph, tone Tone, muted bool) {
	switch s {
	case CheckRunning:
		// The still frame of a spinner, which turns in the accent tone.
		return GlyphInfo, ToneAccent, false
	case CheckDone:
		return GlyphSuccess, ToneSuccess, false
	case CheckFailed:
		return GlyphError, ToneDanger, false
	case CheckSkipped:
		return GlyphSkipped, ToneFaint, true
	}

	return GlyphPending, ToneFaint, true
}
