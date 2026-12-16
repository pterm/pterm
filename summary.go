package pterm

import "io"

// A Summary prints the results of a run in one line, such as how many files
// were removed and skipped. Use it as the last line of the output.
//
//	3 removed · 1 skipped · 12.4 MB freed
//
// Where the line is wider than the width, it breaks between two facts.
//
// The zero Summary has no facts and prints nothing.
type Summary struct {
	facts []Pair

	tone    Tone
	hasTone bool
}

// NewSummary returns a summary of facts, in order. In each [Pair], Value is
// the figure, printed bold in [ToneAccent], and Key says what it counts. A
// pair with only one of the two set is plain text. The Hint field is not
// shown, and the zero Pair is skipped.
//
//	pterm.NewSummary([]pterm.Pair{
//		{Value: 3, Key: "removed"},
//		{Value: "12.4 MB", Key: "freed"},
//	}).Render()
//
// The summary reads facts when it renders and does not copy them.
func NewSummary(facts []Pair) Summary {
	return Summary{facts: facts}
}

// WithTone returns a copy of the summary whose figures use tone.
func (s Summary) WithTone(tone Tone) Summary {
	s.tone, s.hasTone = tone, true

	return s
}

// Render prints the summary on the default output. See "Printing" in the package doc.
func (s Summary) Render() { render(s) }

// String returns what Render would print. See "Printing" in the package doc.
func (s Summary) String() string { return sprint(s) }

// WriteTo writes the summary to w. See "Printing" in the package doc.
func (s Summary) WriteTo(w io.Writer) (int64, error) { return writeTo(s, w) }

// View returns the summary laid out for c. It makes Summary a [Viewer].
func (s Summary) View(c Canvas) string {
	tone := ToneAccent
	if s.hasTone {
		tone = s.tone
	}

	items := make([]string, 0, len(s.facts))

	for _, p := range s.facts {
		key, value, ok := pairParts(c, p)
		if !ok {
			continue
		}

		switch {
		case key != "" && value != "":
			items = append(items, c.SprintStyle(Style{fg: tone, bold: true}, value)+" "+c.Sprint(ToneMuted, key))
		default:
			items = append(items, key+value)
		}
	}

	return joinItems(c, items)
}
