package pterm

import (
	"cmp"
	"fmt"
	"io"
	"reflect"
	"slices"
)

// KeyValue prints the properties of one thing as aligned rows of label and
// value, without colons. It is the default way to show a set of facts;
// prefer it to a [Box] or a two-column [Table].
//
//	Version   1.4.2  released 2 hours ago
//	Commit    3f9a2c1
//	Built     2026-05-14 09:12 UTC
//
// The labels are padded to the longest one. A value that does not fit
// wraps and continues under the value column. When the labels leave the
// values fewer than 12 columns, each value moves to the line below its
// label, two columns in.
//
// The zero KeyValue has no rows and prints nothing.
type KeyValue struct {
	pairs []Pair
}

// keyValueMinValue is the narrowest value column of a [KeyValue] before
// the values move below their labels.
const keyValueMinValue = 12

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
// of m, sorted by key. Keys are formatted like [fmt.Sprint] does, a
// [time.Duration] like 1m 12s, and values
// are content operands like [Pair].Value. A value of "" is an empty value
// and nil reads <nil>; neither makes the row a note.
func NewKeyValueFromMap[K cmp.Ordered, V any](m map[K]V) KeyValue {
	type entry struct {
		key   K
		value V
	}

	// The entries come with their values, because a key that is NaN finds
	// no value by lookup.
	entries := make([]entry, 0, len(m))
	for key, value := range m {
		entries = append(entries, entry{key, value})
	}

	slices.SortFunc(entries, func(a, b entry) int { return cmp.Compare(a.key, b.key) })

	pairs := make([]Pair, len(entries))
	for i, e := range entries {
		pairs[i] = Pair{Key: valueText(e.key), Value: dataValue(e.value)}
	}

	return KeyValue{pairs: pairs}
}

// NewKeyValueFromStruct returns a key-value list with one row for each
// exported field of v, which is a struct or a pointer to one. The label is
// the field name, or the name in the field's pterm tag. A field tagged
// `pterm:"-"` gets no row. A field that holds "" has an empty value and
// one that holds nil reads <nil>; neither makes the row a note. Any other
// v, a nil pointer included, gives a single row with an empty label.
//
//	type Release struct {
//		Version string
//		Built   time.Time `pterm:"Built at"`
//		token   string    // not exported: no row
//	}
func NewKeyValueFromStruct(v any) KeyValue {
	value := reflect.ValueOf(v)
	if value.Kind() == reflect.Pointer && !value.IsNil() {
		value = value.Elem()
	}

	if value.Kind() != reflect.Struct {
		if v == nil {
			v = fmt.Sprint(v)
		}

		return KeyValue{pairs: []Pair{{Value: v}}}
	}

	fields := structFields(value.Type())
	pairs := make([]Pair, len(fields))

	for i, f := range fields {
		pairs[i] = Pair{Key: f.name, Value: dataValue(value.Field(f.index).Interface())}
	}

	return KeyValue{pairs: pairs}
}

// dataValue returns v, a value that a constructor read from data, as the
// Value of a [Pair] that is set: "" as an empty value and nil as <nil>.
// Only a Pair that the caller writes has values that count as not set.
func dataValue(v any) any {
	switch v {
	case nil:
		return "<nil>"
	case "":
		return emptyValue{}
	}

	return v
}

// emptyValue is a value that shows nothing and still counts as set.
type emptyValue struct{}

func (emptyValue) View(Canvas) string { return "" }

// Render prints the key-value list on the default output. See "Printing" in the package doc.
func (k KeyValue) Render() {
	render(k)
}

// String returns what Render would print. See "Printing" in the package doc.
func (k KeyValue) String() string {
	return sprint(k)
}

// View returns the key-value list laid out for c. It makes KeyValue a [Viewer].
func (k KeyValue) View(c Canvas) string {
	return columns{
		keyTone:     ToneMuted,
		width:       c.Width(),
		minValue:    keyValueMinValue,
		stackIndent: c.Space(SpaceIndent),
		hints:       true,
	}.view(c, k.pairs)
}

// WriteTo writes the key-value list to w. See "Printing" in the package doc.
func (k KeyValue) WriteTo(w io.Writer) (int64, error) {
	return writeTo(k, w)
}
