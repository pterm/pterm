package pterm

import (
	"fmt"
	"io"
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

// render prints v on the default output, followed by a newline. It is the
// Render of every static printer.
func render(v Viewer) {
	Default().Println(v)
}

// sprint returns v laid out for the default output: what [render] prints,
// without the newline. It is the String of every static printer.
func sprint(v Viewer) string {
	return v.View(Default().Canvas())
}

// writeTo writes v and a newline to w. It is the WriteTo of every static
// printer. An [Output] prints v like its Println does. Any other writer
// gets v on the plain canvas: no escape sequences, Unicode glyphs and an
// unknown width, whatever the terminal and the environment say.
func writeTo(v Viewer, w io.Writer) (int64, error) {
	if o, ok := w.(*Output); ok {
		t := o.target(streamOut)
		if t.set.quiet {
			return 0, nil
		}

		a := []any{v}
		text := v.View(t.operandCanvas(a)) + "\n"

		var n int

		err := t.railed(pieceOf(a), false, text, func(text string) (err error) {
			n, err = io.WriteString(t.sw, text)

			return err
		})
		t.shared.fail(err)

		if err == nil {
			n = len(text)
		}

		return int64(n), err
	}

	n, err := io.WriteString(w, v.View(Canvas{})+"\n")

	return int64(n), err
}

// print formats the operands a with format and prints the result as normal
// output. Operands that are Viewers are rendered for the output first.
func (o *Output) print(format func(operands []any) string, a []any) {
	t := o.target(streamOut)
	if t.set.quiet {
		return
	}

	c := t.operandCanvas(a)

	t.writeAs(pieceOf(a), reduce(format(operands(c, a)), c.lk().level))
}

// operandCanvas returns the canvas that the operands a are rendered on. A
// section that is printed alone stands on the rail of an open flow, which
// is its structure; everything else is a block behind the rail.
func (t *target) operandCanvas(a []any) Canvas {
	c := t.canvas()

	if len(a) == 1 {
		if _, ok := a[0].(Section); ok {
			c.flat = t.onRail()
		}
	}

	return c
}

// pieceOf returns what printing the operands a adds to the output: a
// heading for a section without content, a section for one with content,
// a header for a header alone, a block for any other [Viewer], and text
// for the rest.
func pieceOf(a []any) piece {
	if len(a) == 1 {
		if s, ok := a[0].(Section); ok {
			if len(s.content) == 0 {
				return pieceHeading
			}

			return pieceSection
		}

		if p := valuePiece(a[0]); p == pieceHeader {
			return p
		}
	}

	for _, v := range a {
		if _, ok := v.(Viewer); ok {
			return pieceBlock
		}
	}

	return pieceText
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
// as a spinner, as a text that says so. A nil pointer stays as it is, so
// fmt prints it as <nil>.
func operand(c Canvas, v any) any {
	if viewer, ok := viewerOf(v); ok {
		return viewer.View(c)
	}

	if name, ok := notContent(v); ok {
		return "%!v(" + name + " is not a Viewer)"
	}

	return v
}

// notContent reports whether v is a value of this package that acts on an
// output over time, such as a live printer or a prompt, and returns the
// name of its type. Formatting one with fmt would print its fields; fmt
// prints a nil pointer as <nil>, which is no such value.
func notContent(v any) (name string, ok bool) {
	if v == nil || isNilPointer(v) {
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

// ownWidth returns the width a printer with a WithWidth option of its own
// lays out for on c. Its own width holds where the canvas has none, and
// never makes the printer wider than a canvas that has one. Without an own
// width it is the width of the canvas, and 0 means that nothing is fitted.
func ownWidth(c Canvas, own int) int {
	width := c.Width()

	if own <= 0 {
		return width
	}

	if width > 0 {
		return min(own, width)
	}

	return own
}

// clip returns s with every line that is wider than width cells cut there,
// without a mark. It is the last resort of a printer whose frame alone can
// be wider than a very narrow canvas: the promise of a [Viewer] that no
// line is wider than its canvas comes before a whole frame. A width of 0
// cuts nothing.
func clip(c Canvas, s string, width int) string {
	if width <= 0 || c.Cells(s) <= width {
		return s
	}

	return c.lk().ruler.Slice(s, 0, width)
}
