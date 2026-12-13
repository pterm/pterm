//nolint:revive // stub bodies leave their parameters unused; remove with the implementation
package pterm

import (
	"cmp"
	"io"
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
//
// A pair with only Key or only Value set is plain text: the printer shows
// that one text without a second column, which serves as a note between
// rows. The zero Pair is an empty row; [KeyHints] and [Summary] skip it.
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

// KeyValue prints the properties of one thing as aligned rows of label and
// value, without colons. It is the default way to show a set of facts;
// prefer it to a [Box] or a two-column [Table].
//
//	Version   1.4.2  released 2 hours ago
//	Commit    3f9a2c1
//	Built     2026-05-14 09:12 UTC
//
// The labels are padded to the longest one. A value that does not fit
// wraps and continues under the value column.
//
// The zero KeyValue has no rows and prints nothing.
type KeyValue struct {
	pairs []Pair
}

// NewKeyValue returns a key-value list with one row for each pair, in
// order. Key is the label, Value the fact and Hint a faint note behind it.
//
//	pterm.NewKeyValue([]pterm.Pair{
//		{Key: "Version", Value: "1.4.2", Hint: "released 2 hours ago"},
//		{Key: "Status", Value: pterm.NewChip("healthy").WithTone(pterm.ToneSuccess)},
//	}).Render()
func NewKeyValue(pairs []Pair) KeyValue {
	return KeyValue{pairs: pairs}
}

// NewKeyValueFromMap returns a key-value list with one row for each entry
// of m, sorted by key. Keys are formatted like [fmt.Sprint] does, values
// are content operands like [Pair].Value.
func NewKeyValueFromMap[K cmp.Ordered, V any](m map[K]V) KeyValue {
	return KeyValue{}
}

// NewKeyValueFromStruct returns a key-value list with one row for each
// exported field of v, which is a struct or a pointer to one. The label is
// the field name, or the name in the field's pterm tag. A field tagged
// `pterm:"-"` gets no row. Any other v, a nil pointer included, gives a
// single row with an empty label.
//
//	type Release struct {
//		Version string
//		Built   time.Time `pterm:"Built at"`
//		token   string    // not exported: no row
//	}
func NewKeyValueFromStruct(v any) KeyValue {
	return KeyValue{}
}

// Render prints the key-value list on the default output. See "Printing" in the package doc.
func (k KeyValue) Render() {}

// String returns what Render would print. See "Printing" in the package doc.
func (k KeyValue) String() string {
	return ""
}

// View returns the key-value list laid out for c. It makes KeyValue a [Viewer].
func (k KeyValue) View(c Canvas) string {
	return ""
}

// WriteTo writes the key-value list to w. See "Printing" in the package doc.
func (k KeyValue) WriteTo(w io.Writer) (int64, error) {
	return 0, nil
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
	return ""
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
