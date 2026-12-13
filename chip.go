package pterm

import "io"

// A Chip is a quiet inline tag in brackets, such as [stable]. Unlike a
// [Badge] it may repeat on a line. It is one line high and a [Viewer], so
// it sits inside other text and in the cells of a [KeyValue] list:
//
//	pterm.Println("api", pterm.NewChip("go"), pterm.NewChip("grpc"))
//
// The zero Chip has no label and prints nothing, as does a chip whose
// label is empty.
type Chip struct {
	label string

	tone    Tone
	hasTone bool
}

// NewChip returns a chip with the text label in [ToneMuted], between faint
// brackets.
func NewChip(label string) Chip {
	return Chip{label: label}
}

// WithTone returns a copy of the chip in the color tone.
func (ch Chip) WithTone(tone Tone) Chip {
	ch.tone, ch.hasTone = tone, true

	return ch
}

// Render prints the chip on the default output. See "Printing" in the package doc.
func (ch Chip) Render() { render(ch) }

// String returns what Render would print. See "Printing" in the package doc.
func (ch Chip) String() string { return sprint(ch) }

// WriteTo writes the chip to w. See "Printing" in the package doc.
func (ch Chip) WriteTo(w io.Writer) (int64, error) { return writeTo(ch, w) }

// View returns the chip laid out for c. It makes Chip a [Viewer].
func (ch Chip) View(c Canvas) string {
	tone := ToneMuted
	if ch.hasTone {
		tone = ch.tone
	}

	label := c.lk().cleanLine(ch.label)
	if label == "" {
		return ""
	}

	// A chip that is too wide cuts its label and keeps both brackets.
	if width := c.Width(); width > 0 && c.Cells(label)+2 > width {
		label = c.Truncate(label, max(width-2, 1))
	}

	chip := c.Sprint(ToneFaint, "[") + c.Sprint(tone, label) + c.Sprint(ToneFaint, "]")

	return c.Truncate(chip, c.Width())
}
