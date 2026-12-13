//nolint:revive // stub bodies leave their parameters unused; remove with the implementation
package pterm

import "reflect"

// Inspect prints v on the default output with the printer that fits its
// type. It is meant for looking at data while you develop, like a
// prettier [fmt.Println]:
//
//   - a struct prints as a [KeyValue] list,
//   - a slice of structs as a [Table],
//   - a map as a [KeyValue] list sorted by key,
//   - an error as an error block, see [NewCalloutFromError],
//   - nested data as a [Tree],
//   - anything else like [fmt.Println] prints it.
//
// Field names follow the pterm struct tag described at
// [NewTableFromStructs].
func Inspect(v any) {}

// Inspect prints v on the output with the printer that fits its type, see
// the package function [Inspect].
func (o *Output) Inspect(v any) {}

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
