package pterm

import (
	"io"
	"strconv"
	"strings"

	"github.com/pterm/pterm/internal/layout"
)

// A List prints items with bullets or numbers. Items may nest, two columns
// per level, and each level has its own bullet.
//
//	pterm.NewListFromNodes(steps).Render()
//
//	• Build the image
//	• Run the migrations
//	  – schema first
//	  – then data  in batches of 500
//	• Switch traffic
//
// An item that does not fit wraps and continues under its text, at 80
// columns at most.
//
// The zero List has no items and prints nothing.
type List struct {
	nodes []Node

	ordered bool

	bullet    glyphForms
	hasBullet bool

	tone    Tone
	hasTone bool
}

// NewList returns a bulleted list of items. [List.WithOrdered] makes it a
// numbered list.
//
//	pterm.NewList([]string{"Build the image", "Run the migrations"}).Render()
func NewList(items []string) List {
	nodes := make([]Node, len(items))
	for i, item := range items {
		nodes[i] = Node{Text: item}
	}

	return List{nodes: nodes}
}

// NewListFromNodes returns a nested list: the children of a [Node] are
// indented under it. [List.WithOrdered] numbers the items.
//
//	pterm.NewListFromNodes([]pterm.Node{
//		{Text: "Run the migrations", Children: []pterm.Node{{Text: "schema first"}}},
//	}).Render()
func NewListFromNodes(nodes []Node) List {
	return List{nodes: nodes}
}

// NewListFromIndented returns a nested list read from indented text: every
// line is an item, and a line indented deeper than the one above is nested
// under it. A line indented less goes back to the last item above it that
// is indented less than itself. Spaces and tabs both indent, a tab to the
// next multiple of four columns; blank lines are skipped.
//
//	pterm.NewListFromIndented("Build\nDeploy\n  staging\n  production").Render()
func NewListFromIndented(text string) List {
	return List{nodes: parseIndented(text)}
}

// WithOrdered returns a copy of the list that numbers its items instead of
// drawing bullets when on is true. Nested items are numbered per level, and
// the numbers line up on their periods. The default is false.
func (l List) WithOrdered(on bool) List {
	l.ordered = on

	return l
}

// WithBullet returns a copy of the list that draws a bullet of your own on
// every level: unicode where the output draws Unicode glyphs, ascii where
// it draws ASCII. An empty form leaves that mode to the bullets of the
// glyph table, so WithBullet("→", "") draws → and the ASCII bullets, and
// WithBullet("", "") restores the glyph table. It has no effect on an
// ordered list. To change the bullets of every list, change [GlyphBullet],
// [GlyphBulletSecond] and [GlyphBulletThird] in the glyph table of the
// output.
func (l List) WithBullet(unicode, ascii string) List {
	l.bullet = glyphForms{unicode: unicode, ascii: ascii}
	l.hasBullet = unicode != "" || ascii != ""

	return l
}

// WithTone returns a copy of the list whose bullets or numbers use tone.
// The default is [ToneFaint].
func (l List) WithTone(tone Tone) List {
	l.tone, l.hasTone = tone, true

	return l
}

// Render prints the list on the default output. See "Printing" in the package doc.
func (l List) Render() {
	render(l)
}

// String returns what Render would print. See "Printing" in the package doc.
func (l List) String() string {
	return sprint(l)
}

// View returns the list laid out for c. It makes List a [Viewer].
func (l List) View(c Canvas) string {
	if len(l.nodes) == 0 {
		return ""
	}

	tone := ToneFaint
	if l.hasTone {
		tone = l.tone
	}

	draw := listDraw{l: l, c: c, tone: tone, width: proseWidth(c), indent: c.Space(SpaceIndent)}
	draw.items(l.nodes, 0, 0)

	return finish(c, strings.Join(draw.out, "\n"), c.Width())
}

// WriteTo writes the list to w. See "Printing" in the package doc.
func (l List) WriteTo(w io.Writer) (int64, error) {
	return writeTo(l, w)
}

// listDraw is a list that is being laid out.
type listDraw struct {
	l     List
	c     Canvas
	tone  Tone
	width int

	// indent is how far each level is indented. On a narrow canvas deep
	// levels stop moving right where their text would get fewer than
	// minText cells.
	indent int

	out []string
}

// items lays out the items of one level, depth levels deep and indent
// columns in.
func (d *listDraw) items(nodes []Node, depth, indent int) {
	lk := d.c.lk()
	numbers := len(strconv.Itoa(len(nodes))) + 1

	// Nested numbers start under the text of their item, which a long
	// number pushes further right than the indent of a level.
	step := d.indent
	if d.l.ordered {
		step = max(step, numbers+1)
	}

	for i, node := range nodes {
		marker := d.marker(depth)
		if d.l.ordered {
			marker = strconv.Itoa(i+1) + "."
			marker = strings.Repeat(" ", numbers-len(marker)) + marker
		}

		lead := indent
		if d.width > 0 {
			lead = max(min(lead, d.width-d.c.Cells(marker)-1-minText), 0)
		}

		first := strings.Repeat(" ", lead)
		rest := first

		if marker != "" {
			cells := d.c.Cells(marker)
			marker = strings.TrimLeft(marker, " ")
			first += strings.Repeat(" ", cells-d.c.Cells(marker)) + d.c.Sprint(d.tone, marker) + " "
			rest += strings.Repeat(" ", cells+1)
		}

		text := lk.clean(node.Text)
		if node.Hint != "" {
			text = hintBehind(d.c, text, lk.cleanLine(node.Hint))
		}

		// Only the indent of a level is structure; a top-level item keeps
		// wrapping behind its bullet.
		room := d.width
		if lead > 0 {
			room -= d.c.Cells(first)
		}

		d.out = append(d.out, layout.TrimRight(prefixed(d.c, text, d.width, room, first, rest)))
		d.items(node.Children, depth+1, indent+step)
	}
}

// marker returns the bullet of the level depth.
func (d *listDraw) marker(depth int) string {
	if d.l.hasBullet {
		form := d.l.bullet.unicode
		if d.c.lk().ascii {
			form = d.l.bullet.ascii
		}

		if form != "" {
			return d.c.lk().cleanLine(form)
		}
	}

	switch depth {
	case 0:
		return d.c.Glyph(GlyphBullet)
	case 1:
		return d.c.Glyph(GlyphBulletSecond)
	}

	return d.c.Glyph(GlyphBulletThird)
}
