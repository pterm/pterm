package pterm

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Inspect prints v on the default output with the printer that fits its
// type. It is meant for looking at data while you develop, like a
// prettier [fmt.Println]:
//
//   - a struct prints as a [KeyValue] list,
//   - a slice of structs as a [Table],
//   - a map as a [KeyValue] list sorted by key,
//   - an error as an error block, see [NewCalloutFromError],
//   - nested data as a [Tree],
//   - a [Viewer] as itself,
//   - anything else like [fmt.Println] prints it.
//
// Field names follow the pterm struct tag described at
// [NewTableFromStructs]; unexported fields show only where a value prints
// like fmt does. A pointer shows what it points to.
//
// Inspect takes any value. It follows at most 32 levels, shows the first
// 100 entries of a slice or a map and says how many it left out, sorts map
// keys, and prints <cycle> where data refers back to itself.
func Inspect(v any) {
	Default().Inspect(v)
}

// Inspect prints v on the output with the printer that fits its type, see
// the package function [Inspect].
func (o *Output) Inspect(v any) {
	o.Println(inspection{v: v})
}

// The bounds of [Inspect].
const (
	// inspectDepth is the deepest level Inspect follows.
	inspectDepth = 32

	// inspectItems is the number of entries Inspect shows of one slice,
	// array or map.
	inspectItems = 100

	// inspectBudget is the number of values Inspect shows in all, so that
	// data that is both wide and deep stays readable.
	inspectBudget = 2000
)

// inspection is the [Viewer] that [Inspect] prints.
type inspection struct {
	v any
}

// View returns the value of the inspection laid out for c with the printer
// that fits its type.
func (in inspection) View(c Canvas) (out string) {
	// Error, String and View methods of the caller run in here. A panic in
	// one of them shows as fmt shows such a panic.
	defer func() {
		if r := recover(); r != nil {
			out = fitText(c, c.lk().cleanLine(fmt.Sprintf("%%!v(PANIC=Inspect: %v)", r)), c.Width())
		}
	}()

	return finish(c, in.view(c), c.Width())
}

// view returns the value of the inspection laid out for c, before the last
// step of a view.
func (in inspection) view(c Canvas) string {
	if viewer, ok := viewerOf(in.v); ok {
		return viewer.View(c)
	}

	if err, ok := in.v.(error); ok && !isNil(reflect.ValueOf(err)) {
		return Error.compose(c, fmt.Sprint(err), []any{err}).Text
	}

	i := inspector{c: c, seen: map[visit]bool{}, scalars: map[scalarKey]bool{}, budget: inspectBudget}

	return i.top(reflect.ValueOf(in.v))
}

// A visit is a pointer, map or slice that an inspector is inside of.
type visit struct {
	ptr uintptr
	typ reflect.Type
	len int
}

// inspector lays out one value for [Inspect].
type inspector struct {
	c Canvas

	// seen holds the pointers, maps and slices on the way from the
	// inspected value to the one at hand.
	seen map[visit]bool

	// scalars holds what scalar answered for a slice at a depth. Slices
	// that share their elements would otherwise be walked once for every
	// path to them, which grows exponentially with the depth.
	scalars map[scalarKey]bool

	// budget is the number of values that may still be shown.
	budget int
}

// A scalarKey is a slice and the depth at which scalar looked at it.
type scalarKey struct {
	visit
	depth int
}

// enter reports whether v, a pointer, map or slice, is new on the way
// down, and marks it. leave unmarks it.
func (i *inspector) enter(v reflect.Value) bool {
	key, ok := visitOf(v)
	if !ok {
		return true
	}

	if i.seen[key] {
		return false
	}

	i.seen[key] = true

	return true
}

func (i *inspector) leave(v reflect.Value) {
	if key, ok := visitOf(v); ok {
		delete(i.seen, key)
	}
}

// visitOf returns what marks v as visited, for the kinds that can refer
// back to themselves.
func visitOf(v reflect.Value) (visit, bool) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Map:
		if v.IsNil() {
			return visit{}, false
		}

		return visit{ptr: v.Pointer(), typ: v.Type()}, true

	case reflect.Slice:
		if v.Len() == 0 {
			return visit{}, false
		}

		return visit{ptr: v.Pointer(), typ: v.Type(), len: v.Len()}, true
	}

	return visit{}, false
}

// top lays out the inspected value v.
func (i *inspector) top(v reflect.Value) string {
	v, state, release := i.follow(v)
	defer release()

	if state != "" {
		return state
	}

	switch {
	case i.scalar(v, 0):
		// A value that prints like fmt is text, which wraps at the width of
		// the canvas: it is data, not prose with a reading width.
		return fitText(i.c, i.c.clean(i.text(v, 0)), i.c.Width())
	case v.Kind() == reflect.Struct && i.flat(v):
		return i.keyValue(v).View(i.c)
	case v.Kind() == reflect.Map && i.flat(v):
		return i.keyValue(v).View(i.c)
	case (v.Kind() == reflect.Slice || v.Kind() == reflect.Array) && i.records(v):
		return i.table(v).View(i.c)
	}

	root := i.node(typeName(v.Type()), v, 0)

	return Tree{roots: []Node{{Text: root.label, Children: root.children}}}.View(i.c)
}

// follow follows pointers and interfaces from v to the value they hold. It
// returns that value, or the text that stands for it: "<nil>" for nil and
// "<cycle>" for a pointer that leads back to a value above it. Each
// pointer it follows stays marked as visited until release is called.
func (i *inspector) follow(v reflect.Value) (_ reflect.Value, state string, release func()) {
	var entered []reflect.Value

	release = func() {
		for _, p := range entered {
			i.leave(p)
		}
	}

	for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return v, "<nil>", release
		}

		if v.Kind() == reflect.Pointer {
			if !i.enter(v) {
				return v, "<cycle>", release
			}

			entered = append(entered, v)
		}

		v = v.Elem()
	}

	if !v.IsValid() {
		return v, "<nil>", release
	}

	return v, "", release
}

// typeName returns the name of t as a root of a tree: its own name, or
// how Go writes an unnamed type.
func typeName(t reflect.Type) string {
	if t.Name() != "" {
		return t.Name()
	}

	return t.String()
}

// isNil reports whether v is nil or a nil pointer, map, slice, channel,
// function or interface.
func isNil(v reflect.Value) bool {
	if !v.IsValid() {
		return true
	}

	switch v.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Chan, reflect.Func, reflect.Interface, reflect.UnsafePointer:
		return v.IsNil()
	}

	return false
}

var (
	stringerType = reflect.TypeFor[fmt.Stringer]()
	errorType    = reflect.TypeFor[error]()
	viewerType   = reflect.TypeFor[Viewer]()
	durationType = reflect.TypeFor[time.Duration]()
)

// formats reports whether v formats itself: an error, a [fmt.Stringer] or
// a [Viewer] that fmt and Inspect can reach.
func formats(v reflect.Value) bool {
	if !v.IsValid() || !v.CanInterface() {
		return false
	}

	t := v.Type()

	return t.Implements(errorType) || t.Implements(stringerType) || t.Implements(viewerType)
}

// scalar reports whether v prints as one line of text in a cell or a
// value column: what formats itself, numbers, strings and their kin, and
// slices and structs made only of such values. depth is the level of v.
func (i *inspector) scalar(v reflect.Value, depth int) bool {
	if depth > inspectDepth || isNil(v) || formats(v) || v.Type() == durationType {
		return true
	}

	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		return i.scalar(v.Elem(), depth+1)
	case reflect.Map:
		return v.Len() == 0
	case reflect.Slice, reflect.Array:
		return i.scalarList(v, depth)

	case reflect.Struct:
		return len(structFields(v.Type())) == 0
	}

	return true
}

// scalarList is [inspector.scalar] for the slice or array v.
func (i *inspector) scalarList(v reflect.Value, depth int) bool {
	key, cached := visitOf(v)
	if cached {
		if scalar, ok := i.scalars[scalarKey{key, depth}]; ok {
			return scalar
		}
	}

	if !i.enter(v) {
		return true
	}
	defer i.leave(v)

	scalar := true

	for k := range min(v.Len(), inspectItems) {
		if !i.scalar(v.Index(k), depth+1) {
			scalar = false

			break
		}
	}

	if cached {
		i.scalars[scalarKey{key, depth}] = scalar
	}

	return scalar
}

// flat reports whether every field of the struct v, or every value of the
// map v, is scalar.
func (i *inspector) flat(v reflect.Value) bool {
	if v.Kind() == reflect.Struct {
		for _, f := range structFields(v.Type()) {
			if !i.scalar(v.Field(f.index), 1) {
				return false
			}
		}

		return true
	}

	for it := v.MapRange(); it.Next(); {
		if !i.scalar(it.Value(), 1) {
			return false
		}
	}

	return true
}

// records reports whether the slice or array v holds structs, or pointers
// to them, whose fields are all scalar: rows of a table.
func (i *inspector) records(v reflect.Value) bool {
	t := v.Type().Elem()
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	if t.Kind() != reflect.Struct || len(structFields(t)) == 0 || t.Implements(stringerType) || t.Implements(errorType) {
		return false
	}

	for k := range min(v.Len(), inspectItems) {
		row, state, release := i.follow(v.Index(k))
		flat := state != "" || i.flat(row)

		release()

		if !flat {
			return false
		}
	}

	return true
}

// keyValue returns the struct or map v as a key-value list.
func (i *inspector) keyValue(v reflect.Value) KeyValue {
	var pairs []Pair

	if v.Kind() == reflect.Struct {
		for _, f := range structFields(v.Type()) {
			pairs = append(pairs, Pair{Key: f.name, Value: dataValue(i.value(v.Field(f.index)))})
		}

		return KeyValue{pairs: pairs}
	}

	entries, more := i.mapEntries(v)
	for _, e := range entries {
		pairs = append(pairs, Pair{Key: i.text(e.key, 1), Value: dataValue(i.value(e.value))})
	}

	if more > 0 {
		pairs = append(pairs, Pair{Value: i.moreText(more)})
	}

	return KeyValue{pairs: pairs}
}

// value returns the scalar v as the value of a key-value row: a [Viewer]
// as itself, anything else as its text.
func (i *inspector) value(v reflect.Value) any {
	if v.Kind() == reflect.Interface && !v.IsNil() {
		v = v.Elem()
	}

	if v.IsValid() && v.CanInterface() && v.Type().Implements(viewerType) && !isNil(v) {
		return v.Interface()
	}

	return i.text(v, 1)
}

// table returns the slice or array of structs v as a table.
func (i *inspector) table(v reflect.Value) Table {
	t := v.Type().Elem()
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	fields := structFields(t)
	header := make([]string, len(fields))

	for k, f := range fields {
		header[k] = f.name
	}

	rows := [][]string{header}

	for k := range min(v.Len(), inspectItems) {
		row := make([]string, len(fields))

		value, state, release := i.follow(v.Index(k))
		if state == "" {
			for j, f := range fields {
				row[j] = i.text(value.Field(f.index), 1)
			}
		} else {
			row[0] = state
		}

		release()

		rows = append(rows, row)
	}

	if more := v.Len() - inspectItems; more > 0 {
		rows = append(rows, []string{i.moreText(more)})
	}

	// A table of Inspect is a look at data, not a report: a column of text
	// that reads like numbers stays at the left like any other.
	table := Table{rows: rows, header: true}
	for j := range fields {
		table = table.WithColumnAlign(j, AlignLeft)
	}

	return table
}

// An entry is one entry of an inspected tree: a label, and either a value
// or the entries below it.
type entry struct {
	label, value string
	leaf         bool
	children     []Node
}

// node returns v as an entry of a tree, labeled label, depth levels deep.
func (i *inspector) node(label string, v reflect.Value, depth int) entry {
	i.budget--

	v, state, release := i.follow(v)
	defer release()

	switch {
	case state != "":
		return entry{label: label, value: state, leaf: true}
	case i.budget < 0 || depth >= inspectDepth:
		return entry{label: label, value: i.c.Glyph(GlyphEllipsis), leaf: true}
	case i.scalar(v, depth):
		return entry{label: label, value: i.text(v, depth), leaf: true}
	case !i.enter(v):
		return entry{label: label, value: "<cycle>", leaf: true}
	}

	defer i.leave(v)

	var (
		labels []string
		values []reflect.Value
		more   int
	)

	switch v.Kind() {
	case reflect.Struct:
		for _, f := range structFields(v.Type()) {
			labels, values = append(labels, f.name), append(values, v.Field(f.index))
		}

	case reflect.Map:
		var entries []mapEntry

		entries, more = i.mapEntries(v)
		for _, e := range entries {
			labels, values = append(labels, i.text(e.key, depth+1)), append(values, e.value)
		}

	default:
		for k := range min(v.Len(), inspectItems) {
			labels, values = append(labels, strconv.Itoa(k)), append(values, v.Index(k))
		}

		more = v.Len() - inspectItems
	}

	entries := make([]entry, len(labels))
	for k := range labels {
		entries[k] = i.node(labels[k], values[k], depth+1)
	}

	children := i.nodes(entries)
	if more > 0 {
		children = append(children, Node{Text: i.moreText(more)})
	}

	return entry{label: label, children: children}
}

// nodes returns entries as the nodes of a tree. The values of the leaves
// line up, like the value column of a key-value list.
func (i *inspector) nodes(entries []entry) []Node {
	width := 0

	// A label is one line, so that the values behind it line up.
	for k, e := range entries {
		entries[k].label = i.c.lk().cleanLine(e.label)

		if e.leaf {
			width = max(width, i.c.Cells(entries[k].label))
		}
	}

	gap := i.c.Space(SpaceColumnGap)
	nodes := make([]Node, len(entries))

	for k, e := range entries {
		if !e.leaf {
			nodes[k] = Node{Text: e.label, Children: e.children}

			continue
		}

		pad := width - i.c.Cells(e.label) + gap
		nodes[k] = Node{Text: e.label + strings.Repeat(" ", pad) + e.value}
	}

	return nodes
}

// moreText says how many entries were left out.
func (i *inspector) moreText(n int) string {
	return i.c.Glyph(GlyphEllipsis) + " " + thousands(n) + " more"
}

// thousands returns n with a comma between groups of three digits.
func thousands(n int) string {
	s := strconv.Itoa(n)

	for k := len(s) - 3; k > 0; k -= 3 {
		s = s[:k] + "," + s[k:]
	}

	return s
}

// A mapEntry is a key of a map and its value. A map hands out its entries
// with their values, because a key that is NaN finds no value by lookup.
type mapEntry struct {
	key, value reflect.Value
}

// mapEntries returns the first entries of the map v, sorted by key, and
// the number of entries left out.
func (i *inspector) mapEntries(v reflect.Value) (entries []mapEntry, more int) {
	entries = make([]mapEntry, 0, v.Len())
	for it := v.MapRange(); it.Next(); {
		entries = append(entries, mapEntry{it.Key(), it.Value()})
	}

	slices.SortFunc(entries, func(a, b mapEntry) int { return i.compareKeys(a.key, b.key) })

	if len(entries) > inspectItems {
		return entries[:inspectItems], len(entries) - inspectItems
	}

	return entries, 0
}

// compareKeys orders two map keys: numbers by value, strings and
// everything else by their text.
func (i *inspector) compareKeys(a, b reflect.Value) int {
	if a.Kind() == reflect.Interface {
		a = a.Elem()
	}

	if b.Kind() == reflect.Interface {
		b = b.Elem()
	}

	if a.IsValid() && b.IsValid() && a.Kind() == b.Kind() {
		switch {
		case a.CanInt():
			return cmp.Compare(a.Int(), b.Int())
		case a.CanUint():
			return cmp.Compare(a.Uint(), b.Uint())
		case a.CanFloat():
			return cmp.Compare(a.Float(), b.Float())
		case a.Kind() == reflect.String:
			return cmp.Compare(a.String(), b.String())
		}
	}

	// Sorting must not use up what the output may show.
	sort := inspector{c: i.c, seen: map[visit]bool{}, scalars: map[scalarKey]bool{}, budget: inspectBudget}

	return cmp.Compare(sort.text(a, 1), sort.text(b, 1))
}

// text returns v as one text, the way [fmt.Sprint] formats it, depth
// levels deep. Unlike fmt it stops at the bounds of [Inspect] and at data
// that refers back to itself, sorts map keys of every kind and writes a
// duration like 1m 12s.
func (i *inspector) text(v reflect.Value, depth int) string {
	var b strings.Builder

	i.write(&b, v, depth)

	return b.String()
}

// write writes v to b like [inspector.text].
func (i *inspector) write(b *strings.Builder, v reflect.Value, depth int) {
	i.budget--

	switch {
	case !v.IsValid():
		b.WriteString("<nil>")

		return

	case v.Type() == durationType:
		b.WriteString(durationValue(time.Duration(v.Int())))

		return

	case formats(v):
		if isNil(v) {
			b.WriteString("<nil>")

			return
		}

		// fmt calls the method of the caller and turns a panic in it into
		// text.
		fmt.Fprint(b, v.Interface())

		return

	case depth > inspectDepth || i.budget < 0:
		b.WriteString(i.c.Glyph(GlyphEllipsis))

		return
	}

	switch v.Kind() {
	case reflect.Interface:
		i.write(b, v.Elem(), depth)
	case reflect.Pointer:
		i.writePointer(b, v, depth)
	case reflect.Struct:
		b.WriteByte('{')

		for k := range v.NumField() {
			if k > 0 {
				b.WriteByte(' ')
			}

			i.write(b, v.Field(k), depth+1)
		}

		b.WriteByte('}')

	case reflect.Map:
		i.writeMap(b, v, depth)
	case reflect.Slice, reflect.Array:
		i.writeList(b, v, depth)
	case reflect.Chan, reflect.Func, reflect.UnsafePointer:
		if v.IsNil() {
			b.WriteString("<nil>")

			return
		}

		b.WriteString("0x" + strconv.FormatUint(uint64(v.Pointer()), 16))

	default:
		// What is left are numbers, booleans and strings, which fmt
		// formats from the reflect.Value without calling a method.
		fmt.Fprint(b, v)
	}
}

// writePointer writes the pointer v: what it points to near the top, as
// fmt does for a pointer to a struct, and its address further down.
func (i *inspector) writePointer(b *strings.Builder, v reflect.Value, depth int) {
	if v.IsNil() {
		b.WriteString("<nil>")

		return
	}

	if depth > 1 || !i.enter(v) {
		b.WriteString("0x" + strconv.FormatUint(uint64(v.Pointer()), 16))

		return
	}
	defer i.leave(v)

	switch v.Elem().Kind() {
	case reflect.Struct, reflect.Map, reflect.Slice, reflect.Array:
		b.WriteByte('&')
	}

	i.write(b, v.Elem(), depth+1)
}

// writeMap writes the map v as fmt does, with sorted keys.
func (i *inspector) writeMap(b *strings.Builder, v reflect.Value, depth int) {
	if !i.enter(v) {
		b.WriteString("<cycle>")

		return
	}
	defer i.leave(v)

	b.WriteString("map[")

	entries, more := i.mapEntries(v)
	for k, e := range entries {
		if k > 0 {
			b.WriteByte(' ')
		}

		i.write(b, e.key, depth+1)
		b.WriteByte(':')
		i.write(b, e.value, depth+1)
	}

	if more > 0 {
		b.WriteString(" " + i.moreText(more))
	}

	b.WriteByte(']')
}

// writeList writes the slice or array v as fmt does.
func (i *inspector) writeList(b *strings.Builder, v reflect.Value, depth int) {
	if !i.enter(v) {
		b.WriteString("<cycle>")

		return
	}
	defer i.leave(v)

	b.WriteByte('[')

	for k := range min(v.Len(), inspectItems) {
		if k > 0 {
			b.WriteByte(' ')
		}

		i.write(b, v.Index(k), depth+1)
	}

	if more := v.Len() - inspectItems; more > 0 {
		b.WriteString(" " + i.moreText(more))
	}

	b.WriteByte(']')
}

// A structField is a field of a struct type that data printers show.
type structField struct {
	index int
	name  string
}

// structFields returns the fields of the struct type t that get a row or a
// column: the exported ones, named by their pterm tag where it has a name,
// without those tagged "-".
func structFields(t reflect.Type) []structField {
	var out []structField

	for i := range t.NumField() {
		field := t.Field(i)
		if !field.IsExported() {
			continue
		}

		name := field.Name

		if tag, ok := field.Tag.Lookup("pterm"); ok {
			if tag == "-" {
				continue
			}

			if tag != "" {
				name = tag
			}
		}

		out = append(out, structField{index: i, name: name})
	}

	return out
}
