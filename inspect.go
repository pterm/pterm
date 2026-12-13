//nolint:revive // stub bodies leave their parameters unused; remove with the implementation
package pterm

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
