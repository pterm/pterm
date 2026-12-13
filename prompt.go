//nolint:revive // stub bodies leave their parameters unused; remove with the implementation
package pterm

import "context"

// An Action is something a key can do in a prompt. A [KeyMap] binds keys to
// actions.
//
// The zero Action is no action: binding keys to it changes nothing.
type Action int

// The actions of prompts, with the keys bound to them by default.
const (
	// ActionSubmit accepts the current answer. Default: enter and ctrl+d.
	ActionSubmit Action = iota + 1

	// ActionCancel dismisses the prompt, which then returns [ErrCanceled].
	// In a [Select] or [MultiSelect] with filter text, the first press
	// clears the filter. Default: esc.
	ActionCancel

	// ActionUp moves the cursor up in a list and raises the value of a
	// [NumberInput]. Default: up.
	ActionUp

	// ActionDown moves the cursor down in a list and lowers the value of a
	// [NumberInput]. Default: down.
	ActionDown

	// ActionPageUp moves the cursor up by one page of options. Default:
	// pgup.
	ActionPageUp

	// ActionPageDown moves the cursor down by one page of options. Default:
	// pgdown.
	ActionPageDown

	// ActionToggle ticks or unticks the option under the cursor of a
	// [MultiSelect]. Default: space.
	ActionToggle

	// ActionSelectAll ticks every option of a [MultiSelect]. Default: a.
	// While the list filters by typing, see [MultiSelect.WithFilter], a
	// letter is text for the filter; bind another key then.
	ActionSelectAll

	// ActionSelectNone unticks every option of a [MultiSelect]. Default:
	// n, with the same limit as [ActionSelectAll].
	ActionSelectNone

	// ActionNewline starts a new line in a multiline [Input]. There it wins
	// over [ActionSubmit] on the same key, so by default enter breaks the
	// line and ctrl+d submits. Default: enter.
	ActionNewline
)

// String returns the name of the constant in lower case, such as "submit",
// and a text like Action(42) for a value that is none of them.
func (a Action) String() string {
	return ""
}

// A KeyMap holds the key bindings of prompts. The zero KeyMap is the
// default bindings listed at [Action]. Change single bindings with
// [KeyMap.WithBinding], and install the result on one prompt with its
// WithKeyMap option or on all prompts of an output with
// [Output.WithKeyMap].
//
//	vim := pterm.NewKeyMap().
//		WithBinding(pterm.ActionUp, "up", "k").
//		WithBinding(pterm.ActionDown, "down", "j")
//
// Ctrl+C always interrupts and cannot be bound. Pasted text never triggers
// a binding: it is text for the field, and it answers no [Confirm].
type KeyMap struct {
	bindings map[Action][]string
}

// NewKeyMap returns the default key bindings. It is the zero [KeyMap],
// spelled as a constructor to start a chain of [KeyMap.WithBinding] calls.
func NewKeyMap() KeyMap {
	return KeyMap{}
}

// WithBinding returns a copy of the key map in which exactly keys trigger
// action. Without keys the action has no key at all.
//
// A key is one of:
//
//   - a named key: enter, esc, space, tab, backspace, delete, up, down,
//     left, right, home, end, pgup, pgdown, f1 to f20
//   - a single character such as "j" or "?"; "J" is another key than "j"
//   - ctrl+ and a letter, as in "ctrl+a"
//   - alt+ in front of any of these, as in "alt+enter"
//   - shift+tab, and shift+, ctrl+ or ctrl+shift+ with an arrow key
//
// Names and modifiers are written in lower case. A prompt with a key map
// that holds a name PTerm does not know, such as "escape" or "return",
// does not open: Show returns an error that names the key,
//
//	pterm: unknown key "escape" in key map
//
// so a typing mistake shows up in the first test run. A terminal sends the
// same byte for ctrl+m and enter, for ctrl+i and tab and for ctrl+[ and
// esc, so each pair is one key. A character bound to an action no longer
// reaches a filter or a text field.
func (k KeyMap) WithBinding(action Action, keys ...string) KeyMap {
	return KeyMap{bindings: k.bindings}
}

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
//
// While a [Flow] is open the mark of the prompt sits on the flow's rail.
//
// The zero Confirm is a prompt without a question and without a default.
type Confirm struct {
	out *Output
}

// NewConfirm returns a prompt with the given question and the answers
// "yes" and "no". It has no default answer: Enter alone does nothing, and
// on a static output Show returns [ErrNotInteractive]. Set one with
// [Confirm.WithDefault].
func NewConfirm(question string) Confirm {
	return Confirm{}
}

// WithDefault returns a copy of the prompt with a default answer. It is
// what Enter answers, and what [Confirm.Show] returns on a static output.
func (c Confirm) WithDefault(answer bool) Confirm {
	return c
}

// WithAnswers returns a copy of the prompt that words its two answers as
// yes and no, in the field and in the answered line. Their first letters
// become the keys that pick them, so they should differ. An empty word
// keeps its default.
//
//	pterm.NewConfirm("Overwrite acme.toml?").WithAnswers("overwrite", "keep")
func (c Confirm) WithAnswers(yes, no string) Confirm {
	return c
}

// WithEnterRequired returns a copy of the prompt in which the answer keys
// only select: the answer counts once the user submits it, by default with
// Enter. Use it before destructive actions. The default is false: pressing
// an answer key answers at once.
func (c Confirm) WithEnterRequired(on bool) Confirm {
	return c
}

// WithKeyMap returns a copy of the prompt that uses the key bindings k
// instead of those of its output.
func (c Confirm) WithKeyMap(k KeyMap) Confirm {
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
	return false, nil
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
	return false, nil
}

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
// The zero Continue is the pause [NewContinue] returns.
type Continue struct {
	out *Output
}

// NewContinue returns a pause with the text "Press enter to continue".
// For "press any key", see [Continue.WithAnyKey].
func NewContinue() Continue {
	return Continue{}
}

// WithText returns a copy of the pause that shows text instead of its
// default text. An empty text restores the default.
func (c Continue) WithText(text string) Continue {
	return c
}

// WithAnyKey returns a copy of the pause that goes on with any key when on
// is true, and whose default text reads "Press any key to continue". The
// key bound to [ActionCancel] still cancels and Ctrl+C still interrupts,
// so "any key" has those two exceptions. To go on after Esc as well,
// ignore [ErrCanceled]:
//
//	if err := pterm.NewContinue().WithAnyKey(true).Show(); err != nil && !errors.Is(err, pterm.ErrCanceled) {
//		return err
//	}
//
// The default is false: only the key bound to [ActionSubmit] goes on.
func (c Continue) WithAnyKey(on bool) Continue {
	return c
}

// WithKeyMap returns a copy of the pause that uses the key bindings k
// instead of those of its output. The key bound to [ActionSubmit] goes on.
func (c Continue) WithKeyMap(k KeyMap) Continue {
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
	return nil
}

// ShowContext is [Continue.Show] with a context. When ctx is done, the
// pause ends and ShowContext returns the cause of ctx, see
// [context.Cause]. The line it leaves reads "canceled" for a canceled
// context and "timed out" when the deadline passed; the error then is
// [context.DeadlineExceeded].
func (c Continue) ShowContext(ctx context.Context) error {
	return nil
}

// An Input asks for a line of text, or for several lines.
//
//	name, err := pterm.NewInput("Project name").WithDefault("demo").Show()
//
// The text field edits like a shell line: cursor keys, Home and End, word
// jumps and paste of any length. Control characters in the text, typed or
// pasted, are drawn in a visible form such as ^[ and never reach the
// terminal; the returned text holds them as they were entered.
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
// While a [Flow] is open the mark of the prompt sits on the flow's rail.
//
// The zero Input is a prompt without a question and without a default.
type Input struct {
	out *Output
}

// NewInput returns a prompt with the given question and an empty text
// field. It has no default answer: submitting the empty field returns "",
// and on a static output Show returns [ErrNotInteractive].
//
// Options turn it into a password field ([Input.WithSecret]) or a field
// for several lines ([Input.WithMultiline]), and check what was entered
// ([Input.WithValidate]).
func NewInput(question string) Input {
	return Input{}
}

// WithDefault returns a copy of the prompt with a default answer. The
// empty field shows it in the faint tone, submitting the empty field
// returns it, and it is what [Input.Show] returns on a static output.
//
// With [Input.WithSecret] the default is not shown: the empty field shows
// eight faint mask dots, and the answered line of a static output reads
// "✓ question  ••••••••  default".
func (i Input) WithDefault(answer string) Input {
	return i
}

// WithInitial returns a copy of the prompt whose field starts with text
// in it, ready to be edited: the way to let the user correct a value. It
// is not a default answer: the user can delete it and submit the empty
// field, and on a static output a prompt with only an initial text still
// returns [ErrNotInteractive].
func (i Input) WithInitial(text string) Input {
	return i
}

// WithPlaceholder returns a copy of the prompt that shows text in the faint
// tone while the field is empty, in place of the default answer. A
// placeholder is an example or a note, not an answer: submitting the empty
// field returns the default, or "" without one.
func (i Input) WithPlaceholder(text string) Input {
	return i
}

// WithSecret returns a copy of the prompt that masks what is typed when on
// is true, for passwords and tokens: one dot per character. The answered
// line always shows eight dots, so it does not give the length away. The
// default is false.
func (i Input) WithSecret(on bool) Input {
	return i
}

// WithMultiline returns a copy of the prompt that takes several lines when
// on is true. The key bound to [ActionNewline] starts a new line, by
// default Enter, and a key bound only to [ActionSubmit] finishes, by
// default ctrl+d; the prompt says which key that is. The answered line
// shows the first line and how many more there are. The default is false.
func (i Input) WithMultiline(on bool) Input {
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
//	pterm.NewInput("Project name").WithValidate(func(name string) error {
//		if name == "" {
//			return errors.New("a project needs a name")
//		}
//		return nil
//	})
func (i Input) WithValidate(fn func(answer string) error) Input {
	return i
}

// WithKeyMap returns a copy of the prompt that uses the key bindings k
// instead of those of its output.
func (i Input) WithKeyMap(k KeyMap) Input {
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
	return "", nil
}

// ShowContext is [Input.Show] with a context. When ctx is done, the prompt
// closes and ShowContext returns the cause of ctx, see [context.Cause].
// The line it leaves reads "canceled" for a canceled context and
// "timed out" when the deadline passed; the error then is
// [context.DeadlineExceeded].
func (i Input) ShowContext(ctx context.Context) (string, error) {
	return "", nil
}

// Number is the set of types a [NumberInput] can ask for: the integer and
// the floating-point types.
type Number interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 |
		~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 |
		~float32 | ~float64
}

// A NumberInput asks for a number and returns it as an N.
//
//	port, err := pterm.NewNumberInput[int]("Port").WithDefault(8080).WithRange(1, 65535).Show()
//
// The field takes only characters that can be part of an N, so an integer
// input has no decimal point. The keys bound to [ActionUp] and [ActionDown]
// change the value by one step. The empty field shows the default answer,
// or the range when there is no default.
//
// After the answer the prompt collapses into one line. What stays on the
// screen, two spaces between the question and what follows it:
//
//	✓ Port  8080                answered; the number as fmt.Sprint prints it
//	✓ Port  8080  default       static output with a default
//	▲ Port  canceled            Esc, Ctrl+C or a canceled context
//	▲ Port  timed out           the deadline of the context passed
//	(nothing)                   static output without a default, or the
//	                            input ended
//
// The zero NumberInput is a prompt without a question, a range or a
// default.
type NumberInput[N Number] struct {
	out *Output
	def N
}

// NewNumberInput returns a prompt with the given question that asks for a
// number of type N. Name the type when you call it, as in
// NewNumberInput[float64]("Ratio"). It has no default answer: the empty
// field cannot be submitted, and on a static output Show returns
// [ErrNotInteractive].
func NewNumberInput[N Number](question string) NumberInput[N] {
	return NumberInput[N]{}
}

// WithDefault returns a copy of the prompt with a default answer. The empty
// field shows it in the faint tone, submitting the empty field returns it,
// and it is what [NumberInput.Show] returns on a static output.
func (i NumberInput[N]) WithDefault(answer N) NumberInput[N] {
	return i
}

// WithPlaceholder returns a copy of the prompt that shows text in the faint
// tone while the field is empty, in place of the default answer or the
// range. Submitting the empty field still returns the default.
func (i NumberInput[N]) WithPlaceholder(text string) NumberInput[N] {
	return i
}

// WithRange returns a copy of the prompt that accepts only numbers from low
// to high, both included. A number outside the range cannot be submitted:
// the prompt says so under the question and stays open. A high below low
// removes the range.
func (i NumberInput[N]) WithRange(low, high N) NumberInput[N] {
	return i
}

// WithStep returns a copy of the prompt in which one press of the up or
// down key changes the value by step. The default is 1; a step of 0 or
// less restores it.
func (i NumberInput[N]) WithStep(step N) NumberInput[N] {
	return i
}

// WithValidate returns a copy of the prompt that checks the number with fn
// when the user submits it, after the range. If fn returns an error, the
// prompt shows its message under the question and stays open. fn gets the
// answer Show would return, which is the default when the field was
// submitted empty. A default answer returned on a static output is not
// checked. A nil fn removes the check.
//
//	pterm.NewNumberInput[int]("Replicas").WithValidate(func(n int) error {
//		if n%2 == 0 {
//			return errors.New("use an odd number of replicas")
//		}
//		return nil
//	})
func (i NumberInput[N]) WithValidate(fn func(answer N) error) NumberInput[N] {
	return i
}

// WithKeyMap returns a copy of the prompt that uses the key bindings k
// instead of those of its output.
func (i NumberInput[N]) WithKeyMap(k KeyMap) NumberInput[N] {
	return i
}

// WithOutput returns a copy of the prompt that asks on o instead of the
// default output. A nil o is the default output.
func (i NumberInput[N]) WithOutput(o *Output) NumberInput[N] {
	i.out = o
	return i
}

// Show asks the question and returns the number the user entered.
//
// On a static output Show does not ask and reads no input. With a default
// answer it prints the answered line, marked with the hint "default", and
// returns the default with a nil error. Without one it prints nothing and
// returns [ErrNotInteractive].
//
// On an interactive output Show returns [ErrCanceled] when the user
// dismisses the prompt, [ErrInterrupted] on Ctrl+C and [ErrInputClosed]
// when the input ends before an answer. With an error, the answer is the
// default if one is set and 0 otherwise.
//
// ErrCanceled and ErrInterrupted mean that the person left, and the prompt
// has printed its line: do not print them as an error, see [ErrCanceled].
func (i NumberInput[N]) Show() (N, error) {
	return i.def, nil
}

// ShowContext is [NumberInput.Show] with a context. When ctx is done, the
// prompt closes and ShowContext returns the cause of ctx, see
// [context.Cause]. The line it leaves reads "canceled" for a canceled
// context and "timed out" when the deadline passed; the error then is
// [context.DeadlineExceeded].
func (i NumberInput[N]) ShowContext(ctx context.Context) (N, error) {
	return i.def, nil
}
