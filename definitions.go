package pterm

import "io"

// Definitions prints terms with their descriptions in two columns, the
// layout of help output for flags and of a glossary. A description wraps
// inside its own column, at 80 columns at most.
//
//	--env <name>   Environment to deploy to. Defaults to the one named in
//	               acme.toml.
//	-y, --yes      Answer every confirmation with yes.
//
// When the terms leave fewer than 24 columns for the descriptions, each
// description starts on the line below its term, four columns in.
//
// The zero Definitions has no terms and prints nothing.
type Definitions struct {
	terms []Pair
}

const (
	// definitionsMinValue is the narrowest description column before the
	// descriptions move below their terms.
	definitionsMinValue = 24

	// definitionsIndent is the indent of a description below its term.
	definitionsIndent = 4
)

// NewDefinitions returns a definition list. In each [Pair], Key is the term
// and Value its description. The Hint field is not shown.
//
//	pterm.NewDefinitions([]pterm.Pair{
//		{Key: "--env <name>", Value: "Environment to deploy to."},
//		{Key: "-y, --yes", Value: "Answer every confirmation with yes."},
//	}).Render()
func NewDefinitions(terms []Pair) Definitions {
	return Definitions{terms: terms}
}

// Render prints the definition list on the default output. See "Printing" in the package doc.
func (d Definitions) Render() {
	render(d)
}

// String returns what Render would print. See "Printing" in the package doc.
func (d Definitions) String() string {
	return sprint(d)
}

// View returns the definition list laid out for c. It makes Definitions a [Viewer].
func (d Definitions) View(c Canvas) string {
	return columns{
		keyTone:     ToneAccent,
		width:       proseWidth(c),
		minValue:    definitionsMinValue,
		stackIndent: definitionsIndent,
	}.view(c, d.terms)
}

// WriteTo writes the definition list to w. See "Printing" in the package doc.
func (d Definitions) WriteTo(w io.Writer) (int64, error) {
	return writeTo(d, w)
}
