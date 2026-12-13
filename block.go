//nolint:revive // stub bodies leave their parameters unused; remove with the implementation
package pterm

import "io"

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
// line.
func NewCallout(content ...any) Callout {
	return Callout{content: content}
}

// NewCalloutFromError returns the error block for err: a callout in
// [ToneDanger] with the title "Error", the message of err, the hint that
// err carries, see [ErrorWithHint], and one "caused by" line for each
// error that err wraps. It is the [Viewer] form of what [Error] prints:
// use it to put an error into a container or to print it on stdout. A nil
// err gives an empty callout.
func NewCalloutFromError(err error) Callout {
	return Callout{}
}

// WithTitle returns a copy of the callout with a bold title above the
// body, led by the mark of the tone. Without a title the callout starts
// with the body and the bar alone carries the tone.
func (co Callout) WithTitle(title string) Callout {
	return co
}

// WithHint returns a copy of the callout with a hint line below the body
// that tells the reader what to do, led by an arrow.
func (co Callout) WithHint(hint string) Callout {
	return co
}

// WithTone returns a copy of the callout whose bar and mark use tone.
// [ToneInfo], [ToneSuccess], [ToneWarning] and [ToneDanger] bring their
// mark; with any other tone the title has none.
func (co Callout) WithTone(tone Tone) Callout {
	return co
}

// Render prints the callout on the default output. See "Printing" in the package doc.
func (co Callout) Render() {}

// String returns what Render would print. See "Printing" in the package doc.
func (co Callout) String() string {
	return ""
}

// View returns the callout laid out for c. It makes Callout a [Viewer].
func (co Callout) View(c Canvas) string {
	return ""
}

// WriteTo writes the callout to w. See "Printing" in the package doc.
func (co Callout) WriteTo(w io.Writer) (int64, error) {
	return 0, nil
}

// An EmptyState says that there is nothing to show, and what the reader can
// do about it. Print one instead of printing nothing.
//
//	○ No deployments yet
//	  Create the first one with acme deploy <service>
//
// The zero EmptyState has no text and prints the mark alone.
type EmptyState struct {
	text string
}

// NewEmptyState returns an empty state with the message text.
// [EmptyState.WithHint] adds what the reader can do next.
//
//	pterm.NewEmptyState("No deployments yet").
//		WithHint("Create the first one with acme deploy <service>").
//		Render()
func NewEmptyState(text string) EmptyState {
	return EmptyState{text: text}
}

// WithHint returns a copy of the empty state that prints hint in the faint
// tone under the text, usually the next step for the reader. Styled text
// in the hint keeps its style, so a command can stand out:
// "Create one with " + pterm.Code("acme deploy").
func (e EmptyState) WithHint(hint string) EmptyState {
	return e
}

// Render prints the empty state on the default output. See "Printing" in the package doc.
func (e EmptyState) Render() {}

// String returns what Render would print. See "Printing" in the package doc.
func (e EmptyState) String() string {
	return ""
}

// View returns the empty state laid out for c. It makes EmptyState a [Viewer].
func (e EmptyState) View(c Canvas) string {
	return ""
}

// WriteTo writes the empty state to w. See "Printing" in the package doc.
func (e EmptyState) WriteTo(w io.Writer) (int64, error) {
	return 0, nil
}
