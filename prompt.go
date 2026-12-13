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
	// [MultiSelect]. Default: space, which keeps ticking while the list
	// filters by typing, so the filter takes no space.
	ActionToggle

	// ActionSelectAll ticks every option of a [MultiSelect]. Default: a.
	// While the list filters by typing, see [MultiSelect.WithFilter], a
	// letter is text for the filter; bind another key then.
	ActionSelectAll

	// ActionSelectNone unticks every option of a [MultiSelect]. Default:
	// n, with the same limit as [ActionSelectAll]. Bound to the same key
	// as ActionSelectAll, that key unticks every option when all are
	// ticked and ticks all otherwise.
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

	// A flow that closes for a panic or for Fatal cancels the prompt and
	// waits for the line it leaves.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	ended := make(chan struct{})
	defer close(ended)

	// The question sits on the rail of an open flow, in the rhythm of the
	// flow.
	place := t.settle(pieceMark, func() {})

	t.track(place, func() {
		cancel()
		<-ended
	})

	cfg := prompt.Config{
		Writer:   t.sw,
		Terminal: t.set.writer(s.stream),
		Input:    t.shared.source(t.set.reader()),
		Reraise:  !t.set.noReraise,
		Final: func(e prompt.Ending) screen.Content {
			if t.set.quiet {
				return screen.Content{}
			}

			line := final(t.markCanvas(t.canvas()), e)

			// Output printed while the prompt was open may ask for a bare
			// piece of rail above the line the prompt leaves.
			if line.Mark != "" || line.Text != "" {
				t.settled(pieceMark, place, func() {})
			}

			return line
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
	// On the rail of a flow the mark takes the place of the rail.
	if cols > 0 && c.rail {
		avail = cols
	} else if cols > 0 {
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
