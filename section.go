package pterm

import (
	"io"

	"github.com/pterm/pterm/internal/layout"
)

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
// columns to the right. One blank line stands before a section, on the
// output unless nothing was printed before it and in a container unless
// it is the first operand, and none after it, see "Blank lines" in the
// package doc.
//
// A section without content is the heading alone. It does not indent what
// the program prints after it: lines that arrive one by one under a
// heading belong into a [Flow].
//
// Rendered while a [Flow] is open, a section does not indent its content:
// there the rail is the structure and the heading a label on it.
//
// The zero Section is an empty heading without content and prints an empty
// line.
type Section struct {
	title, hint string
	level       int
	content     []any
}

// unaligned returns the section with its content unaligned. It makes
// Section an [aligner].
func (s Section) unaligned() Viewer {
	s.content, _ = unalignedAll(s.content)

	return s
}

// NewSection returns a section with the heading title above content.
//
// The operands are content operands: strings and Viewers, and any other
// value formatted like [fmt.Sprint] does. Each operand starts on a new
// line. Without content the section is a heading alone.
//
// The section reads content when it renders and does not copy it.
func NewSection(title string, content ...any) Section {
	return Section{title: title, content: content}
}

// WithHint returns a copy of the section that prints hint in the faint tone,
// two spaces behind the title.
func (s Section) WithHint(hint string) Section {
	s.hint = hint

	return s
}

// WithLevel returns a copy of the section with a heading of the given
// level. Level 1 is bold in [TonePrimary], level 2 and deeper are bold in
// the default color. The default of 0 follows the nesting: 1 at the top,
// one more for each section the section sits in, see [Canvas.Level]. Set
// the level for headings that are printed one after the other and still
// form a hierarchy, as inside a [Flow].
func (s Section) WithLevel(level int) Section {
	s.level = max(level, 0)

	return s
}

// Render prints the section on the default output. See "Printing" in the package doc.
func (s Section) Render() { render(s) }

// String returns what Render would print. See "Printing" in the package doc.
func (s Section) String() string { return sprint(s) }

// WriteTo writes the section to w. See "Printing" in the package doc.
func (s Section) WriteTo(w io.Writer) (int64, error) { return writeTo(s, w) }

// View returns the section laid out for c. It makes Section a [Viewer].
func (s Section) View(c Canvas) string {
	level := s.level
	if level <= 0 {
		level = c.Level()
	}

	style := Style{bold: true}
	if level == 1 {
		style.fg = TonePrimary
	}

	title, hint := c.lk().cleanLine(s.title), c.lk().cleanLine(s.hint)
	if title == "" && hint == "" && len(s.content) == 0 {
		return ""
	}

	head := c.SprintStyle(style, title)

	switch {
	case hint == "":
	case title == "":
		head = c.Sprint(ToneFaint, hint)
	default:
		head += hintGap + c.Sprint(ToneFaint, hint)
	}

	width := c.Width()

	// On the rail of a flow the rail is the structure, and nested sections
	// stay on it.
	indent := c.Space(SpaceIndent)
	if c.flat {
		indent = 0
	}

	inner := c.WithLevel(level + 1)
	if width > 0 {
		inner = inner.WithWidth(max(width-indent, 1))
		inner.flat = c.flat
	}

	out := fitText(c, head, width)

	if body := stacked(inner, s.content, 0, false); body != "" {
		out += "\n" + layout.Indent(body, indent)
	}

	// Content keeps a cell of room even where the indent takes it all, and
	// the clip leaves that indent as spaces at the end of a line.
	return finish(c, out, width)
}
