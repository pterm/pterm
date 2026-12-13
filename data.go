//nolint:revive // stub bodies leave their parameters unused; remove with the implementation
package pterm

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/pterm/pterm/internal/layout"
)

// A Pair is one row of two-part data: a key and its value. Write pairs
// with field names:
//
//	pterm.Pair{Key: "Version", Value: "1.4.2", Hint: "released 2 hours ago"}
//
// Four printers take pairs, and each reads the fields in its own terms:
//
//	KeyValue      Key is the label, Value the fact
//	Definitions   Key is the term, Value its description
//	KeyHints      Key is the key to press, Value what it does
//	Summary       Value is the figure, Key what it counts ("3 passed")
//
// Value is a content operand: a string, a [Viewer] such as a [Chip] or a
// [Meter], or any other value, which is formatted like [fmt.Sprint] does.
// A [time.Duration] reads like 1m 12s or 4d.
//
// A pair with only Key or only Value set is plain text: the printer shows
// that one text without a second column, which serves as a note between
// rows. A Value of nil or "" counts as not set. The zero Pair is an empty
// row; [KeyHints] and [Summary] skip it.
type Pair struct {
	// Key is the label, term or key name on the left.
	Key string

	// Value is the content on the right.
	Value any

	// Hint is optional secondary text printed in the faint tone, two spaces
	// behind the first line of the value. [Definitions], [KeyHints] and
	// [Summary] do not show it.
	Hint string
}

// A Node is one entry of hierarchical data: a text and the entries under
// it. [Tree] and nested [List] values take nodes.
//
//	pterm.Node{Text: "cmd", Children: []pterm.Node{{Text: "server", Hint: "main package"}}}
//
// The zero Node is an entry with an empty text and no children.
type Node struct {
	// Text is the entry itself.
	Text string

	// Hint is optional secondary text printed in the faint tone, two spaces
	// behind the text.
	Hint string

	// Children are the entries one level below this one.
	Children []Node
}

// A CheckState is how far one entry of a [Checklist] has come.
//
// The zero CheckState is [CheckPending].
type CheckState int

// The states of a checklist entry.
const (
	// CheckPending marks an entry that has not started. It is the zero
	// value. Mark ○.
	CheckPending CheckState = iota

	// CheckRunning marks an entry that is in progress. Mark ●, which does
	// not move: a checklist is printed once. For a line that animates,
	// start a [Spinner].
	CheckRunning

	// CheckDone marks an entry that succeeded. Mark ✓.
	CheckDone

	// CheckFailed marks an entry that failed. Mark ✗.
	CheckFailed

	// CheckSkipped marks an entry that was left out on purpose. Mark –.
	CheckSkipped
)

// String returns the name of the constant in lower case, such as "pending",
// and a text like CheckState(42) for a value that is none of them.
func (s CheckState) String() string {
	switch s {
	case CheckPending:
		return "pending"
	case CheckRunning:
		return "running"
	case CheckDone:
		return "done"
	case CheckFailed:
		return "failed"
	case CheckSkipped:
		return "skipped"
	}

	return fmt.Sprintf("CheckState(%d)", int(s))
}

// A CheckItem is one entry of a [Checklist].
//
//	pterm.CheckItem{Text: "Integration tests", State: pterm.CheckFailed, Hint: "2 of 86 failed"}
//
// The zero CheckItem is a pending entry with an empty text.
type CheckItem struct {
	// Text is the entry itself.
	Text string

	// State is how far the entry has come. The zero value is
	// [CheckPending].
	State CheckState

	// Hint is optional secondary text printed in the faint tone, two spaces
	// behind the text.
	Hint string
}

// hasContent reports whether v, the Value of a [Pair], is set: nil and the
// empty string are not.
func hasContent(v any) bool {
	if v == nil {
		return false
	}

	s, ok := v.(string)

	return !ok || s != ""
}

// content returns the content operand v laid out for c in a column of
// width cells, 0 for an unknown width, with the faint hint, which is
// clean, behind its first line. A [Viewer] lays itself out for the column;
// any other value becomes clean text, wrapped at the width together with
// the hint.
func content(c Canvas, v any, hint string, width int) string {
	if viewer, ok := viewerOf(v); ok {
		return withHint(c, viewer.View(c.WithWidth(width)), hint, width)
	}

	var text string

	switch v := v.(type) {
	case string:
		text = v
	case time.Duration:
		text = durationValue(v)
	default:
		text = fmt.Sprint(operand(c, v))
	}

	return fitText(c, withHint(c, c.clean(text), hint, 0), width)
}

// fitText returns text, which is clean already, wrapped at word boundaries
// to width cells, without line breaks at the end. Text that fits and a
// width of 0 stay as they are. A character wider than the width, which no
// wrap can fit, is left out.
func fitText(c Canvas, text string, width int) string {
	if width <= 0 || c.Cells(text) <= width {
		return text
	}

	wrapped := clip(c, c.lk().laid(c.lk().ruler.Wrap(text, width, layout.KeepSpaces)), width)

	return strings.TrimRight(wrapped, "\n")
}

// wrapText returns text, which is clean, wrapped at width. A width of 0
// wraps nothing. Unlike [fitText] it neither cuts a character wider than
// the width nor drops line breaks at the end: it lays out the text of an
// [Area], which goes to the screen and not into a view, and the screen
// counts the rows of a wide character and keeps the empty lines a caller
// ends the text with.
func wrapText(c Canvas, text string, width int) string {
	if width <= 0 {
		return text
	}

	return c.lk().laid(c.lk().ruler.Wrap(text, width, layout.KeepSpaces))
}

// withHint returns text with the faint hint behind its first line, the
// line and the hint wrapped together at width. text is laid out and hint
// is clean. Without text the hint stands alone, without the gap.
func withHint(c Canvas, text, hint string, width int) string {
	if hint == "" {
		return text
	}

	if text == "" {
		return fitText(c, c.Sprint(ToneFaint, hint), width)
	}

	first, rest, more := strings.Cut(hintBehind(c, text, hint), "\n")
	first = fitText(c, first, width)

	if more {
		return first + "\n" + rest
	}

	return first
}

// hintBehind returns text with the faint hint behind its first line, the
// title of an entry, and its other lines below. text is laid out and hint
// is clean and on one line.
func hintBehind(c Canvas, text, hint string) string {
	first, rest, more := strings.Cut(text, "\n")
	first += hintGap + c.Sprint(ToneFaint, hint)

	if more {
		return first + "\n" + rest
	}

	return first
}

// durationValue returns d the way a value column writes a duration: 850ms,
// 3.2s below ten seconds, 42s, 1m 12s, 1h 4m, 4d 6h, and without a second
// part that is zero, as in 12h or 4d. Below a millisecond it is Go's own
// form, such as 0s or 500µs. Like the time of a finished spinner it cuts
// and does not round.
func durationValue(d time.Duration) string {
	if d < 0 {
		// The negation of the smallest duration overflows to itself; one
		// nanosecond less does not matter at that size.
		return "-" + durationValue(-max(d, -time.Duration(1<<63-1)))
	}

	pair := func(big, small int64, bigUnit, smallUnit string) string {
		if small == 0 {
			return fmt.Sprintf("%d%s", big, bigUnit)
		}

		return fmt.Sprintf("%d%s %d%s", big, bigUnit, small, smallUnit)
	}

	const day = 24 * time.Hour

	switch {
	case d < time.Millisecond:
		return d.String()
	case d < time.Second:
		return fmt.Sprintf("%dms", d.Milliseconds())
	case d < 10*time.Second:
		tenths := d / (100 * time.Millisecond)
		if tenths%10 == 0 {
			return fmt.Sprintf("%ds", tenths/10)
		}

		return fmt.Sprintf("%d.%ds", tenths/10, tenths%10)

	case d < time.Minute:
		return fmt.Sprintf("%ds", d/time.Second)
	case d < time.Hour:
		return pair(int64(d/time.Minute), int64(d%time.Minute/time.Second), "m", "s")
	case d < day:
		return pair(int64(d/time.Hour), int64(d%time.Hour/time.Minute), "h", "m")
	}

	return pair(int64(d/day), int64(d%day/time.Hour), "d", "h")
}

// tabStop is the distance between the tab stops of indented text.
const tabStop = 4

// parseIndented returns the entries of indented text: every line that is
// not blank is an entry, and a line indented deeper than the one above is
// its child. A line indented less goes back to the last entry above it
// that is indented less than itself, and is a root when there is none. A
// tab advances to the next multiple of four columns.
func parseIndented(text string) []Node {
	type entry struct {
		text     string
		children []*entry
	}

	type open struct {
		indent int
		e      *entry
	}

	var (
		roots []*entry
		stack []open
	)

	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimRight(line, " \t\r")
		if line == "" {
			continue
		}

		indent, start := 0, 0

	measure:
		for i, r := range line {
			switch r {
			case ' ':
				indent++
			case '\t':
				indent = (indent/tabStop + 1) * tabStop
			default:
				start = i

				break measure
			}
		}

		for len(stack) > 0 && stack[len(stack)-1].indent >= indent {
			stack = stack[:len(stack)-1]
		}

		e := &entry{text: line[start:]}
		if len(stack) == 0 {
			roots = append(roots, e)
		} else {
			parent := stack[len(stack)-1].e
			parent.children = append(parent.children, e)
		}

		stack = append(stack, open{indent: indent, e: e})
	}

	var convert func(entries []*entry) []Node

	convert = func(entries []*entry) []Node {
		if len(entries) == 0 {
			return nil
		}

		nodes := make([]Node, len(entries))
		for i, e := range entries {
			nodes[i] = Node{Text: e.text, Children: convert(e.children)}
		}

		return nodes
	}

	return convert(roots)
}

// finish is the last step of laying out data, which s holds as the layout
// made it: it cuts lines that are wider than width and drops the spaces at
// the end of every line and the empty lines at the end, which a [Viewer]
// never returns.
func finish(c Canvas, s string, width int) string {
	return strings.TrimRight(layout.TrimRight(clip(c, c.lk().laid(s), width)), "\n")
}

// columns lays out pairs in two columns, the shared shape of [KeyValue]
// and [Definitions].
type columns struct {
	// keyTone colors the left column.
	keyTone Tone

	// width is the width of the whole list, 0 when unknown.
	width int

	// minValue is the narrowest the right column may get. Below it each
	// value goes on the line below its key, stackIndent columns in.
	minValue, stackIndent int

	// hints shows the Hint of each pair.
	hints bool
}

// view returns pairs laid out for c.
func (col columns) view(c Canvas, pairs []Pair) string {
	if len(pairs) == 0 {
		return ""
	}

	lk := c.lk()

	keys := make([]string, len(pairs))
	keyWidth := 0

	for i, p := range pairs {
		keys[i] = lk.cleanLine(p.Key)

		if keys[i] != "" && hasContent(p.Value) {
			keyWidth = max(keyWidth, lk.ruler.Width(keys[i]))
		}
	}

	gap := c.Space(SpaceColumnGap)
	valueWidth := 0
	stacked := false

	if col.width > 0 {
		valueWidth = col.width - keyWidth - gap
		stacked = valueWidth < col.minValue
	}

	out := make([]string, 0, len(pairs))

	for i, p := range pairs {
		hint := ""
		if col.hints {
			hint = lk.cleanLine(p.Hint)
		}

		key, set := keys[i], hasContent(p.Value)

		switch {
		case key == "" && !set:
			out = append(out, withHint(c, "", hint, col.width))
		case !set:
			out = append(out, withHint(c, fitText(c, c.Sprint(col.keyTone, key), col.width), hint, col.width))
		case key == "":
			out = append(out, content(c, p.Value, hint, col.width))
		case stacked:
			inner := max(col.width-col.stackIndent, 1)
			value := content(c, p.Value, hint, inner)

			out = append(out, fitText(c, c.Sprint(col.keyTone, key), col.width), layout.Indent(value, col.stackIndent))

		default:
			value := content(c, p.Value, hint, valueWidth)
			lead := lk.ruler.Pad(c.Sprint(col.keyTone, key), keyWidth, layout.Start) + strings.Repeat(" ", gap)
			under := strings.Repeat(" ", keyWidth+gap)

			lines := strings.Split(value, "\n")
			for j, line := range lines {
				if j == 0 {
					lines[j] = lead + line
				} else if line != "" {
					lines[j] = under + line
				}
			}

			out = append(out, strings.Join(lines, "\n"))
		}
	}

	return finish(c, strings.Join(out, "\n"), col.width)
}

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
func (d Definitions) Render() {}

// String returns what Render would print. See "Printing" in the package doc.
func (d Definitions) String() string {
	return ""
}

// View returns the definition list laid out for c. It makes Definitions a [Viewer].
func (d Definitions) View(c Canvas) string {
	return ""
}

// WriteTo writes the definition list to w. See "Printing" in the package doc.
func (d Definitions) WriteTo(w io.Writer) (int64, error) {
	return 0, nil
}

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
// an entry, and a line indented deeper than the one above is its child. The
// lines with the smallest indent are the roots. Spaces and tabs both
// indent; blank lines are skipped.
//
//	pterm.NewTreeFromIndented("api\n  cmd\n    server\n  go.mod").Render()
func NewTreeFromIndented(text string) Tree {
	return Tree{}
}

// Render prints the tree on the default output. See "Printing" in the package doc.
func (t Tree) Render() {}

// String returns what Render would print. See "Printing" in the package doc.
func (t Tree) String() string {
	return ""
}

// View returns the tree laid out for c. It makes Tree a [Viewer].
func (t Tree) View(c Canvas) string {
	return ""
}

// WriteTo writes the tree to w. See "Printing" in the package doc.
func (t Tree) WriteTo(w io.Writer) (int64, error) {
	return 0, nil
}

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
// An item that does not fit wraps and continues under its text.
//
// The zero List has no items and prints nothing.
type List struct {
	nodes []Node
}

// NewList returns a bulleted list of items. [List.WithOrdered] makes it a
// numbered list.
//
//	pterm.NewList([]string{"Build the image", "Run the migrations"}).Render()
func NewList(items []string) List {
	return List{}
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
// under it. Spaces and tabs both indent; blank lines are skipped.
func NewListFromIndented(text string) List {
	return List{}
}

// WithOrdered returns a copy of the list that numbers its items instead of
// drawing bullets when on is true. Nested items are numbered per level, and
// the numbers line up on their periods. The default is false.
func (l List) WithOrdered(on bool) List {
	return l
}

// WithBullet returns a copy of the list that draws a bullet of your own on
// every level: unicode where the output draws Unicode glyphs, ascii where
// it draws ASCII. It has no effect on an ordered list. To change the
// bullets of every list, change [GlyphBullet], [GlyphBulletSecond] and
// [GlyphBulletThird] in the glyph table of the output.
func (l List) WithBullet(unicode, ascii string) List {
	return l
}

// WithTone returns a copy of the list whose bullets or numbers use tone.
// The default is [ToneFaint].
func (l List) WithTone(tone Tone) List {
	return l
}

// Render prints the list on the default output. See "Printing" in the package doc.
func (l List) Render() {}

// String returns what Render would print. See "Printing" in the package doc.
func (l List) String() string {
	return ""
}

// View returns the list laid out for c. It makes List a [Viewer].
func (l List) View(c Canvas) string {
	return ""
}

// WriteTo writes the list to w. See "Printing" in the package doc.
func (l List) WriteTo(w io.Writer) (int64, error) {
	return 0, nil
}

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
// others.
//
// The zero Checklist has no entries and prints nothing.
type Checklist struct {
	items []CheckItem
}

// NewChecklist returns a checklist of items, in order.
//
//	pterm.NewChecklist([]pterm.CheckItem{
//		{Text: "Lint", State: pterm.CheckDone},
//		{Text: "Deploy"}, // pending
//	}).Render()
func NewChecklist(items []CheckItem) Checklist {
	return Checklist{items: items}
}

// Render prints the checklist on the default output. See "Printing" in the package doc.
func (cl Checklist) Render() {}

// String returns what Render would print. See "Printing" in the package doc.
func (cl Checklist) String() string {
	return ""
}

// View returns the checklist laid out for c. It makes Checklist a [Viewer].
func (cl Checklist) View(c Canvas) string {
	return ""
}

// WriteTo writes the checklist to w. See "Printing" in the package doc.
func (cl Checklist) WriteTo(w io.Writer) (int64, error) {
	return 0, nil
}
