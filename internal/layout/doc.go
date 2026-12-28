// Package layout measures and arranges terminal text. It is the one place
// where PTerm computes display widths, wraps, cuts, pads, aligns and joins
// lines; printers build their output with it and never count bytes or runes.
//
// # Model
//
// Text is a sequence of lines separated by '\n'. Each line is a sequence of
// grapheme clusters and escape sequences. A grapheme cluster is as wide as
// [github.com/clipperhouse/displaywidth] reports; escape sequences and C0
// controls take no columns. A cluster that starts with a prepended mark of no
// width, such as U+0600 ARABIC NUMBER SIGN, is as wide as the characters the
// mark belongs to. Use [Ruler.Sanitize] on untrusted input first, so tabs,
// carriage returns and cursor movement cannot break the layout.
//
// The scanner recognizes these escape sequences, following ECMA-48:
//
//   - CSI: ESC '[' parameter bytes, intermediate bytes, one final byte.
//   - OSC, DCS, SOS, PM and APC strings: ESC followed by ']', 'P', 'X', '^'
//     or '_', ended by BEL or by ST (ESC '\').
//   - Other escapes: ESC, intermediate bytes, one final byte (ESC 7, ESC ( B).
//
// A sequence never spans a line: a string sequence without a terminator ends
// at the end of its line, and a CSI broken by an invalid byte ends before that
// byte. Malformed input therefore degrades the same way in every function.
// Functions that rewrite lines drop such incomplete sequences, as they would
// take the text written after them. Each byte that is not valid UTF-8 counts
// as a cluster one column wide.
//
// # Indic scripts
//
// A conjunct such as क्षि is one grapheme cluster and counts as one column,
// the width of its first character. Terminals that place text cluster by
// cluster agree. Most others give each consonant of the conjunct a cell of
// its own, so the text is wider there than this package says, and no terminal
// reports which kind it is. Expect layouts with Indic text to be off by a few
// columns on those terminals.
//
// The same rule joins text across a seam: a line that ends in a virama takes
// a consonant that a caller writes right after it into its last cluster.
// [Ruler.JoinHorizontal] keeps the two apart. The lines themselves carry no
// guard for it, unlike for other unfinished clusters, because words end in a
// virama in ordinary Malayalam and Telugu text.
//
// # Styles
//
// The package has no notion of colors. It reads SGR sequences (CSI ... m) and
// OSC 8 hyperlinks only to keep them balanced: every line that a function in
// this package produces closes the styles and hyperlinks it opens, and
// re-opens the ones a previous line left active. Lines can then be cut,
// reordered and placed side by side without colors bleeding into each other.
//
// What a line re-opens is the state, not the history: one sequence for each
// attribute and color that is still set, with the parameters the input used.
// A color that a later one replaced and an attribute that was turned off
// again are not written, so long styled texts do not grow.
//
// Text without escape sequences comes back without any. Where a function
// puts two clusters next to each other that would join into one, such as two
// lone regional indicators, it writes a reset between them, but only into
// text that came with escape sequences. Plain text keeps its clusters as they
// are, at the price of such a join at a seam.
//
// # Width limits
//
// A width below 1 means the width is unknown. [Ruler.Wrap], [Ruler.Truncate]
// and [Ruler.Pad] then return their input unchanged, and [Ruler.Rows] counts
// one row per line, so static output is never cut.
package layout
