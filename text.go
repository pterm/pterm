//nolint:revive // stub bodies leave their parameters unused; remove with the implementation
package pterm

import (
	"fmt"
	"io"
)

// A Status prints status lines in the style of the fmt package: a mark in
// the status color, the text, and an optional faint hint behind it.
//
//	pterm.Info.WithHint("pid 4821").Println("Listening on :8080")
//	pterm.Success.Println("Deployed api to production")
//	pterm.Warning.Printf("Certificate expires in %d days", 6)
//
// The ready-made statuses are [Info], [Success], [Warning], [Error], [Fatal]
// and [Debug]. [NewStatus] makes one of your own.
//
// The operands are the text and nothing else, exactly as with fmt. The
// hint is not an operand: it is set with [Status.WithHint] on the value
// that prints, so every Print function keeps the meaning it has in fmt.
//
// Every call prints one complete status and ends the line, as the log
// package does: Print and Printf add the newline that the text lacks. Text
// wider than the output wraps and lines up under the text, not under the
// mark. Text of more than one line is printed as a [Callout] in the color
// of the status, with the first line as its title. That is for text that
// happens to be long; for a note you plan, with a title, a body and a
// hint, build the Callout.
//
// [Error] and [Fatal] always print the error block: a bar, the title, the
// message, a hint line and the chain of wrapped errors.
//
// Inside an open [Flow] the mark of a status sits on the flow's rail.
//
// A status prints on the default output. To print on another output or on
// a writer, derive a status for it:
//
//	pterm.Success.WithOutput(out).Println("Saved")
//	pterm.Success.WithOutput(pterm.New(w)).Println("Saved")
//
// The zero Status prints plain lines without a mark.
type Status struct {
	out  *Output
	kind statusKind

	// glyph is the mark of a status made with NewStatus, and mark the forms
	// that WithMark put in its place.
	glyph   Glyph
	mark    glyphForms
	hasMark bool

	tone    Tone
	hasTone bool

	hint, title string
}

// The ready-made statuses. Treat them as constants: assigning to one changes
// the output of every package in the program. To restyle them, set a theme
// with [Output.WithTheme] or replace a mark in the [Glyphs] table. For a
// variant, derive a value:
//
//	var cached = pterm.Success.WithHint("cached")
//
// [Info], [Success] and [Debug] write to stdout. [Warning], [Error] and
// [Fatal] write to stderr.
var (
	// Info prints a neutral note in one line, with the mark ●.
	Info = Status{kind: statusInfo}

	// Success reports in one line that something worked, with the mark ✓.
	Success = Status{kind: statusSuccess}

	// Warning reports in one line something that needs attention, with
	// the mark ▲. The program goes on.
	Warning = Status{kind: statusWarning}

	// Error reports a failure as an error block: a bar, the title
	// "Error", the message under it, then a hint and the causes. It is a
	// block of several lines even for one short text.
	//
	//	┃ ✗ Error
	//	┃ open acme.toml: no such file or directory
	//	┃ → Run acme doctor to see where acme looks for it
	//
	// Pass the error itself as an operand: the block then lists the errors
	// it wraps, one "caused by" line each, and shows the hint the error
	// carries, see [ErrorWithHint]. [Status.WithHint] sets the hint where
	// the error is printed instead.
	//
	//	pterm.Error.WithHint("Run acme doctor to see where acme looks for it").Println(err)
	//
	// For a failure in one line, such as one failed item among many, use
	// a status of your own: pterm.NewStatus(pterm.GlyphError).
	Error = Status{kind: statusError}

	// Fatal prints like [Error], with the title "Fatal", and then ends the
	// program with exit code 1 through the exit function of the output,
	// see [Output.WithExit]. Sprint and Sprintf only format; they do not
	// exit.
	//
	// To end with another exit code, or under the title "Error", print
	// with [Error] and call [os.Exit] yourself.
	Fatal = Status{kind: statusFatal}

	// Debug prints a diagnostic line in quieter colors, with the mark ○,
	// but only on an output with debug switched on, see
	// [Output.WithDebug]. By default it prints nothing. Put key=value
	// details into the hint.
	Debug = Status{kind: statusDebug}
)

// NewStatus returns a status that leads with the given mark and prints one
// line to stdout. The mark sets the look: [GlyphSuccess], [GlyphError],
// [GlyphWarning] and [GlyphInfo] are drawn in their tone with the text in
// the default color; [GlyphPending], [GlyphSkipped], [GlyphDebug] and any
// other mark are drawn faint with quieter text.
//
//	skipped := pterm.NewStatus(pterm.GlyphSkipped).WithHint("skipped")
//	skipped.Println("Smoke tests")
//
//	failed := pterm.NewStatus(pterm.GlyphError) // an error in one line
//	failed.Println("Integration tests")
//
// For a mark that is not in the glyph table, see [Status.WithMark].
func NewStatus(mark Glyph) Status {
	return Status{kind: statusCustom, glyph: mark}
}

// WithHint returns a copy of the status that prints hint in the faint tone,
// two spaces behind the text. In the error block the hint is the line that
// tells the reader what to do, led by an arrow; there it wins over a hint
// the error carries.
func (s Status) WithHint(hint string) Status {
	s.hint = hint

	return s
}

// WithTitle returns a copy of the status with the title of its block form.
// The title shows only when the status prints as a block: always for
// [Error] and [Fatal], whose default titles are "Error" and "Fatal", and
// for the others when the text has more than one line, where the default
// is the first line.
func (s Status) WithTitle(title string) Status {
	s.title = title

	return s
}

// WithTone returns a copy of the status whose mark uses tone.
func (s Status) WithTone(tone Tone) Status {
	s.tone, s.hasTone = tone, true

	return s
}

// WithMark returns a copy of the status that leads with a mark that is not
// in the [Glyphs] table: unicode where the output draws Unicode glyphs,
// ascii where it draws ASCII. A mark should be one terminal cell wide, so
// that status lines stay aligned; avoid emoji, which are two. To change
// the mark of a ready-made status everywhere, change the table of the
// output instead, see [Glyphs.WithGlyph].
//
//	starred := pterm.NewStatus(pterm.GlyphInfo).WithMark("★", "*")
func (s Status) WithMark(unicode, ascii string) Status {
	s.mark, s.hasMark = glyphForms{unicode: unicode, ascii: ascii}, true

	return s
}

// WithOutput returns a copy of the status that prints on o instead of the
// default output. A nil o is the default output.
func (s Status) WithOutput(o *Output) Status {
	s.out = o
	return s
}

// Print formats its operands like [fmt.Print] and prints them as one
// status. It adds the newline when the text does not end in one. An
// operand that is a [Viewer], such as a chip, is rendered.
func (s Status) Print(a ...any) {
	s.print(func(operands []any) string { return fmt.Sprint(operands...) }, a)
}

// Println formats its operands like [fmt.Println] and prints them as one
// status. An operand that is a [Viewer], such as a chip, is rendered.
func (s Status) Println(a ...any) {
	s.print(func(operands []any) string { return fmt.Sprintln(operands...) }, a)
}

// Printf formats like [fmt.Printf] and prints the result as one status. It
// adds the newline when the text does not end in one.
func (s Status) Printf(format string, a ...any) {
	s.print(func(operands []any) string { return fmt.Sprintf(format, operands...) }, a)
}

// Sprint formats its operands like [fmt.Sprint] and returns them as a
// status, without a trailing newline. Its use is to put a status into a
// container as a content operand:
//
//	pterm.NewBox(pterm.Success.Sprint("5 of 5 replicas healthy")).Render()
//
// Do not print the string on another output. To print a status there, use
// WithOutput(out).Println: only then it is laid out for that output, goes
// to its stderr writer where it belongs, and joins the rail of a flow.
// The string is laid out for the output of the status, by default the
// default output.
func (s Status) Sprint(a ...any) string {
	return s.sprint(func(operands []any) string { return fmt.Sprint(operands...) }, a)
}

// Sprintf formats like [fmt.Sprintf] and returns the result as a status,
// without a trailing newline. See [Status.Sprint].
func (s Status) Sprintf(format string, a ...any) string {
	return s.sprint(func(operands []any) string { return fmt.Sprintf(format, operands...) }, a)
}

// A Paragraph is running text that wraps at word boundaries to fit the
// width. Styled text inside it keeps its style across line breaks.
//
// The zero Paragraph is empty and prints an empty line.
type Paragraph struct {
	text string
}

// NewParagraph returns a paragraph of text that wraps at 80 columns, or at
// the width of the output when that is narrower. Line breaks in text are
// kept, and a blank line starts a new paragraph.
//
//	pterm.NewParagraph(longDescription).Render()
func NewParagraph(text string) Paragraph {
	return Paragraph{text: text}
}

// WithWidth returns a copy of the paragraph that fits into columns terminal
// columns instead of the reading width of 80. It never gets wider than the
// width it is given. With an unknown output width and no WithWidth,
// nothing wraps.
func (p Paragraph) WithWidth(columns int) Paragraph {
	return p
}

// Render prints the paragraph on the default output. See "Printing" in the package doc.
func (p Paragraph) Render() {}

// String returns what Render would print. See "Printing" in the package doc.
func (p Paragraph) String() string {
	return ""
}

// View returns the paragraph laid out for c. It makes Paragraph a [Viewer].
func (p Paragraph) View(c Canvas) string {
	return ""
}

// WriteTo writes the paragraph to w. See "Printing" in the package doc.
func (p Paragraph) WriteTo(w io.Writer) (int64, error) {
	return 0, nil
}

// A Badge is a short label on a filled background, the loudest thing on a
// line. Use at most one per line, and a [Chip] for tags that repeat.
//
// A badge is one line high and a [Viewer], so it sits inside other text
// as an operand of [Println]:
//
//	pterm.Println(pterm.NewBadge("BETA").WithTone(pterm.ToneWarning), "Live reload")
//
// The zero Badge has no label and prints an empty line.
type Badge struct {
	label string
}

// NewBadge returns a badge with the text label, in upper case, on a
// [TonePrimary] background. Without colors a badge is bold upper-case text.
func NewBadge(label string) Badge {
	return Badge{label: label}
}

// WithTone returns a copy of the badge with the background color tone.
func (b Badge) WithTone(tone Tone) Badge {
	return b
}

// Render prints the badge on the default output. See "Printing" in the package doc.
func (b Badge) Render() {}

// String returns what Render would print. See "Printing" in the package doc.
func (b Badge) String() string {
	return ""
}

// View returns the badge laid out for c. It makes Badge a [Viewer].
func (b Badge) View(c Canvas) string {
	return ""
}

// WriteTo writes the badge to w. See "Printing" in the package doc.
func (b Badge) WriteTo(w io.Writer) (int64, error) {
	return 0, nil
}

// A Chip is a quiet inline tag in brackets, such as [stable]. Unlike a
// [Badge] it may repeat on a line. It is one line high and a [Viewer], so
// it sits inside other text and in the cells of a [KeyValue] list:
//
//	pterm.Println("api", pterm.NewChip("go"), pterm.NewChip("grpc"))
//
// The zero Chip has no label and prints empty brackets.
type Chip struct {
	label string
}

// NewChip returns a chip with the text label in [ToneMuted], between faint
// brackets.
func NewChip(label string) Chip {
	return Chip{label: label}
}

// WithTone returns a copy of the chip in the color tone.
func (ch Chip) WithTone(tone Tone) Chip {
	return ch
}

// Render prints the chip on the default output. See "Printing" in the package doc.
func (ch Chip) Render() {}

// String returns what Render would print. See "Printing" in the package doc.
func (ch Chip) String() string {
	return ""
}

// View returns the chip laid out for c. It makes Chip a [Viewer].
func (ch Chip) View(c Canvas) string {
	return ""
}

// WriteTo writes the chip to w. See "Printing" in the package doc.
func (ch Chip) WriteTo(w io.Writer) (int64, error) {
	return 0, nil
}

// KeyHints is the line that tells the user which keys a waiting program
// answers to:
//
//	↑↓ move · enter select · q quit · every 5s
//
// Prompts print their own key hints. This printer is for programs that
// read keys themselves and for the footer of an [Area].
//
// The zero KeyHints has no hints and prints nothing.
type KeyHints struct {
	hints []Pair
}

// NewKeyHints returns key hints for hints. In each [Pair], Key is the key
// to press and Value says what it does. A pair with only one of the two
// set is a plain note, such as "every 5s". The Hint field is not shown.
//
//	pterm.NewKeyHints([]pterm.Pair{
//		{Key: "up down", Value: "move"},
//		{Key: "enter", Value: "select"},
//		{Value: "every 5s"},
//	}).Render()
//
// Key takes the key names of a [KeyMap], separated by spaces, and draws
// them as a person reads them: "up down" as ↑↓, and as the words where
// the output draws ASCII glyphs. Any other text shows as it is.
func NewKeyHints(hints []Pair) KeyHints {
	return KeyHints{hints: hints}
}

// Render prints the key hints on the default output. See "Printing" in the package doc.
func (k KeyHints) Render() {}

// String returns what Render would print. See "Printing" in the package doc.
func (k KeyHints) String() string {
	return ""
}

// View returns the key hints laid out for c. It makes KeyHints a [Viewer].
func (k KeyHints) View(c Canvas) string {
	return ""
}

// WriteTo writes the key hints to w. See "Printing" in the package doc.
func (k KeyHints) WriteTo(w io.Writer) (int64, error) {
	return 0, nil
}

// A Summary is the closing line of a run, a footer with the counts: a few
// figures, each with what it counts, joined by separators.
//
//	3 removed · 1 skipped · 12.4 MB freed
//
// The zero Summary has no facts and prints nothing.
type Summary struct {
	facts []Pair
}

// NewSummary returns a summary of facts, in order. In each [Pair], Value is
// the figure, printed bold in [ToneAccent], and Key says what it counts. A
// pair with only one of the two set is plain text. The Hint field is not
// shown.
//
//	pterm.NewSummary([]pterm.Pair{
//		{Value: 3, Key: "removed"},
//		{Value: "12.4 MB", Key: "freed"},
//	}).Render()
func NewSummary(facts []Pair) Summary {
	return Summary{facts: facts}
}

// WithTone returns a copy of the summary whose figures use tone.
func (s Summary) WithTone(tone Tone) Summary {
	return s
}

// Render prints the summary on the default output. See "Printing" in the package doc.
func (s Summary) Render() {}

// String returns what Render would print. See "Printing" in the package doc.
func (s Summary) String() string {
	return ""
}

// View returns the summary laid out for c. It makes Summary a [Viewer].
func (s Summary) View(c Canvas) string {
	return ""
}

// WriteTo writes the summary to w. See "Printing" in the package doc.
func (s Summary) WriteTo(w io.Writer) (int64, error) {
	return 0, nil
}
