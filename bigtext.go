//nolint:revive // stub bodies leave their parameters unused; remove with the implementation
package pterm

import "io"

// BigText prints text in large letters built from block characters, five
// rows high and in [TonePrimary], for a program's title screen.
//
// The built-in font has the letters A to Z, the digits and common
// punctuation. Lower case prints as upper case, and other characters are
// left out. Styled text keeps its style: each big letter takes the color of
// the character it stands for.
//
//	pterm.NewBigText(pterm.Accent("P") + pterm.Primary("Term")).Render()
//
// Where the letters do not fit the width, the text breaks between words
// and then between letters.
//
// The zero BigText is empty and prints nothing.
type BigText struct {
	text string
}

// NewBigText returns text in big letters. A line break in text starts a new
// row of letters.
func NewBigText(text string) BigText {
	return BigText{text: text}
}

// WithGradient returns a copy of the big text colored with a gradient that
// runs from the tone from at the left edge to the tone to at the right,
// through any further tones given after them. It replaces the colors of
// the text.
//
//	pterm.NewBigText("ACME").WithGradient(pterm.TonePrimary, pterm.ToneAccent).Render()
func (b BigText) WithGradient(from, to Tone, more ...Tone) BigText {
	return b
}

// Render prints the big text on the default output. See "Printing" in the package doc.
func (b BigText) Render() {}

// String returns what Render would print. See "Printing" in the package doc.
func (b BigText) String() string {
	return ""
}

// View returns the big text laid out for c. It makes BigText a [Viewer].
func (b BigText) View(c Canvas) string {
	return ""
}

// WriteTo writes the big text to w. See "Printing" in the package doc.
func (b BigText) WriteTo(w io.Writer) (int64, error) {
	return 0, nil
}
