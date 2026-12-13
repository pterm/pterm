//nolint:revive // stub bodies leave their parameters unused; remove with the implementation
package pterm

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/pterm/pterm/internal/input"
	"github.com/pterm/pterm/internal/prompt"
	"github.com/pterm/pterm/internal/screen"
)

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
	//
	// A terminal sends Esc as the first byte of the sequences of other
	// keys too, so a lone Esc counts once 50 milliseconds pass without
	// more input. Esc followed by another key within that time is alt and
	// that key.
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

	actionCount
)

// actionNames are the names of the actions as [Action.String] returns them.
var actionNames = [actionCount]string{
	ActionSubmit:     "submit",
	ActionCancel:     "cancel",
	ActionUp:         "up",
	ActionDown:       "down",
	ActionPageUp:     "page_up",
	ActionPageDown:   "page_down",
	ActionToggle:     "toggle",
	ActionSelectAll:  "select_all",
	ActionSelectNone: "select_none",
	ActionNewline:    "newline",
}

// defaultBindings are the keys of each action in the zero [KeyMap].
var defaultBindings = [actionCount][]string{
	ActionSubmit:     {"enter", "ctrl+d"},
	ActionCancel:     {"esc"},
	ActionUp:         {"up"},
	ActionDown:       {"down"},
	ActionPageUp:     {"pgup"},
	ActionPageDown:   {"pgdown"},
	ActionToggle:     {"space"},
	ActionSelectAll:  {"a"},
	ActionSelectNone: {"n"},
	ActionNewline:    {"enter"},
}

// String returns the name of the constant in lower case, such as "submit",
// and a text like Action(42) for a value that is none of them.
func (a Action) String() string {
	if a > 0 && a < actionCount {
		return actionNames[a]
	}

	return fmt.Sprintf("Action(%d)", int(a))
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
// so a typing mistake shows up in the first test run. So does ctrl+c,
// which always interrupts. A terminal sends the same byte for ctrl+m and
// enter, for ctrl+i and tab and for ctrl+[ and esc, so each pair is one
// key. Ctrl+j is enter as well: it is the line feed that a terminal
// passes on for an enter typed before the prompt opened. A character bound to an action no longer
// reaches a filter or a text field.
func (k KeyMap) WithBinding(action Action, keys ...string) KeyMap {
	if action <= 0 || action >= actionCount {
		return k
	}

	bindings := make(map[Action][]string, len(k.bindings)+1)
	maps.Copy(bindings, k.bindings)

	bindings[action] = append([]string{}, keys...)

	return KeyMap{bindings: bindings}
}

// keys returns the keys bound to action.
func (k KeyMap) keys(action Action) []string {
	if bound, ok := k.bindings[action]; ok {
		return bound
	}

	if action <= 0 || action >= actionCount {
		return nil
	}

	return defaultBindings[action]
}

// is reports whether the key press triggers action. A paste never does.
func (k KeyMap) is(action Action, key input.Key) bool {
	if key.Paste || key.Name == "" {
		return false
	}

	for _, name := range k.keys(action) {
		if sameKey(name, key.Name) {
			return true
		}
	}

	return false
}

// check returns the error for the first key name of the map that PTerm
// does not know or that cannot be bound, or nil.
func (k KeyMap) check() error {
	for a := ActionSubmit; a < actionCount; a++ {
		for _, name := range k.keys(a) {
			if name == input.Interrupt {
				return fmt.Errorf("pterm: key %q in key map cannot be bound, it always interrupts", name)
			}

			if !input.ValidName(name) && !input.ValidName(canonical(name)) {
				return fmt.Errorf("pterm: unknown key %q in key map", name)
			}
		}
	}

	return nil
}

// sameKey reports whether the key map names a and b stand for one key.
func sameKey(a, b string) bool {
	return canonical(a) == canonical(b)
}

// canonical returns the name of the key that the terminal sends for name:
// ctrl+m is enter, ctrl+i is tab, ctrl+h is backspace and ctrl+[ is esc.
// Ctrl+j, the line feed, is enter too: keys typed before raw mode was on
// arrive as the terminal's line discipline left them, with "\n" for enter.
func canonical(name string) string {
	alt, rest := "", name
	if r, ok := strings.CutPrefix(name, "alt+"); ok {
		alt, rest = "alt+", r
	}

	switch rest {
	case "ctrl+m", "ctrl+j":
		rest = "enter"
	case "ctrl+i":
		rest = "tab"
	case "ctrl+h":
		rest = "backspace"
	case "ctrl+[":
		rest = "esc"
	}

	return alt + rest
}

// asking is what every prompt carries besides its own options: where it
// asks and with which keys.
type asking struct {
	out     *Output
	keys    KeyMap
	hasKeys bool
}

// keyMap returns the bindings the prompt uses: its own, or those of the
// output it asks on.
func (a asking) keyMap(t target) KeyMap {
	if a.hasKeys {
		return a.keys
	}

	return t.set.keys
}

// session is one prompt about to be shown: the target it asks on and the
// bindings it uses.
type session struct {
	t      target
	stream stream
	keys   KeyMap
}

// open resolves where the prompt asks. It fails for a key map with a name
// PTerm does not know.
func (a asking) open() (session, error) {
	st := a.out.liveStream()
	t := a.out.target(st)

	keys := a.keyMap(t)
	if err := keys.check(); err != nil {
		return session{}, err
	}

	return session{t: t, stream: st, keys: keys}, nil
}

// static prints the line of a prompt that a static output answers with
// its default. A quiet output prints nothing.
func (s session) static(line screen.Content) {
	if s.t.set.quiet {
		return
	}

	s.t.entry(line)
}

// run shows m until it ends and returns the error for the ending. final
// lays out the line that stays.
func (s session) run(ctx context.Context, m prompt.Model, final func(c Canvas, e prompt.Ending) screen.Content) error {
	t := s.t

	t.shared.live.Add(1)
	defer t.shared.live.Add(-1)

	cfg := prompt.Config{
		Writer:   t.sw,
		Terminal: t.set.writer(s.stream),
		Input:    t.shared.source(t.set.reader()),
		Reraise:  !t.set.noReraise,
		Final: func(e prompt.Ending) screen.Content {
			if t.set.quiet {
				return screen.Content{}
			}

			return final(t.canvas(), e)
		},
	}

	return endingErr(ctx, prompt.Run(ctx, cfg, m))
}

// endingErr returns what Show returns for a prompt that ended with e.
func endingErr(ctx context.Context, e prompt.Ending) error {
	switch e {
	case prompt.Answered:
		return nil
	case prompt.Canceled:
		return ErrCanceled
	case prompt.Interrupted:
		return ErrInterrupted
	case prompt.Done, prompt.TimedOut:
		return context.Cause(ctx)
	}

	return ErrInputClosed
}

// notInteractive returns the error of a prompt that cannot ask and has no
// default answer.
func notInteractive(question string) error {
	return notInteractiveError{question: question}
}

// notInteractiveError is [ErrNotInteractive] with the question that could
// not be asked. It matches ErrNotInteractive without wrapping it, so an
// error block shows its one line and no cause behind it.
type notInteractiveError struct {
	question string

	// unpickable says that the prompt has a default that is no answer it
	// could give.
	unpickable bool
}

func (e notInteractiveError) Error() string {
	if e.unpickable {
		return fmt.Sprintf("pterm: not interactive: the default of %q is not among the options that can be picked", e.question)
	}

	return fmt.Sprintf("pterm: not interactive: %q has no default answer, set one with WithDefault", e.question)
}

func (e notInteractiveError) Is(target error) bool {
	return target == ErrNotInteractive
}

// contextOf returns ctx, or the background context for a nil one.
func contextOf(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}

	return ctx
}

// The words a prompt leaves behind.
const (
	hintCanceled = "canceled"
	hintTimedOut = "timed out"
	hintDefault  = "default"
)

// joinGap returns the parts that are not empty, joined by the hint gap.
func joinGap(parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), hintGap)
}

// endLine lays out what a prompt leaves for an ending other than an
// answer: the warning line that says why it closed, or nothing.
func endLine(c Canvas, text string, e prompt.Ending) screen.Content {
	switch e {
	case prompt.Canceled, prompt.Interrupted, prompt.Done:
		return markLine(c, c.Glyph(GlyphWarning), ToneWarning, true, text, hintCanceled)
	case prompt.TimedOut:
		return markLine(c, c.Glyph(GlyphWarning), ToneWarning, true, text, hintTimedOut)
	}

	return screen.Content{}
}

// answeredLine lays out the line of an answered prompt: the success mark,
// the question, the answer in the accent tone and an optional hint.
func answeredLine(c Canvas, question, answer, hint string) screen.Content {
	if answer != "" {
		answer = c.Sprint(ToneAccent, answer)
	}

	return markLine(c, c.Glyph(GlyphSuccess), ToneSuccess, false, joinGap(question, answer), hint)
}

// questionMark returns the mark of an open prompt, with its space.
func questionMark(c Canvas) string {
	return c.SprintStyle(Style{fg: TonePrimary, bold: true}, c.Glyph(GlyphQuestion)) + " "
}

// minField is the least room a field keeps on the line of its question
// before the question is cut.
const minField = 10

// viewCols returns the width an open prompt lays out for: the width the
// screen gives it, but no more than a layout width that is pinned below.
func viewCols(t target, size screen.Size) int {
	cols := size.Cols
	if pinned := t.pinned; pinned > 0 && (cols == 0 || pinned < cols) {
		cols = pinned
	}

	return cols
}

// head lays out the first line of an open prompt up to its field: the
// question in bold and the gap behind it. room is the width left for the
// field behind the head, 0 when the width is unknown; avail is the width
// of the line behind the mark. A long question is cut so that the field
// keeps some room.
func head(c Canvas, cols int, question string) (line string, room, avail int) {
	if cols > 0 {
		avail = max(cols-c.Cells(questionMark(c)), 1)
	}

	gap := ""
	if question != "" {
		gap = hintGap
	}

	if avail > 0 {
		keep := avail - c.Cells(gap) - min(minField, avail/2)
		question = c.Truncate(question, max(keep, 1))
		room = max(avail-c.Cells(question)-c.Cells(gap), 1)
	}

	return c.SprintStyle(Style{bold: true}, question) + gap, room, avail
}

// fitLines cuts every line of text that is wider than width cells. A width
// of 0 cuts nothing.
func fitLines(c Canvas, text string, width int) string {
	if width <= 0 {
		return text
	}

	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = clip(c, line, width)
	}

	return strings.Join(lines, "\n")
}

// cursorAt returns the cell of the cursor in line of the text of a prompt,
// kept inside a line of width cells. A width of 0 keeps it anywhere.
func cursorAt(line, col, width int) *screen.Cell {
	if width > 0 {
		col = min(col, width-1)
	}

	return &screen.Cell{Line: line, Col: max(col, 0)}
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
