package pterm

import (
	"context"

	"github.com/pterm/pterm/internal/input"
	"github.com/pterm/pterm/internal/prompt"
	"github.com/pterm/pterm/internal/screen"
)

// A Continue pauses the program until the user presses Enter:
//
//	❯ Press enter to continue
//
// It asks for nothing and returns no answer. When the user goes on, the
// line disappears and leaves nothing behind; when the user cancels, the
// warning line of a canceled prompt stays. To let the user choose how to
// go on, ask with a [Confirm] or a [Select].
//
// What stays on the screen:
//
//	(nothing)                              the user went on
//	▲ Press enter to continue  canceled    Esc, Ctrl+C or a canceled context
//	▲ Press enter to continue  timed out   the deadline of the context passed
//	(nothing)                              static output: Show returns at once
//
// Ctrl+Z does not suspend the program while the pause waits: the terminal
// is in raw mode, so the key sends no signal. The limits of every prompt
// are listed at [Confirm].
//
// The zero Continue is the pause [NewContinue] returns.
type Continue struct {
	asking

	text   string
	anyKey bool
}

// NewContinue returns a pause with the text "Press enter to continue".
// For "press any key", see [Continue.WithAnyKey].
func NewContinue() Continue {
	return Continue{}
}

// WithText returns a copy of the pause that shows text instead of its
// default text. An empty text restores the default.
func (c Continue) WithText(text string) Continue {
	c.text = text
	return c
}

// WithAnyKey returns a copy of the pause that goes on with any key when on
// is true, and whose default text reads "Press any key to continue". The
// key bound to [ActionCancel] still cancels and Ctrl+C still interrupts,
// so "any key" has those two exceptions. A paste is no key press and does
// not go on. To go on after Esc as well, ignore [ErrCanceled]:
//
//	if err := pterm.NewContinue().WithAnyKey(true).Show(); err != nil && !errors.Is(err, pterm.ErrCanceled) {
//		return err
//	}
//
// The default is false: only the key bound to [ActionSubmit] goes on.
func (c Continue) WithAnyKey(on bool) Continue {
	c.anyKey = on
	return c
}

// WithKeyMap returns a copy of the pause that uses the key bindings k
// instead of those of its output. The key bound to [ActionSubmit] goes on.
func (c Continue) WithKeyMap(k KeyMap) Continue {
	c.keys, c.hasKeys = k, true
	return c
}

// WithOutput returns a copy of the pause that waits on o instead of the
// default output. A nil o is the default output.
func (c Continue) WithOutput(o *Output) Continue {
	c.out = o
	return c
}

// Show waits until the user goes on and returns nil.
//
// Where nobody can press a key, on a static output, Show does not wait,
// reads no input and prints nothing: it returns nil at once, and never
// [ErrNotInteractive]. A program with a pause runs through in a pipe, in
// CI and under an agent.
//
// On an interactive output it returns [ErrCanceled] when the user
// dismisses the pause, [ErrInterrupted] on Ctrl+C and [ErrInputClosed]
// when the input ends first.
//
// ErrCanceled and ErrInterrupted mean that the person left, and the pause
// has printed its line: do not print them as an error, see [ErrCanceled].
func (c Continue) Show() error {
	return c.ShowContext(context.Background())
}

// ShowContext is [Continue.Show] with a context. When ctx is done, the
// pause ends and ShowContext returns the cause of ctx, see
// [context.Cause]. The line it leaves reads "canceled" for a canceled
// context and "timed out" when the deadline passed; the error then is
// [context.DeadlineExceeded].
func (c Continue) ShowContext(ctx context.Context) error {
	ctx = contextOf(ctx)

	s, err := c.open()
	if err != nil {
		return err
	}

	if !s.t.live {
		return nil
	}

	canvas := s.t.canvas()
	text := canvas.lk().cleanLine(c.text)

	switch {
	case text != "":
	case c.anyKey:
		text = "Press any key to continue"
	default:
		text = "Press enter to continue"
	}

	m := &continueModel{cfg: c, s: s, c: canvas, text: text}

	return s.run(ctx, m, func(cv Canvas, e prompt.Ending) screen.Content {
		return endLine(cv, text, e)
	})
}

// continueModel is a Continue while it waits.
type continueModel struct {
	cfg  Continue
	s    session
	c    Canvas
	text string
}

func (m *continueModel) Key(k input.Key) prompt.Step {
	switch {
	case m.s.keys.is(ActionCancel, k):
		return prompt.Cancel
	case m.s.keys.is(ActionSubmit, k):
		return prompt.Submit
	case m.cfg.anyKey && !k.Paste && k.Name != "":
		return prompt.Submit
	}

	return prompt.Stay
}

func (m *continueModel) View(size screen.Size) screen.Content {
	c := m.c
	mark := c.SprintStyle(Style{fg: TonePrimary, bold: true}, c.Glyph(GlyphPointer)) + " "

	text := m.text
	if cols := viewCols(m.s.t, size); cols > 0 {
		text = c.Truncate(text, max(cols-c.Cells(mark), 1))
	}

	return screen.Content{Mark: mark, Text: text}
}
