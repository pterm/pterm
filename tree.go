package pterm

import (
	"io"
	"strings"
)

// A Tree prints hierarchical data with branch lines, such as a directory
// tree.
//
//	api
//	├─ cmd
//	│  └─ server  main package
//	├─ internal
//	│  └─ store
//	└─ go.mod
//
// A root is printed in bold at the left edge and its entries branch off
// below it. A text that does not fit wraps and continues under itself.
//
// The zero Tree has no roots and prints nothing.
type Tree struct {
	roots []Node
}

// A treeLine is a part of the branch lines in front of a tree entry. Each
// is three cells wide.
type treeLine int

const (
	// treeBranch leads an entry that has siblings below it.
	treeBranch treeLine = iota

	// treeLast leads the last entry of its parent.
	treeLast

	// treeStem passes an entry whose parent has siblings below it.
	treeStem

	// treeGap passes an entry whose parent was the last one.
	treeGap
)

// treeLines are the Unicode and the ASCII forms of the branch lines. Like
// the other lines, they are not in the glyph table and turn ASCII with it.
var treeLines = [...]glyphForms{
	treeBranch: {"├─ ", "|- "},
	treeLast:   {"└─ ", "`- "},
	treeStem:   {"│  ", "|  "},
	treeGap:    {"   ", "   "},
}

// NewTree returns a tree for each of roots, one below the other. Most trees
// have one root.
//
//	pterm.NewTree([]pterm.Node{{
//		Text: "api",
//		Children: []pterm.Node{
//			{Text: "cmd", Children: []pterm.Node{{Text: "server", Hint: "main package"}}},
//			{Text: "go.mod"},
//		},
//	}}).Render()
func NewTree(roots []Node) Tree {
	return Tree{roots: roots}
}

// NewTreeFromIndented returns a tree read from indented text: every line is
// an entry, and a line indented deeper than the one above is its child. A
// line indented less goes back to the last entry above it that is
// indented less than itself, and is a root when there is none, so the
// lines with the smallest indent are the roots. Spaces and tabs both
// indent, a tab to the next multiple of four columns; blank lines are
// skipped.
//
//	pterm.NewTreeFromIndented("api\n  cmd\n    server\n  go.mod").Render()
func NewTreeFromIndented(text string) Tree {
	return Tree{roots: parseIndented(text)}
}

// Render prints the tree on the default output. See "Printing" in the package doc.
func (t Tree) Render() {
	render(t)
}

// String returns what Render would print. See "Printing" in the package doc.
func (t Tree) String() string {
	return sprint(t)
}

// View returns the tree laid out for c. It makes Tree a [Viewer].
func (t Tree) View(c Canvas) string {
	if len(t.roots) == 0 {
		return ""
	}

	draw := treeDraw{c: c}

	for _, root := range t.roots {
		draw.entry(root, true, "", "")
		draw.children(root.Children, "")
	}

	return finish(c, strings.Join(draw.out, "\n"), c.Width())
}

// WriteTo writes the tree to w. See "Printing" in the package doc.
func (t Tree) WriteTo(w io.Writer) (int64, error) {
	return writeTo(t, w)
}

// treeDraw is a tree that is being laid out.
type treeDraw struct {
	c   Canvas
	out []string
}

// line returns the branch line l as the canvas draws it.
func (d *treeDraw) line(l treeLine) string {
	if d.c.lk().ascii {
		return treeLines[l].ascii
	}

	return treeLines[l].unicode
}

// children lays out the entries below an entry, whose branch lines are
// prefix.
func (d *treeDraw) children(nodes []Node, prefix string) {
	for i, node := range nodes {
		branch, stem := d.line(treeBranch), d.line(treeStem)
		if i == len(nodes)-1 {
			branch, stem = d.line(treeLast), d.line(treeGap)
		}

		d.entry(node, false, prefix+branch, prefix+stem)
		d.children(node.Children, prefix+stem)
	}
}

// entry lays out the text and hint of one entry behind the branch lines
// first, and its further lines behind rest. A root is bold.
func (d *treeDraw) entry(node Node, root bool, first, rest string) {
	c, lk := d.c, d.c.lk()

	text := lk.clean(node.Text)
	if root {
		text = c.SprintStyle(Style{bold: true}, text)
	}

	if node.Hint != "" {
		text = hintBehind(c, text, lk.cleanLine(node.Hint))
	}

	width := c.Width()
	room := width - c.Cells(first)

	if first != "" {
		first, rest = c.Sprint(ToneBorder, first), c.Sprint(ToneBorder, rest)
	}

	d.out = append(d.out, prefixed(c, text, width, room, first, rest))
}
