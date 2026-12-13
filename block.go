//nolint:revive // stub bodies leave their parameters unused; remove with the implementation
package pterm

import "io"

// A Header is the banner at the top of a program's output: an optional
// badge with the program name, the title in bold, a description and a rule
// across the width.
//
//	 ACME   deploy  Roll out a service to a cluster
//	────────────────────────────────────────────────
//
// A header prints one blank line after its rule. It is meant for the top
// of the output, not for the inside of a [Flow].
//
// The zero Header has no title and prints the rule alone.
type Header struct {
	title string
}

// NewHeader returns a header with the given title. Options add the badge
// in front of it and the description behind it.
//
//	pterm.NewHeader("deploy").WithBadge("ACME").WithDescription("Roll out a service").Render()
func NewHeader(title string) Header {
	return Header{title: title}
}

// WithBadge returns a copy of the header with a badge in front of the
// title, usually the name of the program.
func (h Header) WithBadge(label string) Header {
	return h
}

// WithDescription returns a copy of the header that says in one sentence
// what the program or command does, in [ToneMuted] behind the title. A
// description that does not fit on the line moves to lines of its own
// below the title.
func (h Header) WithDescription(description string) Header {
	return h
}

// WithTone returns a copy of the header whose badge and title use tone. The
// default is [TonePrimary].
func (h Header) WithTone(tone Tone) Header {
	return h
}

// Render prints the header on the default output. See "Printing" in the package doc.
func (h Header) Render() {}

// String returns what Render would print. See "Printing" in the package doc.
func (h Header) String() string {
	return ""
}

// View returns the header laid out for c. It makes Header a [Viewer].
func (h Header) View(c Canvas) string {
	return ""
}

// WriteTo writes the header to w. See "Printing" in the package doc.
func (h Header) WriteTo(w io.Writer) (int64, error) {
	return 0, nil
}

// A Section is a heading, the title of a part of the output, with its
// content under it, two columns in:
//
//	Runtime  where this run happens
//	  Go         1.27.4
//	  Platform   linux/amd64
//
// The section is a container: it takes what belongs under the heading and
// indents it by the theme's [SpaceIndent].
//
//	pterm.NewSection("Runtime",
//		pterm.NewKeyValue(facts),
//	).WithHint("where this run happens").Render()
//
// A section inside a section is a second-level heading and steps two more
// columns to the right. A section prints one blank line before its heading,
// unless it is the first thing on the output, and none after it.
//
// A section without content is the heading alone. It does not indent what
// the program prints after it: lines that arrive one by one under a
// heading belong into a [Flow].
//
// Rendered while a [Flow] is open, a section does not indent its content:
// there the rail is the structure and the heading a label on it.
//
// The zero Section is an empty heading without content.
type Section struct {
	title string
}

// NewSection returns a section with the heading title above content.
//
// The operands are content operands: strings and Viewers, and any other
// value formatted like [fmt.Sprint] does. Each operand starts on a new
// line. Without content the section is a heading alone.
func NewSection(title string, content ...any) Section {
	return Section{title: title}
}

// WithHint returns a copy of the section that prints hint in the faint tone,
// two spaces behind the title.
func (s Section) WithHint(hint string) Section {
	return s
}

// WithLevel returns a copy of the section with a heading of the given
// level. Level 1 is bold in [TonePrimary], level 2 and deeper are bold in
// the default color. The default of 0 follows the nesting: 1 at the top,
// one more for each section the section sits in, see [Canvas.Level]. Set
// the level for headings that are printed one after the other and still
// form a hierarchy, as inside a [Flow].
func (s Section) WithLevel(level int) Section {
	return s
}

// Render prints the section on the default output. See "Printing" in the package doc.
func (s Section) Render() {}

// String returns what Render would print. See "Printing" in the package doc.
func (s Section) String() string {
	return ""
}

// View returns the section laid out for c. It makes Section a [Viewer].
func (s Section) View(c Canvas) string {
	return ""
}

// WriteTo writes the section to w. See "Printing" in the package doc.
func (s Section) WriteTo(w io.Writer) (int64, error) {
	return 0, nil
}

// A Rule is a horizontal line across the width, optionally with a bold
// title set into it.
//
//	── Results ───────────────────────────
//
// The zero Rule is a plain rule, the same as [NewRule] returns.
type Rule struct {
	title string
}

// NewRule returns a rule in [ToneBorder] that spans the width: a divider.
// [Rule.WithTitle] sets a title into it.
//
//	pterm.NewRule().WithTitle("Results").Render()
func NewRule() Rule {
	return Rule{}
}

// WithTitle returns a copy of the rule with title set into the line near
// its left end.
func (r Rule) WithTitle(title string) Rule {
	r.title = title

	return r
}

// WithTone returns a copy of the rule drawn in the color tone.
func (r Rule) WithTone(tone Tone) Rule {
	return r
}

// WithWidth returns a copy of the rule that is columns terminal columns
// wide at most. The default of 0 spans the width it is given, or 80
// columns when that is unknown.
func (r Rule) WithWidth(columns int) Rule {
	return r
}

// Render prints the rule on the default output. See "Printing" in the package doc.
func (r Rule) Render() {}

// String returns what Render would print. See "Printing" in the package doc.
func (r Rule) String() string {
	return ""
}

// View returns the rule laid out for c. It makes Rule a [Viewer].
func (r Rule) View(c Canvas) string {
	return ""
}

// WriteTo writes the rule to w. See "Printing" in the package doc.
func (r Rule) WriteTo(w io.Writer) (int64, error) {
	return 0, nil
}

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
