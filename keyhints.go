package pterm

import (
	"fmt"
	"io"
	"strings"
)

// KeyHints is the line that tells the user which keys a waiting program
// answers to:
//
//	↑↓ move · enter select · q quit · every 5s
//
// Prompts print their own key hints. This printer is for programs that
// read keys themselves and for the footer of an [Area].
//
// Where the line is wider than the width, it breaks between two hints.
//
// The zero KeyHints has no hints and prints nothing.
type KeyHints struct {
	hints []Pair
}

// NewKeyHints returns key hints for hints. In each [Pair], Key is the key
// to press and Value says what it does. A pair with only one of the two
// set is a note, such as "every 5s", in the faint tone. The Hint field is
// not shown, and the zero Pair is skipped.
//
//	pterm.NewKeyHints([]pterm.Pair{
//		{Key: "up down", Value: "move"},
//		{Key: "enter", Value: "select"},
//		{Value: "every 5s"},
//	}).Render()
//
// Key takes the key names of a [KeyMap], separated by spaces. A key made
// only of the names up and down draws them as a person reads them: "up
// down" as ↑↓, and as up/down where the output draws ASCII glyphs. Any
// other text shows as it is, so "page up" stays "page up". A note that is
// a key alone follows the same rule.
//
// The key hints read hints when they render and do not copy them.
func NewKeyHints(hints []Pair) KeyHints {
	return KeyHints{hints: hints}
}

// Render prints the key hints on the default output. See "Printing" in the package doc.
func (k KeyHints) Render() { render(k) }

// String returns what Render would print. See "Printing" in the package doc.
func (k KeyHints) String() string { return sprint(k) }

// WriteTo writes the key hints to w. See "Printing" in the package doc.
func (k KeyHints) WriteTo(w io.Writer) (int64, error) { return writeTo(k, w) }

// View returns the key hints laid out for c. It makes KeyHints a [Viewer].
func (k KeyHints) View(c Canvas) string {
	items := make([]string, 0, len(k.hints))

	for _, p := range k.hints {
		key, value, ok := pairParts(c, p)
		if !ok {
			continue
		}

		switch {
		case key != "" && value != "":
			items = append(items, keyNames(c, key)+" "+c.Sprint(ToneFaint, value))
		case key != "":
			items = append(items, c.Sprint(ToneFaint, keyNames(c, key)))
		default:
			items = append(items, c.Sprint(ToneFaint, value))
		}
	}

	return joinItems(c, items)
}

// keyNames returns the key names in key, which are separated by spaces, as
// a person reads them: where every name is up or down, the names become
// their arrow glyphs, and any other key stays as it is. Arrows next to each
// other join without a space where each is one cell wide, as in ↑↓, and
// with a slash otherwise, as in up/down.
func keyNames(c Canvas, key string) string {
	names := strings.Fields(key)
	for _, name := range names {
		if name != "up" && name != "down" {
			return key
		}
	}

	var (
		b strings.Builder

		// prev is the width of the arrow before, or 0 after any other key.
		prev int
	)

	for i, name := range names {
		arrow := c.Glyph(GlyphArrowUp)
		if name == "down" {
			arrow = c.Glyph(GlyphArrowDown)
		}

		width := c.Cells(arrow)

		switch {
		case i == 0:
		case width == 1 && prev == 1:
		default:
			b.WriteString("/")
		}

		prev = width

		b.WriteString(arrow)
	}

	return b.String()
}

// pairParts returns the key and the value of p as clean text on one line
// and reports whether p shows anything. A value that is a [Viewer] is
// rendered for c.
func pairParts(c Canvas, p Pair) (key, value string, ok bool) {
	key = c.lk().cleanLine(p.Key)

	v := p.Value
	viewer, isViewer := viewerOf(v)

	switch {
	case v == nil:
	case isViewer:
		value = strings.ReplaceAll(viewer.View(c.WithWidth(0)), "\n", " ")
	default:
		value = c.lk().cleanLine(fmt.Sprint(operand(c, v)))
	}

	return key, value, key != "" || value != ""
}

// joinItems returns the parts of a one-line printer joined by the faint
// separator. Where the line is wider than the canvas, it breaks between
// two items, and an item that is wider than the canvas wraps by itself.
func joinItems(c Canvas, items []string) string {
	sep := c.Glyph(GlyphSeparator)

	// A separator of punctuation follows the item it closes, like a comma;
	// a mark stands between two spaces.
	if strings.ContainsAny(sep, ",;") {
		sep += " "
	} else {
		sep = " " + sep + " "
	}

	sep = c.Sprint(ToneFaint, sep)

	width := c.Width()
	if width <= 0 {
		return strings.Join(items, sep)
	}

	var (
		lines []string
		line  string
	)

	for _, item := range items {
		last := line[strings.LastIndexByte(line, '\n')+1:]
		if line != "" && c.Cells(last+sep+item) <= width {
			line += sep + item

			continue
		}

		if line != "" {
			lines = append(lines, line)
		}

		line = fitText(c, item, width)
	}

	if line != "" {
		lines = append(lines, line)
	}

	return strings.Join(lines, "\n")
}
