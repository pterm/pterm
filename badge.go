package pterm

import "io"

// A Badge is a short label on a filled background. It stands out more than
// anything else on a line, so use at most one per line. For tags that
// repeat, use a [Chip].
//
// A badge is one line high and a [Viewer], so it sits inside other text
// as an operand of [Println]:
//
//	pterm.Println(pterm.NewBadge("BETA").WithTone(pterm.ToneWarning), "Live reload")
//
// The zero Badge has no label and prints an empty line.
type Badge struct {
	label string

	tone    Tone
	hasTone bool
}

// NewBadge returns a badge with the text label, in upper case, on a
// [TonePrimary] background. Without colors a badge is bold upper-case text.
func NewBadge(label string) Badge {
	return Badge{label: label}
}

// WithTone returns a copy of the badge with the background color tone.
func (b Badge) WithTone(tone Tone) Badge {
	b.tone, b.hasTone = tone, true

	return b
}

// Render prints the badge on the default output. See "Printing" in the package doc.
func (b Badge) Render() { render(b) }

// String returns what Render would print. See "Printing" in the package doc.
func (b Badge) String() string { return sprint(b) }

// WriteTo writes the badge to w. See "Printing" in the package doc.
func (b Badge) WriteTo(w io.Writer) (int64, error) { return writeTo(b, w) }

// View returns the badge laid out for c. It makes Badge a [Viewer].
func (b Badge) View(c Canvas) string {
	label := upper(c.lk().cleanLine(b.label))
	if label == "" {
		return ""
	}

	tone := TonePrimary
	if b.hasTone {
		tone = b.tone
	}

	// Where the background adds nothing, without colors or on the default
	// tone, the badge is bold text: badge text without its background could
	// be unreadable, and the padding would be two loose spaces.
	filled := Style{fg: ToneBadgeText, bg: tone}
	if c.SprintStyle(filled, " ") == c.SprintStyle(Style{fg: ToneBadgeText}, " ") {
		return c.Truncate(c.SprintStyle(Style{bold: true}, label), c.Width())
	}

	filled.bold = true

	return c.Truncate(c.SprintStyle(filled, " "+label+" "), c.Width())
}
