package pterm

import (
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pterm/pterm/internal/layout"
)

// BigText prints text in large letters built from block characters, five
// rows high and in [TonePrimary], for a program's title screen. Strokes are
// two columns wide and one row high, and half blocks smooth the diagonals.
// Letters differ in width: I takes 2 columns, most letters 7 or 8, M and W
// 10, and two columns stand between letters, so a title of about eight
// letters fills 80 columns. Where the output draws ASCII, # stands for a
// block and ' and . for its upper and lower half.
//
// The built-in font has the letters A to Z, the digits and common
// punctuation: ! ? . , : ' " - _ + = * # % $ @ / ( ) [ ] < > °. Lower case
// prints as upper case, and other characters, wide ones such as 日本
// included, are left out. Styled text keeps its style: each big letter
// takes the color of the character it stands for.
//
//	pterm.NewBigText(pterm.Accent("P") + pterm.Primary("Term")).Render()
//
// Where the letters do not fit the width, the text breaks between words
// and then between letters. Rows of letters stand one blank line apart.
//
// The zero BigText is empty and prints nothing.
type BigText struct {
	text  string
	stops []Tone
}

// NewBigText returns text in big letters. A line break in text starts a new
// row of letters.
func NewBigText(text string) BigText {
	return BigText{text: text}
}

// WithGradient returns a copy of the big text colored with a gradient that
// runs from the tone from at the left edge to the tone to at the right,
// through any further tones given after them. It replaces the colors of
// the text. With 16 colors each column takes the tone nearest to it.
//
//	pterm.NewBigText("ACME").WithGradient(pterm.TonePrimary, pterm.ToneAccent).Render()
func (b BigText) WithGradient(from, to Tone, more ...Tone) BigText {
	b.stops = newGradient(from, to, more).stops

	return b
}

// Render prints the big text on the default output. See "Printing" in the package doc.
func (b BigText) Render() {
	render(b)
}

// String returns what Render would print. See "Printing" in the package doc.
func (b BigText) String() string {
	return sprint(b)
}

// View returns the big text laid out for c. It makes BigText a [Viewer].
func (b BigText) View(c Canvas) string {
	var blocks []string

	for _, row := range bigLetters(c.lk().ruler, c.clean(b.text)) {
		for _, line := range wrapLetters(row, c.Width()) {
			blocks = append(blocks, b.draw(c, line))
		}
	}

	if len(blocks) == 0 {
		return ""
	}

	out := strings.Join(blocks, "\n\n")
	if len(b.stops) > 0 {
		out = colorColumns(c, out, gradient{stops: b.stops})
	}

	// A letter wider than the canvas is cut, and the cut leaves no spaces
	// at the end of a line.
	lines := strings.Split(clip(c, out, c.Width()), "\n")
	for i, line := range lines {
		lines[i] = layout.TrimRight(line)
	}

	return c.lk().laid(strings.Join(lines, "\n"))
}

// WriteTo writes the big text to w. See "Printing" in the package doc.
func (b BigText) WriteTo(w io.Writer) (int64, error) {
	return writeTo(b, w)
}

// bigHeight is the number of rows of a letter, and bigGap the number
// of columns between two letters.
const (
	bigHeight = 5
	bigGap    = 2
)

// A bigLetter is one character of the text as a letter of the font, in
// the style of its character.
type bigLetter struct {
	glyph *[bigHeight]string
	style bigStyle
	space bool
}

// A bigStyle is the style of a character of the text: the escape
// sequences that open it and those that close it, and whether a space in
// it shows. The zero bigStyle is no style of the text: the letter takes
// [TonePrimary].
type bigStyle struct {
	open, close string
	paints      bool
}

// width returns the width of the letter in columns.
func (l bigLetter) width() int {
	return utf8.RuneCountInString(l.glyph[0])
}

// bigLetters returns the letters of text, one slice for each of its lines.
// Characters the font does not have are left out, and so are the marks
// that combine with a character. Each letter keeps the style that is
// active at its character.
func bigLetters(ruler layout.Ruler, text string) [][]bigLetter {
	var rows [][]bigLetter

	for line := range strings.SplitSeq(text, "\n") {
		var row []bigLetter

		for cl := range ruler.Clusters(line) {
			r := []rune(cl.Text)[0]

			glyph, ok := bigFont[unicode.ToUpper(r)]
			if !ok || cl.Width != 1 {
				continue
			}

			row = append(row, bigLetter{glyph: glyph, style: bigStyle{cl.Open, cl.Close, cl.Paints}, space: r == ' '})
		}

		rows = append(rows, row)
	}

	return rows
}

// wrapLetters returns the letters of one row broken into lines that fit
// width columns: between words where it can, between letters where a word
// alone is wider. Spaces at the start and the end of a line go. A width of
// 0 breaks nothing.
func wrapLetters(row []bigLetter, width int) [][]bigLetter {
	lineWidth := func(letters []bigLetter) int {
		w := 0

		for i, l := range letters {
			if i > 0 {
				w += bigGap
			}

			w += l.width()
		}

		return w
	}

	trim := func(letters []bigLetter) []bigLetter {
		for len(letters) > 0 && letters[0].space {
			letters = letters[1:]
		}

		for len(letters) > 0 && letters[len(letters)-1].space {
			letters = letters[:len(letters)-1]
		}

		return letters
	}

	if width <= 0 || lineWidth(row) <= width {
		if row = trim(row); len(row) == 0 {
			return nil
		}

		return [][]bigLetter{row}
	}

	var (
		lines [][]bigLetter
		line  []bigLetter
	)

	flush := func() {
		if line = trim(line); len(line) > 0 {
			lines = append(lines, line)
		}

		line = nil
	}

	// words holds the words of the row, each with the spaces before it.
	var words [][]bigLetter

	for i, l := range row {
		if i == 0 || (l.space && !row[i-1].space) {
			words = append(words, nil)
		}

		words[len(words)-1] = append(words[len(words)-1], l)
	}

	for _, word := range words {
		if lineWidth(trim(append(append([]bigLetter{}, line...), word...))) <= width {
			line = append(line, word...)

			continue
		}

		flush()

		// A word that is wider than a line breaks between its letters.
		for _, l := range trim(word) {
			if len(line) > 0 && lineWidth(append(append([]bigLetter{}, line...), l)) > width {
				flush()
			}

			line = append(line, l)
		}
	}

	flush()

	return lines
}

// draw returns one line of letters, five rows high, each letter in its
// style or in the primary tone. Neighbors in the same style are styled as
// one run, so a background fills the gap between them too, and spaces
// that show nothing are written without a style.
func (b BigText) draw(c Canvas, letters []bigLetter) string {
	blocks := c.blocks()
	cells := strings.NewReplacer("█", blocks.full, "▀", blocks.top, "▄", blocks.bottom)
	gap := strings.Repeat(" ", bigGap)
	rows := make([]string, bigHeight)

	for y := range bigHeight {
		var (
			row strings.Builder
			run strings.Builder
		)

		style := letters[0].style

		flush := func() {
			text := run.String()
			run.Reset()

			// The gradient colors the columns afterwards.
			if len(b.stops) > 0 {
				row.WriteString(text)

				return
			}

			// Spaces at the ends of a run go outside its style, unless the
			// style shows on a space.
			lead, tail := "", ""

			if !style.paints {
				core := strings.TrimLeft(text, " ")
				lead = text[:len(text)-len(core)]
				text = strings.TrimRight(core, " ")
				tail = core[len(text):]
			}

			row.WriteString(lead)

			switch {
			case text == "":
			case style.open == "":
				row.WriteString(c.Sprint(TonePrimary, text))
			default:
				row.WriteString(style.open + text + style.close)
			}

			row.WriteString(tail)
		}

		for i, l := range letters {
			switch {
			case i == 0:
			case l.style == style:
				run.WriteString(gap)
			default:
				flush()
				row.WriteString(gap)

				style = l.style
			}

			run.WriteString(cells.Replace(l.glyph[y]))
		}

		flush()

		rows[y] = layout.TrimRight(row.String())
	}

	return strings.Join(rows, "\n")
}

// colorColumns returns text, which holds no escape sequences and one cell
// for each rune, colored column by column with g: the left edge of its
// widest line takes the start of the gradient and the right edge its end.
func colorColumns(c Canvas, text string, g gradient) string {
	lines := strings.Split(text, "\n")

	widest := 0
	for _, line := range lines {
		widest = max(widest, len([]rune(line)))
	}

	at := func(x int) Tone {
		if widest <= 1 {
			return g.at(c, 0)
		}

		return g.at(c, float64(x)/float64(widest-1))
	}

	for i, line := range lines {
		var (
			b    strings.Builder
			run  strings.Builder
			tone Tone
		)

		for x, r := range []rune(line) {
			// A space shows no color, so it joins the run it is in.
			if r != ' ' {
				if t := at(x); t != tone && run.Len() > 0 {
					b.WriteString(c.Sprint(tone, run.String()))
					run.Reset()
				}

				tone = at(x)
			}

			run.WriteRune(r)
		}

		b.WriteString(c.Sprint(tone, run.String()))
		lines[i] = b.String()
	}

	return strings.Join(lines, "\n")
}

// bigFont is the font of [BigText]: each letter as five rows of cells,
// each cell one rune of █ for a full block, ▀ and ▄ for its upper and
// lower half, or a space. Letters differ in width. Rounded shapes leave
// their corners open, steep diagonals step one column a row, and shallow
// ones step two with half blocks.
var bigFont = map[rune]*[bigHeight]string{
	'A':  {" █████ ", "██   ██", "███████", "██   ██", "██   ██"},
	'B':  {"██████ ", "██   ██", "██████ ", "██   ██", "██████ "},
	'C':  {" ██████", "██     ", "██     ", "██     ", " ██████"},
	'D':  {"██████ ", "██   ██", "██   ██", "██   ██", "██████ "},
	'E':  {"███████", "██     ", "█████  ", "██     ", "███████"},
	'F':  {"███████", "██     ", "█████  ", "██     ", "██     "},
	'G':  {" ██████ ", "██      ", "██   ███", "██    ██", " ██████ "},
	'H':  {"██   ██", "██   ██", "███████", "██   ██", "██   ██"},
	'I':  {"██", "██", "██", "██", "██"},
	'J':  {"     ██", "     ██", "     ██", "██   ██", " █████ "},
	'K':  {"██   ██", "██ ▄█▀ ", "████   ", "██ ▀█▄ ", "██   ██"},
	'L':  {"██     ", "██     ", "██     ", "██     ", "███████"},
	'M':  {"██▄    ▄██", "████▄▄████", "██ ▀██▀ ██", "██      ██", "██      ██"},
	'N':  {"██▄   ██", "████▄ ██", "██ ▀████", "██   ▀██", "██    ██"},
	'O':  {" ██████ ", "██    ██", "██    ██", "██    ██", " ██████ "},
	'P':  {"██████ ", "██   ██", "██████ ", "██     ", "██     "},
	'Q':  {" ██████ ", "██    ██", "██    ██", "██  ▀▄██", " ████▀█▄"},
	'R':  {"██████ ", "██   ██", "██████ ", "██ ▀█▄ ", "██   ██"},
	'S':  {" ██████", "██     ", " █████ ", "     ██", "██████ "},
	'T':  {"████████", "   ██   ", "   ██   ", "   ██   ", "   ██   "},
	'U':  {"██    ██", "██    ██", "██    ██", "██    ██", " ██████ "},
	'V':  {"██    ██", "██    ██", "██    ██", " ██  ██ ", "  ████  "},
	'W':  {"██      ██", "██      ██", "██ ▄██▄ ██", "████▀▀████", "██▀    ▀██"},
	'X':  {"██   ██", " ▀█▄█▀ ", "  ███  ", " ▄█▀█▄ ", "██   ██"},
	'Y':  {"██    ██", " ██  ██ ", "  ████  ", "   ██   ", "   ██   "},
	'Z':  {"███████", "    ▄█▀", "  ▄█▀  ", "▄█▀    ", "███████"},
	'0':  {" ██████ ", "██  ████", "██ ██ ██", "████  ██", " ██████ "},
	'1':  {" ██", "███", " ██", " ██", " ██"},
	'2':  {"██████ ", "     ██", " █████ ", "██     ", "███████"},
	'3':  {"██████ ", "     ██", " █████ ", "     ██", "██████ "},
	'4':  {"██   ██", "██   ██", "███████", "     ██", "     ██"},
	'5':  {"███████", "██     ", "██████ ", "     ██", "██████ "},
	'6':  {" ██████ ", "██      ", "███████ ", "██    ██", " ██████ "},
	'7':  {"███████", "    ▄█▀", "  ▄█▀  ", " ██    ", " ██    "},
	'8':  {" █████ ", "██   ██", " █████ ", "██   ██", " █████ "},
	'9':  {" █████ ", "██   ██", " ██████", "     ██", " █████ "},
	' ':  {"    ", "    ", "    ", "    ", "    "},
	'!':  {"██", "██", "██", "  ", "██"},
	'?':  {" █████ ", "██   ██", "   ▄██▀", "   ▀▀  ", "   ██  "},
	'.':  {"  ", "  ", "  ", "  ", "██"},
	',':  {"  ", "  ", "  ", "  ", "▄█"},
	':':  {"  ", "██", "  ", "██", "  "},
	'\'': {"██", "██", "  ", "  ", "  "},
	'"':  {"██ ██", "██ ██", "     ", "     ", "     "},
	'-':  {"     ", "     ", "█████", "     ", "     "},
	'_':  {"       ", "       ", "       ", "       ", "███████"},
	'+':  {"      ", "  ██  ", "██████", "  ██  ", "      "},
	'=':  {"      ", "██████", "      ", "██████", "      "},
	'*':  {"      ", "▄ ██ ▄", " ████ ", "▀ ██ ▀", "      "},
	'#':  {" ██  ██ ", "████████", " ██  ██ ", "████████", " ██  ██ "},
	'%':  {"██  ██", "   ██ ", "  ██  ", " ██   ", "██  ██"},
	'$':  {"▄▄███▄▄", "██     ", "███████", "     ██", "▀▀███▀▀"},
	'@':  {" ██████ ", "██    ██", "██ ██ ██", "██ ▀███▀", " ██▄▄▄▄ "},
	'/':  {"    ██", "   ██ ", "  ██  ", " ██   ", "██    "},
	'(':  {" ██", "██ ", "██ ", "██ ", " ██"},
	')':  {"██ ", " ██", " ██", " ██", "██ "},
	'[':  {"███", "██ ", "██ ", "██ ", "███"},
	']':  {"███", " ██", " ██", " ██", "███"},
	'<':  {"  ██", " ██ ", "██  ", " ██ ", "  ██"},
	'>':  {"██  ", " ██ ", "  ██", " ██ ", "██  "},
	'°':  {" ████ ", "██  ██", " ████ ", "      ", "      "},
}
