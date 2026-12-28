package pterm

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pterm/pterm/internal/input"
	"github.com/pterm/pterm/internal/prompt"
	"github.com/pterm/pterm/internal/screen"
)

// A Confirm asks a yes-or-no question and returns the answer as a bool.
//
//	ok, err := pterm.NewConfirm("Deploy api to production?").WithDefault(false).Show()
//
// The user answers with one key, y or n; a pasted y or n is ignored. Enter
// takes the default answer, which the prompt shows as the capital letter:
//
//	? Deploy api to production?  y/N
//
// Every prompt of this package ends in one of these ways, shown here for a
// Confirm. The first column is what stays on the screen, two spaces
// between the question and what follows it:
//
//	✓ Deploy api to production?  yes        answered; "no" has this mark too
//	▲ Deploy api to production?  canceled   Esc: Show returns ErrCanceled
//	▲ Deploy api to production?  canceled   Ctrl+C: ErrInterrupted, see below
//	▲ Deploy api to production?  canceled   the context was canceled: its cause
//	▲ Deploy api to production?  timed out  the deadline of the context
//	                                        passed: context.DeadlineExceeded
//	✓ Deploy api to production?  no  default    static output with a default
//	(nothing)                               static output without a default:
//	                                        ErrNotInteractive
//	(nothing)                               the input ended: ErrInputClosed
//
// After Ctrl+C the program usually ends before Show returns, see
// "Signals, cancel, timeout and interrupt" in the package documentation.
// A signal from outside, SIGINT, SIGTERM or SIGHUP, ends the prompt the
// same way, with the terminal restored.
//
// Three limits hold for every prompt. A signal that cannot be caught,
// such as SIGKILL, leaves the terminal as it is, in raw mode and without
// echo; the shell command reset repairs it. Ctrl+Z does not suspend the
// program while a prompt is open: the terminal is in raw mode, so the key
// sends no signal. And where no theme is set, the first output on a
// terminal asks the terminal for its background color: a Windows console
// that does not answer such queries can stall that question before the
// prompt opens.
//
// While a [Flow] is open the mark of the prompt sits on the flow's rail.
//
// The zero Confirm is a prompt without a question and without a default.
type Confirm struct {
	asking

	question      string
	yes, no       string
	def, hasDef   bool
	enterRequired bool
}

// NewConfirm returns a prompt with the given question and the answers
// "yes" and "no". It has no default answer: Enter alone does nothing, and
// on a static output Show returns [ErrNotInteractive]. Set one with
// [Confirm.WithDefault].
func NewConfirm(question string) Confirm {
	return Confirm{question: question}
}

// WithDefault returns a copy of the prompt with a default answer. It is
// what Enter answers, and what [Confirm.Show] returns on a static output.
func (c Confirm) WithDefault(answer bool) Confirm {
	c.def, c.hasDef = answer, true
	return c
}

// WithAnswers returns a copy of the prompt that words its two answers as
// yes and no, in the field and in the answered line. Their first letters
// become the keys that pick them, so they should differ. An empty word
// keeps its default.
//
//	pterm.NewConfirm("Overwrite acme.toml?").WithAnswers("overwrite", "keep")
func (c Confirm) WithAnswers(yes, no string) Confirm {
	c.yes, c.no = yes, no
	return c
}

// WithEnterRequired returns a copy of the prompt in which the answer keys
// only select: the answer counts once the user submits it, by default with
// Enter. Use it before destructive actions. The default is false: pressing
// an answer key answers at once.
func (c Confirm) WithEnterRequired(on bool) Confirm {
	c.enterRequired = on
	return c
}

// WithKeyMap returns a copy of the prompt that uses the key bindings k
// instead of those of its output.
func (c Confirm) WithKeyMap(k KeyMap) Confirm {
	c.keys, c.hasKeys = k, true
	return c
}

// WithOutput returns a copy of the prompt that asks on o instead of the
// default output. A nil o is the default output.
func (c Confirm) WithOutput(o *Output) Confirm {
	c.out = o
	return c
}

// Show asks the question and returns the answer.
//
// On a static output Show does not ask and reads no input. With a default
// answer it prints the answered line, marked with the hint "default", and
// returns the default with a nil error. Without one it prints nothing and
// returns [ErrNotInteractive].
//
// On an interactive output Show returns [ErrCanceled] when the user
// dismisses the prompt, [ErrInterrupted] on Ctrl+C and [ErrInputClosed]
// when the input ends before an answer. With an error, the answer is the
// default if one is set and false otherwise.
//
// ErrCanceled and ErrInterrupted mean that the person left, and the prompt
// has printed its line: do not print them as an error, see [ErrCanceled].
func (c Confirm) Show() (bool, error) {
	return c.ShowContext(context.Background())
}

// ShowContext is [Confirm.Show] with a context. When ctx is done, the
// prompt closes and ShowContext returns the cause of ctx, see
// [context.Cause]. The line it leaves reads "canceled" for a canceled
// context and "timed out" when the deadline passed; the error then is
// [context.DeadlineExceeded]. Use a context with a timeout to fall back
// to an answer after a while:
//
//	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
//	defer cancel()
//	ok, err := pterm.NewConfirm("Restart now?").ShowContext(ctx)
//	if errors.Is(err, context.DeadlineExceeded) {
//		ok, err = false, nil // nobody answered
//	}
func (c Confirm) ShowContext(ctx context.Context) (bool, error) {
	ctx = contextOf(ctx)

	s, err := c.open()
	if err != nil {
		return c.def, err
	}

	canvas := s.t.canvas()
	question := canvas.lk().cleanLine(c.question)

	if !s.t.live {
		if !c.hasDef {
			return false, notInteractive(c.question)
		}

		s.static(answeredLine(canvas, question, c.word(canvas, c.def), hintDefault))

		return c.def, nil
	}

	m := &confirmModel{cfg: c, s: s, c: canvas, question: question, chosen: -1}

	err = s.run(ctx, m, func(cv Canvas, e prompt.Ending) screen.Content {
		if e == prompt.Answered {
			return answeredLine(cv, question, c.word(cv, m.answer), "")
		}

		return endLine(cv, question, e)
	})
	if err != nil {
		return c.def, err
	}

	return m.answer, nil
}

// word returns the answer as the prompt words it.
func (c Confirm) word(cv Canvas, answer bool) string {
	yes, no := c.words(cv)
	if answer {
		return yes
	}

	return no
}

// words returns the two answers, clean.
func (c Confirm) words(cv Canvas) (yes, no string) {
	yes, no = cv.lk().cleanLine(c.yes), cv.lk().cleanLine(c.no)
	if yes == "" {
		yes = "yes"
	}

	if no == "" {
		no = "no"
	}

	return yes, no
}

// confirmModel is a Confirm while it is open.
type confirmModel struct {
	cfg      Confirm
	s        session
	c        Canvas
	question string

	// chosen is the answer key pressed with WithEnterRequired: 1 for yes,
	// 0 for no, -1 for none yet.
	chosen int

	answer bool
}

func (m *confirmModel) Key(k input.Key) prompt.Step {
	keys := m.s.keys

	switch {
	case keys.is(ActionCancel, k):
		return prompt.Cancel
	case keys.is(ActionSubmit, k):
		switch {
		case m.chosen >= 0:
			m.answer = m.chosen == 1
		case m.cfg.hasDef:
			m.answer = m.cfg.def
		default:
			return prompt.Stay
		}

		return prompt.Submit

	case k.Paste:
		return prompt.Stay
	}

	yes, no := m.cfg.words(m.c)

	var answer bool

	switch {
	case picks(yes, k.Text):
		answer = true
	case picks(no, k.Text):
		answer = false
	default:
		return prompt.Stay
	}

	if m.cfg.enterRequired {
		m.chosen = 0
		if answer {
			m.chosen = 1
		}

		return prompt.Stay
	}

	m.answer = answer

	return prompt.Submit
}

// picks reports whether typed is the key of word: its first letter, in
// either case.
func picks(word, typed string) bool {
	first, _ := utf8.DecodeRuneInString(word)
	key, n := utf8.DecodeRuneInString(typed)

	return typed != "" && n == len(typed) && unicode.ToLower(first) == unicode.ToLower(key)
}

func (m *confirmModel) View(size screen.Size) screen.Content {
	c := m.c
	line, _, avail := head(m.s.t.markCanvas(c), viewCols(m.s.t, size), m.question)

	// The cursor stands at the field, as in an Input: before the hint of
	// the keys, which is faint like a placeholder, or behind the chosen
	// answer.
	var field string

	col := c.Cells(line)

	if m.chosen >= 0 {
		field = c.SprintStyle(Style{fg: ToneAccent, bold: true}, m.cfg.word(c, m.chosen == 1))
		col += c.Cells(field)
	} else {
		field = c.Sprint(ToneFaint, m.hint())
	}

	line = fitLines(c, line+field, avail)

	return screen.Content{
		Mark:   questionMark(c),
		Text:   line,
		Cursor: cursorAt(0, col, avail),
	}
}

// hint returns the keys of the two answers, the one of the default in
// upper case: y/N.
func (m *confirmModel) hint() string {
	yes, no := m.cfg.words(m.c)
	y, n := firstLetter(yes), firstLetter(no)

	if m.cfg.hasDef {
		if m.cfg.def {
			y = strings.ToUpper(y)
		} else {
			n = strings.ToUpper(n)
		}
	}

	return y + "/" + n
}

// firstLetter returns the first character of word in lower case.
func firstLetter(word string) string {
	r, _ := utf8.DecodeRuneInString(word)

	return string(unicode.ToLower(r))
}
