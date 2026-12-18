package pterm

import (
	"strings"

	"github.com/pterm/pterm/internal/layout"
	"github.com/pterm/pterm/internal/screen"
)

// A statusKind says which of the ready-made statuses a [Status] is. The
// zero value is the status without a mark.
type statusKind uint8

const (
	statusPlain statusKind = iota
	statusInfo
	statusSuccess
	statusWarning
	statusError
	statusFatal
	statusDebug

	// statusCustom is a status made with [NewStatus]: its mark decides the
	// look.
	statusCustom
)

// readingWidth is the widest that prose gets: the body of a callout and of
// an error block wraps there even when the output is wider.
const readingWidth = 80

// hintGap stands between a text and the faint hint behind it. It is one
// space less than the gap between columns, which is what tells label, value
// and hint apart without color.
const hintGap = "  "

// glyphOf returns the mark of the status as a name of the glyph table.
func (s Status) glyphOf() Glyph {
	switch s.kind {
	case statusInfo:
		return GlyphInfo
	case statusSuccess:
		return GlyphSuccess
	case statusWarning:
		return GlyphWarning
	case statusError, statusFatal:
		return GlyphError
	case statusDebug:
		return GlyphDebug
	case statusCustom:
		return s.glyph
	}

	return 0
}

// toneOf returns the tone of the mark and reports whether the text of the
// status is quieter than body text.
func (s Status) toneOf() (tone Tone, muted bool) {
	switch s.glyphOf() {
	case GlyphInfo:
		tone = ToneInfo
	case GlyphSuccess:
		tone = ToneSuccess
	case GlyphWarning:
		tone = ToneWarning
	case GlyphError:
		tone = ToneDanger
	default:
		tone, muted = ToneFaint, s.kind != statusPlain
	}

	if s.hasTone {
		tone = s.tone
	}

	return tone, muted
}

// stream returns the writer of the output that the status prints on.
func (s Status) stream() stream {
	switch s.kind {
	case statusWarning, statusError, statusFatal:
		return streamErr
	}

	return streamOut
}

// block reports whether the status always prints as an error block.
func (s Status) block() bool {
	return s.kind == statusError || s.kind == statusFatal
}

// markOn returns the mark of the status as c draws it, without a style.
func (s Status) markOn(c Canvas) string {
	if s.hasMark {
		return formOf(c, s.mark.unicode, s.mark.ascii)
	}

	return c.Glyph(s.glyphOf())
}

// print formats the operands and prints them as one status on its output.
func (s Status) print(format func(operands []any) string, a []any) {
	t := s.out.target(s.stream())

	if s.kind == statusDebug && !t.set.debug {
		return
	}

	// A quiet output keeps what needs attention, which is what the stderr
	// writer gets.
	if t.set.quiet && s.stream() == streamOut {
		return
	}

	if s.kind == statusFatal {
		// What runs in the open flows ends first, as failed, so that the
		// error stands below it.
		openRails.endLive(nil)
	}

	c := t.canvas()

	t.entry(s.compose(t.markCanvas(c), format(operands(c, a)), a))

	if s.kind == statusFatal {
		// The open flows end with their failure lines, so that the program
		// does not end in the middle of a rail.
		openRails.endAll(railFailed)
		t.exit(1)
	}
}

// sprint formats the operands and returns them as a status laid out for the
// output of the status.
func (s Status) sprint(format func(operands []any) string, a []any) string {
	t := s.out.target(s.stream())

	c := t.canvas()
	content := s.compose(c, format(operands(c, a)), a)

	// The same shape the screen gives an entry outside of a flow: the mark
	// in front of the first line, the other lines under the text.
	rest := strings.Repeat(" ", c.Cells(content.Mark))

	return content.Mark + strings.ReplaceAll(content.Text, "\n", "\n"+rest)
}

// compose lays text out as this status for c. a holds the operands that
// text was formatted from; the errors among them give the error block its
// causes and its hint.
//
// The result keeps mark and text apart, so that the screen can put the mark
// on the rail of a flow. A block has no mark of that kind: it stands behind
// the rail as a whole.
func (s Status) compose(c Canvas, text string, a []any) screen.Content {
	text = c.clean(strings.TrimSuffix(text, "\n"))

	if s.block() {
		return screen.Text(s.errorBlock(c, text, a))
	}

	// A callout needs a mark that its bar takes the tone of. Without one
	// the lines print as they are, wrapped like a single line.
	if strings.Contains(text, "\n") && s.markOn(c) != "" {
		return screen.Text(s.callout(c, text))
	}

	return s.line(c, text)
}

// line lays out the one-line form: mark, text, hint.
func (s Status) line(c Canvas, text string) screen.Content {
	tone, muted := s.toneOf()

	hint := ""
	if s.hint != "" {
		hint = c.lk().cleanLine(s.hint)
	}

	return markLine(c, s.markOn(c), tone, muted, text, hint)
}

// markLine lays out the shape that every finished thing collapses to: a
// bold mark in tone, one space, the text, two spaces and the faint hint.
// text and hint are clean already. With muted the text is quieter than body
// text.
//
// Mark and text stay apart in the result. Whoever prints it hands both to
// the screen, which puts the mark on the rail of an open flow and the lines
// that follow the first under the text.
func markLine(c Canvas, mark string, tone Tone, muted bool, text, hint string) screen.Content {
	if mark != "" {
		mark = c.SprintStyle(Style{fg: tone, bold: true}, mark) + " "
	}

	if muted {
		text = c.Sprint(ToneMuted, text)
	}

	// The hint follows the whole text, not its first line as behind the
	// title of a list or tree entry: a status is one message.
	if hint != "" {
		text += hintGap + c.Sprint(ToneFaint, hint)
	}

	// The hint wraps with its text and never moves to a line of its own.
	// On the rail of a flow the mark takes the place of the rail, and the
	// text has the whole width.
	if width := c.Width(); width > 0 {
		if !c.rail {
			width -= c.Cells(mark)
		}

		text = c.lk().ruler.Wrap(text, max(width, 1), layout.KeepSpaces)
	}

	return screen.Content{Mark: mark, Text: text}
}

// proseWidth returns the width that a block of prose takes on c, its bar
// included: the width of the canvas, but no more than the reading width.
// It is 0 if the width is unknown, and then nothing wraps.
func proseWidth(c Canvas) int {
	width := c.Width()
	if width <= 0 {
		return 0
	}

	return min(width, readingWidth)
}

// callout lays out the block form of a status whose text has several lines:
// a bar in the tone of the status, the first line as the title, the rest as
// the body.
func (s Status) callout(c Canvas, text string) string {
	tone, muted := s.toneOf()

	title, body := s.title, text
	if title == "" {
		title, body, _ = strings.Cut(text, "\n")
	} else {
		title = c.lk().cleanLine(title)
	}

	mark := s.markOn(c)

	bar := c.Sprint(tone, c.line(lineBar)) + " "
	width := proseWidth(c)
	ruler := c.lk().ruler

	head := c.SprintStyle(Style{fg: tone, bold: true}, mark) + " " + c.SprintStyle(Style{bold: true}, title)
	if s.hint != "" {
		head += hintGap + c.Sprint(ToneFaint, c.lk().cleanLine(s.hint))
	}

	if muted {
		body = c.Sprint(ToneMuted, body)
	}

	// Spaces at the end of the caller's text do not end a line.
	return layout.TrimRight(ruler.WrapPrefix(head, width, layout.KeepSpaces, bar, bar) + "\n" +
		ruler.WrapPrefix(body, width, layout.KeepSpaces, bar, bar))
}

// errorBlock lays out the block of [Error] and [Fatal]: title, message,
// hint and causes behind a bar, in that order.
func (s Status) errorBlock(c Canvas, text string, a []any) string {
	tone, _ := s.toneOf()
	lk := c.lk()

	title := s.title
	if title == "" {
		title = "Error"

		if s.kind == statusFatal {
			title = "Fatal"
		}
	}

	hint := s.hint

	var causes []string

	for _, v := range a {
		// The methods of a nil pointer may dereference it.
		err, ok := v.(error)
		if !ok || err == nil || isNilPointer(err) {
			continue
		}

		if hint == "" {
			hint = hintOf(err)
		}

		chain := chainOf(err)
		if len(chain) > 0 {
			// The message ends in the text of what it wraps, which the
			// causes show line by line.
			text = strings.TrimSuffix(text, ": "+lk.clean(chain[0].full))
		}

		for _, cause := range chain {
			causes = append(causes, lk.cleanLine(cause.head))
		}
	}

	bar := c.Sprint(tone, c.line(lineBar)) + " "
	width := proseWidth(c)

	wrap := func(body, first, rest string) string {
		return lk.ruler.WrapPrefix(body, width, layout.KeepSpaces, bar+first, bar+rest)
	}

	head := c.SprintStyle(Style{fg: tone, bold: true}, c.Glyph(GlyphError)+" "+lk.cleanLine(title))
	out := []string{wrap(head, "", "")}

	if text != "" {
		out = append(out, wrap(text, "", ""))
	}

	if hint != "" {
		first, rest := hintLead(c)
		out = append(out, wrap(lk.clean(hint), first, rest))
	}

	for _, cause := range causes {
		out = append(out, wrap(c.Sprint(ToneFaint, "caused by: "+cause), "", "  "))
	}

	// Spaces at the end of the caller's text do not end a line.
	return layout.TrimRight(strings.Join(out, "\n"))
}

// hintLead returns what leads the hint of an error block and of a callout:
// the arrow in the code tone for its first line, and the indent under the
// arrow for the others.
func hintLead(c Canvas) (first, rest string) {
	arrow := c.Glyph(GlyphArrow)

	return c.Sprint(ToneCode, arrow) + " ", strings.Repeat(" ", c.Cells(arrow)+1)
}

// A cause is one error that another error wraps.
type cause struct {
	// full is the whole text of the error.
	full string

	// head is the text without that of the errors it wraps itself, which
	// follow as causes of their own.
	head string
}

// maxCauses bounds the errors that one error block reads from a chain,
// and so its causes, so that a chain that wraps itself ends.
const maxCauses = 32

// chainOf returns the errors that err wraps, outermost first. A wrapper
// that adds no text of its own, such as [ErrorWithHint], is not a cause.
func chainOf(err error) []cause {
	var out []cause

	visits := 0

	var walk func(err error)

	walk = func(err error) {
		for _, inner := range unwrap(err) {
			if inner == nil || visits >= maxCauses {
				continue
			}

			visits++

			if inner.Error() != err.Error() {
				out = append(out, cause{full: inner.Error(), head: headOf(inner)})
			}

			walk(inner)
		}
	}

	walk(err)

	return out
}

// headOf returns the text of err without the text of the error it wraps,
// when that is how the text ends.
func headOf(err error) string {
	text := err.Error()

	inner := err

	for range maxCauses {
		wrapped := unwrap(inner)
		if len(wrapped) != 1 || wrapped[0] == nil {
			return text
		}

		inner = wrapped[0]

		// A wrapper without text of its own stands for what it wraps.
		if inner.Error() == text {
			continue
		}

		return strings.TrimSuffix(text, ": "+inner.Error())
	}

	return text
}

// unwrap returns the errors that err wraps directly: one for an error with
// Unwrap() error, several for one with Unwrap() []error.
func unwrap(err error) []error {
	switch e := err.(type) { //nolint:errorlint // the switch asks for the methods of err itself, not of its chain
	case interface{ Unwrap() error }:
		return []error{e.Unwrap()}
	case interface{ Unwrap() []error }:
		return e.Unwrap()
	}

	return nil
}
