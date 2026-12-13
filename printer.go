package pterm

import (
	"fmt"
	"reflect"
	"strings"

	"atomicgo.dev/color"
)

// How a printer is built
//
// A static printer is one file with three things in it: an opaque config
// type with With options on value receivers, a View method, and the three
// verbs below it, each one line:
//
//	func (t Table) Render()                            { render(t) }
//	func (t Table) String() string                     { return sprint(t) }
//	func (t Table) WriteTo(w io.Writer) (int64, error) { return writeTo(t, w) }
//
// View is the printer. It gets everything that depends on the output from
// its [Canvas] and from nowhere else: the width, tones through c.Sprint and
// c.SprintStyle, marks through c.Glyph, rules and bars through c.line,
// distances through c.Space, the width of text through c.Cells and
// c.Truncate. It never asks for the color level, the glyph set or the mode,
// never holds a color or a glyph literal and never prints. Text that the
// caller passed in goes through c.clean once, where View takes it, see
// [look.clean]; text that View made itself does not.
//
// A view that keeps those rules passes the contract tests in
// contract_test.go once the printer is added to the list there, and the
// snapshot helper in snapshot_test.go renders it in every variant of the
// standard matrix.
//
// The functions in this file are the only way from a view to an output, so
// resolving the output, the canvas, the newline and the write error exist
// once. A printer that leads with a mark (a status line, a live line) is no
// Viewer: it hands mark and text to the screen separately, see [Status].

// print formats the operands a with format and prints the result as normal
// output. Operands that are Viewers are rendered for the output first.
func (o *Output) print(format func(operands []any) string, a []any) {
	t := o.target(streamOut)
	if t.set.quiet {
		return
	}

	c := t.canvas()

	t.write(reduce(format(operands(c, a)), c.lk().level))
}

// operands returns a with every [Viewer] replaced by its rendering for c,
// so that the fmt functions format the rest as they always do.
func operands(c Canvas, a []any) []any {
	out := make([]any, len(a))

	for i, v := range a {
		out[i] = operand(c, v)
	}

	return out
}

// operand returns v as the fmt functions should see it: a [Viewer] as its
// rendering for c, and a value of this package that cannot be content, such
// as a spinner, as a text that says so.
func operand(c Canvas, v any) any {
	if viewer, ok := v.(Viewer); ok {
		return viewer.View(c)
	}

	if name, ok := notContent(v); ok {
		return "%!v(" + name + " is not a Viewer)"
	}

	return v
}

// notContent reports whether v is a value of this package that acts on an
// output over time, such as a live printer or a prompt, and returns the
// name of its type. Formatting one with fmt would print its fields.
func notContent(v any) (name string, ok bool) {
	if v == nil {
		return "", false
	}

	switch v.(type) {
	case error, fmt.Stringer:
		return "", false
	}

	t := reflect.TypeOf(v)
	named := t

	if t.Kind() == reflect.Pointer {
		named = t.Elem()
	}

	if named.Kind() != reflect.Struct || named.PkgPath() != reflect.TypeFor[Output]().PkgPath() {
		return "", false
	}

	// The records are data with exported fields, which fmt prints well.
	for field := range named.Fields() {
		if field.IsExported() {
			return "", false
		}
	}

	return "pterm." + strings.TrimPrefix(named.Name(), "*"), true
}

// liveStream returns the stream that live printers and prompts draw on.
func (o *Output) liveStream() stream {
	if set, _ := o.state(); set.liveOnStderr {
		return streamErr
	}

	return streamOut
}

// link returns text as a hyperlink to url for this output, in the look of a
// link: the info tone, underlined. Where nobody can click, the URL follows
// the text in parentheses.
func (o *Output) link(text, url string) string {
	t := o.target(streamOut)

	if !t.live || t.look.level == color.LevelNone {
		plain := color.Strip(text)
		if plain == "" || plain == url {
			return url
		}

		return text + " (" + url + ")"
	}

	if text == "" {
		text = url
	}

	styled := t.look.apply(Style{fg: ToneInfo, underline: true}, text)

	return color.Hyperlink(t.look.level, styled, url)
}
