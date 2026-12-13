//nolint:revive // stub bodies leave their parameters unused; remove with the implementation
package pterm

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
