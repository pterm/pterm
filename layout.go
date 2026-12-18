package pterm

import (
	"fmt"
	"reflect"

	"github.com/pterm/pterm/internal/layout"
)

// An Alignment is a horizontal position: left, center or right.
//
// The zero Alignment is [AlignLeft].
type Alignment int

// The alignments.
const (
	// AlignLeft places content at the left edge. It is the zero value.
	AlignLeft Alignment = iota

	// AlignCenter places content in the middle of the width.
	AlignCenter

	// AlignRight places content at the right edge.
	AlignRight
)

// String returns the name of the constant in lower case, such as "center",
// and a text like Alignment(42) for a value that is none of them.
func (a Alignment) String() string {
	switch a {
	case AlignLeft:
		return "left"
	case AlignCenter:
		return "center"
	case AlignRight:
		return "right"
	}

	return fmt.Sprintf("Alignment(%d)", int(a))
}

// A Border is the line style of a frame.
//
// The zero Border is [BorderNone].
type Border int

// The border styles. Where the output draws ASCII glyphs, every style
// except [BorderNone] is drawn with +, - and |.
const (
	// BorderNone draws no frame. It is the zero value.
	BorderNone Border = iota

	// BorderRounded draws thin lines with round corners. It is the default
	// of a [Box].
	BorderRounded

	// BorderSquare draws thin lines with square corners.
	BorderSquare

	// BorderHeavy draws thick lines.
	BorderHeavy

	// BorderDouble draws double lines.
	BorderDouble
)

// String returns the name of the constant in lower case, such as "rounded",
// and a text like Border(42) for a value that is none of them.
func (b Border) String() string {
	switch b {
	case BorderNone:
		return "none"
	case BorderRounded:
		return "rounded"
	case BorderSquare:
		return "square"
	case BorderHeavy:
		return "heavy"
	case BorderDouble:
		return "double"
	}

	return fmt.Sprintf("Border(%d)", int(b))
}

// block returns the content operand v laid out for c: the lines it takes in
// a container, none of them wider than c.Width().
//
// A [Viewer] renders itself for c, and a line it makes too wide is cut with
// an ellipsis, so the frame around it stays whole. Any other value is
// formatted like [valueText], cleaned as caller text, and wrapped at word
// boundaries where it is too wide. A value of this package that cannot be
// content, such as a spinner, shows as a text that says so, and a nil
// pointer as <nil>.
func block(c Canvas, v any) string {
	width := c.Width()

	if viewer, ok := viewerOf(v); ok {
		return clip(c, c.Truncate(viewer.View(c), width), width)
	}

	text, ok := notContent(v)
	if ok {
		text = "%!v(" + text + " is not a Viewer)"
	} else {
		text = c.clean(valueText(v))
	}

	if width > 0 && c.Cells(text) > width {
		text = c.lk().laid(c.lk().ruler.Wrap(text, width, layout.KeepSpaces))
	}

	return clip(c, text, width)
}

// viewerOf returns v as a [Viewer]. A nil pointer is none: a View method
// with a value receiver panics on it, so it is formatted as fmt formats it,
// as <nil>. Every path that renders a content operand asks here.
func viewerOf(v any) (Viewer, bool) {
	if isNilPointer(v) {
		return nil, false
	}

	viewer, ok := v.(Viewer)

	return viewer, ok
}

// isNilPointer reports whether v is a nil pointer, on which a method with a
// value receiver would panic.
func isNilPointer(v any) bool {
	rv := reflect.ValueOf(v)

	return rv.Kind() == reflect.Pointer && rv.IsNil()
}

// blankAfter reports whether the automatic rule of "Blank lines" in the
// package documentation puts a blank line between the operands prev and
// next of a container, see [blankBetween].
func blankAfter(prev, next any) bool {
	return blankBetween(valuePiece(prev), valuePiece(next))
}

// blankBetween reports whether the automatic rule of "Blank lines" in the
// package documentation puts a blank line between a piece of kind prev and
// one of kind next: in front of a section and behind a header. Containers
// and the top level of an output share the rule; an open flow sets its own
// rhythm, see [rail.lead].
func blankBetween(prev, next piece) bool {
	return next == pieceHeading || next == pieceSection || prev == pieceHeader
}

// valuePiece returns the kind of piece that v is for the rule of
// [blankBetween]: a section, a header, or a block.
func valuePiece(v any) piece {
	switch v.(type) {
	case Section, *Section:
		return pieceSection
	case Header, *Header:
		return pieceHeader
	}

	return pieceBlock
}
