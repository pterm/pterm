//nolint:revive // stub bodies leave their parameters unused; remove with the implementation
package pterm

import (
	"context"
	"errors"

	"github.com/pterm/pterm/internal/prompt"
	"github.com/pterm/pterm/internal/screen"
)

// ErrNoOptions reports that a [Select] or a [MultiSelect] has nothing to
// ask: its list of options is empty, or every option is disabled. Show
// returns it on every output, interactive or static, and prints nothing.
var ErrNoOptions = errors.New("pterm: select has no options")

// A Select is a menu: it asks the user to pick one option from a list and
// returns the option itself, whatever its type.
//
//	env, err := pterm.NewSelect("Deploy to", []string{"staging", "production"}).Show()
//
// Options of a struct type need a label:
//
//	region, err := pterm.NewSelect("Region", regions).
//		WithOptionLabel(func(r Region) string { return r.Name }).
//		Show()
//
// The user moves with the arrow keys and submits with Enter. Typing
// searches: it filters the list by fuzzy match and underlines what
// matched, the best match first. Esc clears the filter text before it
// cancels. A list longer than the prompt is high scrolls, and the cursor
// stops at either end.
//
//	? Which region?  type to filter
//	  ❯ eu-central-1   Frankfurt   3 clusters
//	    eu-west-1      Ireland      1 cluster
//
//	  ↑↓ move · enter select · esc cancel
//
// Each option is one row: its label, a hint behind it and a detail behind
// the hint, see [Select.WithOptionHint] and [Select.WithOptionDetail].
// Labels, hints and details line up in columns three spaces apart, the
// details aligned right. Where the rows are wider than the terminal, the
// hint goes first, then the detail, and then the labels are cut. A label
// much wider than the others on the screen is cut before hint and detail
// go: they stay where they fit beside the median label. Control characters in a label, a
// hint or the filter text are drawn in a visible form such as ^[ and never
// reach the terminal; styles in a label stay.
//
// After the answer the prompt collapses into one line. What stays on the
// screen, two spaces between the question and what follows it:
//
//	✓ Which region?  eu-central-1            answered: the label of the option
//	✓ Which region?  eu-central-1  default   static output with a default
//	▲ Which region?  canceled                Esc, Ctrl+C or a canceled context
//	▲ Which region?  timed out               the deadline of the context passed
//	(nothing)                                static output without a default,
//	                                         or the input ended
//
// The answered line shows the label alone, without hint and detail. While
// a [Flow] is open the mark of the prompt sits on the flow's rail.
//
// # Options and their type
//
// T is comparable because the default answer is found among the options
// with ==. The comparison cannot panic: an option of an interface type
// whose value cannot be compared, such as a slice in an any, equals
// nothing. When the same option is in the list twice, the first one is
// meant.
//
// A struct of plain fields (strings, numbers, booleans, other such
// structs) is comparable and can be an option as it is; most option types
// need nothing special. For values that are not comparable, such as
// structs with slices, select among pointers to them or among their keys:
//
//	names := slices.Sorted(maps.Keys(builds))
//	name, err := pterm.NewSelect("Build", names).Show()
//	build := builds[name]
//
// The prompt calls the label function of an option when it first shows or
// filters it, so a list of 100,000 options opens at once.
//
// The zero Select has no question and no options.
type Select[T comparable] struct {
	asking
	choices[T]

	def      T
	hasDef   bool
	noFilter bool
}

// NewSelect returns a prompt with the given question that offers options,
// in order. Without [Select.WithOptionLabel] an option is shown as
// [fmt.Sprint] formats it. It has no default answer: the cursor starts on
// the first option, and on a static output Show returns
// [ErrNotInteractive].
//
// The prompt reads options when it is shown and does not copy them.
func NewSelect[T comparable](question string, options []T) Select[T] {
	return Select[T]{question: question, options: options}
}

// WithDefault returns a copy of the prompt with a default answer. The
// cursor starts on it, and it is what [Select.Show] returns on a static
// output. An answer that is not among the options, or is disabled, is no
// default: the prompt behaves as if none was set.
func (s Select[T]) WithDefault(answer T) Select[T] {
	s.def, s.hasDef = answer, true
	return s
}

// WithOptionLabel returns a copy of the prompt that shows each option as
// the text fn returns for it. A nil fn restores the default, the text
// [fmt.Sprint] gives.
func (s Select[T]) WithOptionLabel(fn func(option T) string) Select[T] {
	s.label = fn
	return s
}

// WithOptionHint returns a copy of the prompt that prints the text fn
// returns for an option in the faint tone behind its label. The hints of
// the options on the screen line up in a column. An empty string means no
// hint.
func (s Select[T]) WithOptionHint(fn func(option T) string) Select[T] {
	s.hint = fn
	return s
}

// WithOptionDetail returns a copy of the prompt that prints the text fn
// returns for an option behind its hint, such as a size or a count. The
// details of the options on the screen form a column aligned right, which
// stays longer than the hints when the terminal is narrow. An empty
// string means no detail.
func (s Select[T]) WithOptionDetail(fn func(option T) string) Select[T] {
	s.detail = fn
	return s
}

// WithOptionDisabled returns a copy of the prompt in which the options for
// which fn returns true are shown in the faint tone and cannot be picked:
// the cursor skips them. Say why in the hint of the option.
func (s Select[T]) WithOptionDisabled(fn func(option T) bool) Select[T] {
	s.disabled = fn
	return s
}

// WithOptionFilterText returns a copy of the prompt whose filter matches
// against the text fn returns for an option instead of against its label.
// Use it to find options by something that is not shown, such as the
// content of a file listed by name. The label then shows no underlined
// matches.
func (s Select[T]) WithOptionFilterText(fn func(option T) string) Select[T] {
	s.filterText = fn
	return s
}

// WithFilter returns a copy of the prompt with filtering by typing switched
// on or off. The default is on.
//
// The filter matches by fuzzy match and folds case, but it does not
// normalize Unicode: a precomposed character such as é does not match the
// same character written as e and a combining accent, nor the other way
// round.
func (s Select[T]) WithFilter(on bool) Select[T] {
	s.noFilter = !on
	return s
}

// WithPlaceholder returns a copy of the prompt that shows text in the faint
// tone in the filter field while it is empty. The default is "type to
// filter".
func (s Select[T]) WithPlaceholder(text string) Select[T] {
	s.placeholder = text
	return s
}

// WithMaxRows returns a copy of the prompt that shows at most rows options
// at a time and scrolls the rest, with a line that says how many more
// there are. The default is 7; a value of 0 or less restores it. The
// prompt never grows beyond the height of the terminal.
func (s Select[T]) WithMaxRows(rows int) Select[T] {
	s.maxRows = rows
	return s
}

// WithKeyMap returns a copy of the prompt that uses the key bindings k
// instead of those of its output. A character bound to an action, such as
// j and k for down and up, no longer reaches the filter: it moves the
// cursor and cannot be typed. The filter stays usable with every other
// character.
func (s Select[T]) WithKeyMap(k KeyMap) Select[T] {
	s.keys, s.hasKeys = k, true
	return s
}

// WithOutput returns a copy of the prompt that asks on o instead of the
// default output. A nil o is the default output.
func (s Select[T]) WithOutput(o *Output) Select[T] {
	s.out = o
	return s
}

// Show asks the question and returns the option the user picked.
//
// On a static output Show does not ask and reads no input. With a default
// answer it prints the answered line, marked with the hint "default", and
// returns the default with a nil error. Without one, or with a default
// that is not among the options or is disabled, it prints nothing and
// returns [ErrNotInteractive].
//
// On an interactive output Show returns [ErrCanceled] when the user
// dismisses the prompt, [ErrInterrupted] on Ctrl+C and [ErrInputClosed]
// when the input ends before an answer. With an error, the answer is the
// default if one is set and the zero value of T otherwise.
//
// ErrCanceled and ErrInterrupted mean that the person left, and the prompt
// has printed its line: do not print them as an error, see [ErrCanceled].
//
// A prompt without options, or with every option disabled, has nothing to
// ask: Show returns the zero value of T and [ErrNoOptions] on every
// output.
func (s Select[T]) Show() (T, error) {
	return s.ShowContext(context.Background())
}

// ShowContext is [Select.Show] with a context. When ctx is done, the
// prompt closes and ShowContext returns the cause of ctx, see
// [context.Cause]. The line it leaves reads "canceled" for a canceled
// context and "timed out" when the deadline passed; the error then is
// [context.DeadlineExceeded].
func (s Select[T]) ShowContext(ctx context.Context) (T, error) {
	ctx = contextOf(ctx)

	var zero T

	ses, err := s.open()
	if err != nil {
		return zero, err
	}

	c := ses.t.canvas()
	src := s.source(c)

	if src.enabled == 0 {
		return zero, ErrNoOptions
	}

	def := -1
	if s.hasDef {
		def = s.index(src, s.def)
	}

	fallback := zero
	if def >= 0 {
		fallback = s.options[def]
	}

	question := c.lk().cleanLine(s.question)

	if !ses.t.live {
		if def < 0 {
			return zero, notInteractiveError{question: s.question, unpickable: s.hasDef}
		}

		ses.static(answeredLine(c, question, src.entry(def).label, hintDefault))

		return fallback, nil
	}

	m := newMenu(ses, src, question, def)
	m.filtering = !s.noFilter
	m.maxRows = s.rows()

	m.placeholder = defaultPlaceholder
	if s.placeholder != "" {
		m.placeholder = c.lk().cleanLine(s.placeholder)
	}

	m.load()

	err = ses.run(ctx, m, func(cv Canvas, e prompt.Ending) screen.Content {
		if e == prompt.Answered {
			return answeredLine(cv, question, src.entry(m.answer).label, "")
		}

		return endLine(cv, question, e)
	})
	if err != nil {
		return fallback, err
	}

	return s.options[m.answer], nil
}

// A MultiSelect is a list of checkboxes: it asks the user to tick any
// number of options and returns the ticked options, whatever their type.
//
//	picked, err := pterm.NewMultiSelect("Clean up", caches).
//		WithOptionLabel(func(c Cache) string { return c.Name }).
//		WithDefault(caches). // all ticked to begin with
//		Show()
//
// The user moves with the arrow keys, ticks with Space, ticks all with a
// and none with n, and submits with Enter. Each row has a checkbox, and
// the line of the question counts the ticked options.
//
//	? Clean up  2 of 4 selected
//	  ❯ ◉ build cache     1.2 GB
//	    ◉ module cache    840 MB
//	    ○ test cache      12 MB
//
//	  ↑↓ move · space toggle · a all · n none · enter confirm
//
// After the answer the prompt collapses into one line. What stays on the
// screen, two spaces between the question and what follows it:
//
//	✓ Clean up  build cache, module cache    answered: the labels, joined by ", "
//	✓ Clean up  2 of 4 selected              answered, when the labels do not fit
//	✓ Clean up  none                         answered with nothing ticked
//	✓ Clean up  build cache  default         static output with a default
//	▲ Clean up  canceled                     Esc, Ctrl+C or a canceled context
//	▲ Clean up  timed out                    the deadline of the context passed
//	(nothing)                                static output without a default,
//	                                         or the input ended
//
// Options are matched as in a [Select], see "Options and their type"
// there.
//
// The zero MultiSelect has no question and no options.
type MultiSelect[T comparable] struct {
	out     *Output
	options []T
}

// NewMultiSelect returns a prompt with the given question that offers
// options, in order, with none ticked. Without
// [MultiSelect.WithOptionLabel] an option is shown as [fmt.Sprint] formats
// it. It has no default answer: on a static output Show returns
// [ErrNotInteractive]. [MultiSelect.WithDefault] preselects options.
//
// The prompt reads options when it is shown and does not copy them.
func NewMultiSelect[T comparable](question string, options []T) MultiSelect[T] {
	return MultiSelect[T]{options: options}
}

// WithDefault returns a copy of the prompt in which the given options start
// ticked: the preselected ones. They are also what [MultiSelect.Show]
// returns on a static output. An empty or nil slice is the default
// "nothing ticked", which makes the prompt answerable on a static output.
// Entries that are not among the options, or are disabled, are left out.
func (s MultiSelect[T]) WithDefault(answer []T) MultiSelect[T] {
	return s
}

// WithOptionLabel returns a copy of the prompt that shows each option as
// the text fn returns for it. A nil fn restores the default, the text
// [fmt.Sprint] gives.
func (s MultiSelect[T]) WithOptionLabel(fn func(option T) string) MultiSelect[T] {
	return s
}

// WithOptionHint returns a copy of the prompt that prints the text fn
// returns for an option in the faint tone behind its label. The hints of
// all options line up in a column. An empty string means no hint.
func (s MultiSelect[T]) WithOptionHint(fn func(option T) string) MultiSelect[T] {
	return s
}

// WithOptionDetail returns a copy of the prompt that prints the text fn
// returns for an option at the right edge of its row, such as a size or a
// count. An empty string means no detail.
func (s MultiSelect[T]) WithOptionDetail(fn func(option T) string) MultiSelect[T] {
	return s
}

// WithOptionDisabled returns a copy of the prompt in which the options for
// which fn returns true are shown in the faint tone and cannot be ticked:
// the cursor skips them. Say why in the hint of the option.
func (s MultiSelect[T]) WithOptionDisabled(fn func(option T) bool) MultiSelect[T] {
	return s
}

// WithOptionFilterText returns a copy of the prompt whose filter matches
// against the text fn returns for an option instead of against its label.
// It has an effect only with [MultiSelect.WithFilter].
func (s MultiSelect[T]) WithOptionFilterText(fn func(option T) string) MultiSelect[T] {
	return s
}

// WithFilter returns a copy of the prompt that filters its list by typing,
// as a [Select] does, when on is true. The default is false, which leaves
// the letters free for the keys a and n. With the filter on, a letter is
// text for the filter: bind [ActionSelectAll] and [ActionSelectNone] to
// other keys if the prompt should keep them.
func (s MultiSelect[T]) WithFilter(on bool) MultiSelect[T] {
	return s
}

// WithPlaceholder returns a copy of the prompt that shows text in the faint
// tone in the filter field while it is empty. The default is "type to
// filter". It has an effect only with [MultiSelect.WithFilter].
func (s MultiSelect[T]) WithPlaceholder(text string) MultiSelect[T] {
	return s
}

// WithMaxRows returns a copy of the prompt that shows at most rows options
// at a time and scrolls the rest, with a line that says how many more
// there are. The default is 7; a value of 0 or less restores it. The
// prompt never grows beyond the height of the terminal.
func (s MultiSelect[T]) WithMaxRows(rows int) MultiSelect[T] {
	return s
}

// WithValidate returns a copy of the prompt that checks the ticked options
// with fn when the user submits. If fn returns an error, the prompt shows
// its message under the question and stays open. A default answer returned
// on a static output is not checked. A nil fn removes the check.
//
//	pterm.NewMultiSelect("Approvers", people).WithValidate(func(picked []string) error {
//		if len(picked) < 2 {
//			return errors.New("pick at least two approvers")
//		}
//		return nil
//	})
func (s MultiSelect[T]) WithValidate(fn func(answer []T) error) MultiSelect[T] {
	return s
}

// WithKeyMap returns a copy of the prompt that uses the key bindings k
// instead of those of its output. With [MultiSelect.WithFilter] on, a
// character bound to an action no longer reaches the filter.
func (s MultiSelect[T]) WithKeyMap(k KeyMap) MultiSelect[T] {
	return s
}

// WithOutput returns a copy of the prompt that asks on o instead of the
// default output. A nil o is the default output.
func (s MultiSelect[T]) WithOutput(o *Output) MultiSelect[T] {
	s.out = o
	return s
}

// Show asks the question and returns the options the user ticked, in the
// order of the list. The result is empty when nothing is ticked.
//
// On a static output Show does not ask and reads no input. With a default
// answer it prints the answered line, marked with the hint "default", and
// returns the default with a nil error. Without one it prints nothing and
// returns [ErrNotInteractive].
//
// On an interactive output Show returns [ErrCanceled] when the user
// dismisses the prompt, [ErrInterrupted] on Ctrl+C and [ErrInputClosed]
// when the input ends before an answer. With an error, the answer is the
// default if one is set and nil otherwise.
//
// ErrCanceled and ErrInterrupted mean that the person left, and the prompt
// has printed its line: do not print them as an error, see [ErrCanceled].
//
// A prompt without options, or with every option disabled, has nothing to
// ask: Show returns nil and the error "pterm: select has no options" on
// every output.
func (s MultiSelect[T]) Show() ([]T, error) {
	return nil, nil
}

// ShowContext is [MultiSelect.Show] with a context. When ctx is done, the
// prompt closes and ShowContext returns the cause of ctx, see
// [context.Cause]. The line it leaves reads "canceled" for a canceled
// context and "timed out" when the deadline passed; the error then is
// [context.DeadlineExceeded].
func (s MultiSelect[T]) ShowContext(ctx context.Context) ([]T, error) {
	return nil, nil
}
