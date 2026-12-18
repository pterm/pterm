package pterm

import (
	"context"
	"strconv"
	"strings"

	"github.com/pterm/pterm/internal/input"
	"github.com/pterm/pterm/internal/prompt"
	"github.com/pterm/pterm/internal/screen"
)

// An Input asks for a line of text, or for several lines.
//
//	name, err := pterm.NewInput("Project name").WithDefault("demo").Show()
//
// The text field edits like a shell line: cursor keys, Home and End, word
// jumps and paste of any length. Control characters in the text, typed or
// pasted, are drawn in a visible form such as ^[ and never reach the
// terminal; the returned text holds them as they were entered.
//
// The keys that edit, besides the arrows, Home, End, Backspace and Delete:
// ctrl+a and ctrl+e go to the start and the end of the line, alt+b and
// alt+f (or ctrl or alt with left and right) jump by words, ctrl+w and
// alt+backspace delete the word before the cursor, alt+d the word behind
// it, ctrl+u everything before the cursor and ctrl+k everything behind it.
//
// After the answer the prompt collapses into one line. What stays on the
// screen, two spaces between the question and what follows it:
//
//	✓ Project name  acme                answered
//	✓ API token  ••••••••               answered, with WithSecret: always 8 dots
//	✓ Notes  First line  +2 lines       answered, with WithMultiline
//	✓ Project name  demo  default       static output with a default
//	▲ Project name  canceled            Esc, Ctrl+C or a canceled context
//	▲ Project name  timed out           the deadline of the context passed
//	(nothing)                           static output without a default, or
//	                                    the input ended
//
// An answer that is empty leaves the question alone: "✓ Project name".
// A long answer is cut to the width of the line; Show returns it whole.
// While a [Flow] is open the mark of the prompt sits on the flow's rail.
//
// A paste is one edit, however long. A paste into a single-line field
// drops one line break at its end, so a copied line answers like a typed
// one; other line breaks stay in the text and show as ^M or ^J. A paste
// that the terminal never ends keeps the field waiting for the end mark,
// and a Ctrl+C typed meanwhile is text of the paste: then only a signal
// ends the prompt.
//
// Ctrl+Z does not suspend the program while the prompt is open: the
// terminal is in raw mode, so the key sends no signal. The limits of every
// prompt are listed at [Confirm].
//
// The zero Input is a prompt without a question and without a default.
type Input struct {
	asking

	question    string
	def         string
	hasDef      bool
	initial     string
	placeholder string
	secret      bool
	multiline   bool
	validate    func(answer string) error
}

// NewInput returns a prompt with the given question and an empty text
// field. It has no default answer: submitting the empty field returns "",
// and on a static output Show returns [ErrNotInteractive].
//
// Options turn it into a password field ([Input.WithSecret]) or a field
// for several lines ([Input.WithMultiline]), and check what was entered
// ([Input.WithValidate]).
func NewInput(question string) Input {
	return Input{question: question}
}

// WithDefault returns a copy of the prompt with a default answer. The
// empty field shows it in the faint tone, submitting the empty field
// returns it, and it is what [Input.Show] returns on a static output.
//
// With [Input.WithSecret] the default is not shown: the empty field shows
// eight faint mask dots, and the answered line of a static output reads
// "✓ question  ••••••••  default".
func (i Input) WithDefault(answer string) Input {
	i.def, i.hasDef = answer, true
	return i
}

// WithInitial returns a copy of the prompt whose field starts with text
// in it, ready to be edited: the way to let the user correct a value. It
// is not a default answer: the user can delete it and submit the empty
// field, and on a static output a prompt with only an initial text still
// returns [ErrNotInteractive].
func (i Input) WithInitial(text string) Input {
	i.initial = text
	return i
}

// WithPlaceholder returns a copy of the prompt that shows text in the faint
// tone while the field is empty, in place of the default answer. A
// placeholder is an example or a note, not an answer: submitting the empty
// field returns the default, or "" without one.
func (i Input) WithPlaceholder(text string) Input {
	i.placeholder = text
	return i
}

// WithSecret returns a copy of the prompt that masks what is typed when on
// is true, for passwords and tokens: one dot per character. The answered
// line always shows eight dots, so it does not give the length away. The
// default is false.
func (i Input) WithSecret(on bool) Input {
	i.secret = on
	return i
}

// WithMultiline returns a copy of the prompt that takes several lines when
// on is true. The key bound to [ActionNewline] starts a new line, by
// default Enter, and a key bound only to [ActionSubmit] finishes, by
// default ctrl+d; the prompt says which key that is. Up and down move
// between the lines. The answered line shows the first line and how many
// more there are. The default is false.
func (i Input) WithMultiline(on bool) Input {
	i.multiline = on
	return i
}

// WithValidate returns a copy of the prompt that checks the answer with fn
// when the user submits it. If fn returns an error, the prompt shows its
// message under the question and stays open.
//
// fn gets the answer Show would return: the default when the field was
// submitted empty, the typed text otherwise. So "must not be empty" is a
// validator without a default. A default answer returned on a static
// output is not checked. A nil fn removes the check.
//
// fn may take its time, to look a name up over the network: the prompt
// keeps reading keys while it runs. Ctrl+C, a signal or the end of
// the context then end the prompt at once, and Show returns without
// waiting for fn, whose result is dropped. Keys typed while fn runs are
// handled after it.
//
//	pterm.NewInput("Project name").WithValidate(func(name string) error {
//		if name == "" {
//			return errors.New("a project needs a name")
//		}
//		return nil
//	})
func (i Input) WithValidate(fn func(answer string) error) Input {
	i.validate = fn
	return i
}

// WithKeyMap returns a copy of the prompt that uses the key bindings k
// instead of those of its output.
func (i Input) WithKeyMap(k KeyMap) Input {
	i.keys, i.hasKeys = k, true
	return i
}

// WithOutput returns a copy of the prompt that asks on o instead of the
// default output. A nil o is the default output.
func (i Input) WithOutput(o *Output) Input {
	i.out = o
	return i
}

// Show asks the question and returns the text the user entered.
//
// On a static output Show does not ask and reads no input. With a default
// answer it prints the answered line, marked with the hint "default", and
// returns the default with a nil error. Without one it prints nothing and
// returns [ErrNotInteractive].
//
// On an interactive output Show returns [ErrCanceled] when the user
// dismisses the prompt, [ErrInterrupted] on Ctrl+C and [ErrInputClosed]
// when the input ends before an answer. With an error, the answer is the
// default if one is set and "" otherwise.
//
// ErrCanceled and ErrInterrupted mean that the person left, and the prompt
// has printed its line: do not print them as an error, see [ErrCanceled].
func (i Input) Show() (string, error) {
	return i.ShowContext(context.Background())
}

// ShowContext is [Input.Show] with a context. When ctx is done, the prompt
// closes and ShowContext returns the cause of ctx, see [context.Cause].
// The line it leaves reads "canceled" for a canceled context and
// "timed out" when the deadline passed; the error then is
// [context.DeadlineExceeded].
func (i Input) ShowContext(ctx context.Context) (string, error) {
	ctx = contextOf(ctx)

	s, err := i.open()
	if err != nil {
		return i.def, err
	}

	c := s.t.canvas()
	question := c.lk().cleanLine(i.question)

	if !s.t.live {
		if !i.hasDef {
			return "", notInteractive(i.question)
		}

		s.static(i.answered(c, question, i.def, hintDefault))

		return i.def, nil
	}

	m := &inputModel{cfg: i, s: s, c: c, question: question}
	m.field = newField(c, i.multiline)
	m.field.ed.SetText(i.initial)

	if i.secret {
		m.field.ed.SetMask(c.Glyph(GlyphMask))
	}

	switch {
	case i.placeholder != "":
		m.field.placeholder = c.lk().cleanLine(i.placeholder)
	case i.hasDef:
		m.field.placeholder = i.shown(c, i.def)
	}

	err = s.run(ctx, m, func(cv Canvas, e prompt.Ending) screen.Content {
		if e == prompt.Answered {
			return i.answered(cv, question, m.answer, "")
		}

		return endLine(cv, question, e)
	})
	if err != nil {
		return i.def, err
	}

	return m.answer, nil
}

// secretMask is how many mask dots stand for a secret answer, whatever its
// length.
const secretMask = 8

// shown returns an answer as the answered line shows it: masked for a
// secret, with control characters made visible otherwise.
func (i Input) shown(c Canvas, answer string) string {
	if i.secret {
		return strings.Repeat(c.Glyph(GlyphMask), secretMask)
	}

	return input.Visible(answer)
}

// answered lays out the answered line with hint behind the answer. A
// multiline answer shows its first line and how many lines follow. The
// answer is cut to fit the width.
func (i Input) answered(c Canvas, question, answer, hint string) screen.Content {
	if i.secret {
		return answeredLine(c, question, i.shown(c, answer), hint)
	}

	first := answer

	if i.multiline {
		var more string

		first, _, _ = strings.Cut(answer, "\n")

		switch n := strings.Count(answer, "\n"); n {
		case 0:
		case 1:
			more = "+1 line"
		default:
			more = "+" + strconv.Itoa(n) + " lines"
		}

		hint = joinGap(more, hint)
	}

	first = input.Visible(first)

	if width := c.Width(); width > 0 {
		used := c.Cells(questionMark(c)) + c.Cells(joinGap(question, "x", hint)) - 1
		first = c.Truncate(first, max(width-used, minField))
	}

	return answeredLine(c, question, first, hint)
}

// submitKey returns the name of the key that finishes a multiline input:
// the first key bound to submit and not to a new line.
func submitKey(keys KeyMap) string {
	for _, name := range keys.keys(ActionSubmit) {
		if !keys.is(ActionNewline, input.Key{Name: name}) {
			return name
		}
	}

	return ""
}

// inputModel is an Input while it is open.
type inputModel struct {
	cfg      Input
	s        session
	c        Canvas
	question string
	field    *field

	answer string
}

func (m *inputModel) Key(k input.Key) prompt.Step {
	keys := m.s.keys
	m.field.message = ""

	switch {
	case keys.is(ActionCancel, k):
		return prompt.Cancel
	case m.cfg.multiline && keys.is(ActionNewline, k):
		m.field.ed.Insert("\n")

		return prompt.Stay

	case keys.is(ActionSubmit, k):
		answer := m.field.ed.Text()
		if answer == "" && m.cfg.hasDef {
			answer = m.cfg.def
		}

		if m.cfg.validate != nil {
			if err := m.cfg.validate(answer); err != nil {
				m.field.message = messageOf(m.c, err)

				return prompt.Stay
			}
		}

		m.answer = answer

		return prompt.Submit
	}

	if k.Paste && !m.cfg.multiline {
		k.Text = pasted(k.Text)
	}

	m.field.ed.Edit(k)

	return prompt.Stay
}

// pasted returns the text of a paste as a single-line field takes it:
// without one line break at its end, which comes along when a whole line
// is copied.
func pasted(text string) string {
	for _, end := range []string{"\r\n", "\n", "\r"} {
		if rest, ok := strings.CutSuffix(text, end); ok {
			return rest
		}
	}

	return text
}

func (m *inputModel) View(size screen.Size) screen.Content {
	hint := ""

	if m.cfg.multiline {
		if key := submitKey(m.s.keys); key != "" {
			hint = key + " to finish"
		}
	}

	return m.field.view(m.s.t.onRail(), viewCols(m.s.t, size), size.Rows, m.question, hint)
}

// A field is the text field of an open Input or NumberInput: the editor,
// what the empty field shows, and the message of a failed check.
type field struct {
	c  Canvas
	ed *input.Editor

	multiline bool

	// placeholder is shown in the faint tone while the field is empty.
	placeholder string

	// message is the message of the failed check, shown under the
	// question until the next key.
	message string

	// window is the part of a multiline text that fits the rows.
	window prompt.List
}

// newField returns an empty field that measures text on c.
func newField(c Canvas, multiline bool) *field {
	return &field{c: c, ed: input.NewEditor(c.Cells, multiline), multiline: multiline}
}

// view lays out the open prompt with the field for cols columns and rows
// rows. hint stands in the head of a multiline field. rail says that the
// question is on the rail of an open flow.
func (f *field) view(rail bool, cols, rows int, question, hint string) screen.Content {
	c := f.c
	hc := c
	hc.rail = rail
	line, room, avail := head(hc, cols, question)

	var (
		text      = line
		curLine   int
		curCol    int
		textLines []string
	)

	if f.multiline {
		text += c.Sprint(ToneFaint, hint)
		textLines, curLine, curCol = f.ed.Lines(avail)
		curLine++
	} else {
		textLines, _, curCol = f.ed.Lines(room)
		curCol += c.Cells(line)
	}

	if f.ed.Empty() {
		placeholder := f.placeholder
		if room > 0 && !f.multiline {
			placeholder = c.Truncate(placeholder, room)
		}

		textLines = []string{c.Sprint(ToneFaint, placeholder)}
	}

	if f.multiline {
		textLines, curLine = f.fit(textLines, curLine, rows)
		text += "\n" + strings.Join(textLines, "\n")
	} else {
		text += textLines[0]
	}

	if f.message != "" {
		text += "\n" + invalidLine(c, f.message, avail)
	}

	// The screen drops a line break at the end of the text, and with it
	// the empty line the cursor may stand on.
	if strings.HasSuffix(text, "\n") {
		text += " "
	}

	return screen.Content{
		Mark:   questionMark(c),
		Text:   fitLines(c, text, avail),
		Cursor: cursorAt(curLine, curCol, avail),
	}
}

// fit returns the lines of a multiline text that fit into rows rows next
// to the head and the message, the line of the cursor among them, and
// where the cursor is in what is returned. A rows of 0 keeps every line.
func (f *field) fit(lines []string, cursor, rows int) (kept []string, at int) {
	room := rows - 1
	if f.message != "" {
		room--
	}

	if rows <= 0 || len(lines) <= room {
		return lines, cursor
	}

	room = max(room, 1)
	f.window.Cursor = cursor - 1

	from, to := f.window.Window(len(lines), room)

	return lines[from:to], cursor - from
}

// invalidLine returns the message of a failed check as it stands under the
// question: the error mark and the message, cut to width.
func invalidLine(c Canvas, msg string, width int) string {
	line := c.SprintStyle(Style{fg: ToneDanger, bold: true}, c.Glyph(GlyphError)) + " " + msg

	return c.Truncate(line, width)
}

// messageOf returns the message of err for the line under the question.
func messageOf(c Canvas, err error) string {
	if err == nil {
		return ""
	}

	return c.lk().cleanLine(err.Error())
}
