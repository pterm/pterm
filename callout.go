package pterm

import (
	"io"
	"strings"

	"github.com/pterm/pterm/internal/layout"
)

// A Callout sets content apart with a colored bar down its left side: a
// note, a warning, an outcome. It has a tone, a title and a body.
//
//	┃ ▲ Heads up
//	┃ This removes 3 caches and cannot be undone.
//
// The bar and the mark in front of the title carry the tone; the title is
// bold in the default color and the body wraps at 80 columns. A callout in
// [ToneDanger] is the error block that [Error] prints, with the title in
// the tone as well.
//
// A status whose text has several lines prints this same block, with its
// first line as the title. Build a Callout when you want to choose title,
// tone and hint, or to put Viewers into the body.
//
// The zero Callout is an empty callout in [ToneInfo]: the bar alone.
type Callout struct {
	content []any

	// err is the error of a callout made with NewCalloutFromError, which
	// prints as the error block of [Error].
	err error

	title, hint string

	tone    Tone
	hasTone bool
}

// NewCallout returns a callout in [ToneInfo] with content as its body.
// Options set the title, the tone and a hint line.
//
//	pterm.NewCallout("This removes 3 caches and cannot be undone.").
//		WithTitle("Heads up").
//		WithTone(pterm.ToneWarning).
//		Render()
//
// The operands are content operands: strings and Viewers, and any other
// value formatted like [fmt.Sprint] does. Each operand starts on a new
// line. The callout reads content when it renders and does not copy it.
func NewCallout(content ...any) Callout {
	return Callout{content: content}
}

// NewCalloutFromError returns the error block for err: a callout in
// [ToneDanger] with the title "Error", the message of err, the hint that
// err carries, see [ErrorWithHint], and one "caused by" line for each
// error that err wraps. It is the [Viewer] form of what [Error] prints:
// use it to put an error into a container or to print it on stdout. A nil
// err, a nil pointer in an error included, gives an empty callout.
//
// [Callout.WithTitle] replaces the title "Error", and a hint set with
// [Callout.WithHint] wins over the hint of err.
func NewCalloutFromError(err error) Callout {
	// The Error method of a nil pointer may dereference it.
	if isNilPointer(err) {
		err = nil
	}

	return Callout{err: err}
}

// WithTitle returns a copy of the callout with a bold title above the
// body, led by the mark of the tone. Without a title the callout starts
// with the body and the bar alone carries the tone.
func (co Callout) WithTitle(title string) Callout {
	co.title = title

	return co
}

// WithHint returns a copy of the callout with a hint line below the body
// that tells the reader what to do, led by an arrow.
func (co Callout) WithHint(hint string) Callout {
	co.hint = hint

	return co
}

// WithTone returns a copy of the callout whose bar and mark use tone.
// [ToneInfo], [ToneSuccess], [ToneWarning] and [ToneDanger] bring their
// mark; with any other tone the title has none.
func (co Callout) WithTone(tone Tone) Callout {
	co.tone, co.hasTone = tone, true

	return co
}

// Render prints the callout on the default output. See "Printing" in the package doc.
func (co Callout) Render() { render(co) }

// String returns what Render would print. See "Printing" in the package doc.
func (co Callout) String() string { return sprint(co) }

// WriteTo writes the callout to w. See "Printing" in the package doc.
func (co Callout) WriteTo(w io.Writer) (int64, error) { return writeTo(co, w) }

// View returns the callout laid out for c. It makes Callout a [Viewer].
func (co Callout) View(c Canvas) string {
	if co.err != nil {
		return finish(c, co.errorBlock(c), c.Width())
	}

	tone := ToneInfo
	if co.hasTone {
		tone = co.tone
	}

	lk := c.lk()
	bar := c.Sprint(tone, c.line(lineBar)) + " "
	width := proseWidth(c)

	// prefix puts the bar in front of lines that are laid out already.
	prefix := func(s string) string {
		return lk.laid(lk.ruler.WrapPrefix(s, 0, layout.KeepSpaces, bar, bar))
	}

	var out []string

	if title := lk.cleanLine(co.title); title != "" {
		style := Style{bold: true}
		if tone == ToneDanger {
			style.fg = tone
		}

		head := c.SprintStyle(style, title)
		if mark := calloutMark(tone); mark != 0 {
			head = c.SprintStyle(Style{fg: tone, bold: true}, c.Glyph(mark)) + " " + head
		}

		out = append(out, lk.laid(lk.ruler.WrapPrefix(head, width, layout.KeepSpaces, bar, bar)))
	}

	inner := c.WithWidth(0)
	if width > 0 {
		inner = c.WithWidth(max(width-c.Cells(bar), 1))
	}

	if body := stacked(inner, co.content, 0, false); body != "" {
		out = append(out, prefix(body))
	}

	if hint := strings.TrimRight(c.clean(co.hint), "\n"); hint != "" {
		arrow := c.Glyph(GlyphArrow)
		under := strings.Repeat(" ", c.Cells(arrow)+1)
		hint = lk.laid(lk.ruler.WrapPrefix(hint, max(width-c.Cells(bar), 0), layout.KeepSpaces,
			c.Sprint(ToneCode, arrow)+" ", under))
		out = append(out, prefix(hint))
	}

	if len(out) == 0 {
		return finish(c, bar, c.Width())
	}

	// A bar clipped to a narrow canvas keeps the space behind it, which
	// finish drops.
	return finish(c, strings.Join(out, "\n"), c.Width())
}

// errorBlock returns the error block of the callout's error, as [Error]
// prints it: its title, message, hint and causes.
func (co Callout) errorBlock(c Canvas) string {
	s := Status{kind: statusError, title: co.title, hint: co.hint}
	if co.hasTone {
		s = s.WithTone(co.tone)
	}

	return s.errorBlock(c, c.clean(co.err.Error()), []any{co.err})
}

// calloutMark returns the mark that a callout in tone leads its title with,
// or 0 for a tone without one.
func calloutMark(tone Tone) Glyph {
	switch tone {
	case ToneInfo:
		return GlyphInfo
	case ToneSuccess:
		return GlyphSuccess
	case ToneWarning:
		return GlyphWarning
	case ToneDanger:
		return GlyphError
	}

	return 0
}
