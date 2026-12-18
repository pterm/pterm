package pterm

import (
	"context"
	"slices"
	"strings"

	"github.com/pterm/pterm/internal/chart"
	"github.com/pterm/pterm/internal/prompt"
	"github.com/pterm/pterm/internal/screen"
)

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
//	? Clean up  2 of 3 selected
//	  ❯ ◉ build cache    1.2 GB
//	    ◉ module cache   840 MB
//	    ○ test cache      12 MB
//
//	  ↑↓ move · space toggle · a all · n none · enter confirm · esc cancel
//
// Rows, hints, details, disabled options and scrolling work as in a
// [Select].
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
	asking
	choices[T]

	def      []T
	hasDef   bool
	filter   bool
	validate func(answer []T) error
}

// NewMultiSelect returns a prompt with the given question that offers
// options, in order, with none ticked. Without
// [MultiSelect.WithOptionLabel] an option is shown as [fmt.Sprint] formats
// it. It has no default answer: on a static output Show returns
// [ErrNotInteractive]. [MultiSelect.WithDefault] preselects options.
//
// The prompt reads options when it is shown and does not copy them.
func NewMultiSelect[T comparable](question string, options []T) MultiSelect[T] {
	return MultiSelect[T]{question: question, options: options}
}

// WithDefault returns a copy of the prompt in which the given options start
// ticked: the preselected ones. They are also what [MultiSelect.Show]
// returns on a static output. An empty or nil slice is the default
// "nothing ticked", which makes the prompt answerable on a static output.
// Entries that are not among the options, or are disabled, are left out.
func (s MultiSelect[T]) WithDefault(answer []T) MultiSelect[T] {
	s.def, s.hasDef = slices.Clone(answer), true
	return s
}

// WithOptionLabel returns a copy of the prompt that shows each option as
// the text fn returns for it. A nil fn restores the default, the text
// [fmt.Sprint] gives.
func (s MultiSelect[T]) WithOptionLabel(fn func(option T) string) MultiSelect[T] {
	s.label = fn
	return s
}

// WithOptionHint returns a copy of the prompt that prints the text fn
// returns for an option in the faint tone behind its label. The hints of
// the options on the screen line up in a column. An empty string means no
// hint.
func (s MultiSelect[T]) WithOptionHint(fn func(option T) string) MultiSelect[T] {
	s.hint = fn
	return s
}

// WithOptionDetail returns a copy of the prompt that prints the text fn
// returns for an option behind its hint, such as a size or a count. The
// details of the options on the screen form a column aligned right, which
// stays longer than the hints when the terminal is narrow. An empty
// string means no detail.
func (s MultiSelect[T]) WithOptionDetail(fn func(option T) string) MultiSelect[T] {
	s.detail = fn
	return s
}

// WithOptionDisabled returns a copy of the prompt in which the options for
// which fn returns true are shown in the faint tone and cannot be ticked:
// the cursor skips them. Say why in the hint of the option.
func (s MultiSelect[T]) WithOptionDisabled(fn func(option T) bool) MultiSelect[T] {
	s.disabled = fn
	return s
}

// WithOptionFilterText returns a copy of the prompt whose filter matches
// against the text fn returns for an option instead of against its label.
// It has an effect only with [MultiSelect.WithFilter].
func (s MultiSelect[T]) WithOptionFilterText(fn func(option T) string) MultiSelect[T] {
	s.filterText = fn
	return s
}

// WithFilter returns a copy of the prompt that filters its list by typing,
// as a [Select] does, when on is true. The default is false, which leaves
// the letters free for the keys a and n. With the filter on, a letter is
// text for the filter: bind [ActionSelectAll] and [ActionSelectNone] to
// other keys if the prompt should keep them. Those two then tick and
// untick the options the filter lets through, and the line of the
// question counts the matches as well.
//
// Space still ticks while the list filters, so the text of the filter
// cannot hold a space. Fuzzy matching rarely needs one: ob finds
// "go build". For labels that do, move the toggle to another key with
// WithBinding(ActionToggle, "tab") on the key map.
//
// The filter folds case, but it does not normalize Unicode: a precomposed
// character such as é does not match the same character written as e and
// a combining accent, nor the other way round.
func (s MultiSelect[T]) WithFilter(on bool) MultiSelect[T] {
	s.filter = on
	return s
}

// WithPlaceholder returns a copy of the prompt that shows text in the faint
// tone in the filter field while it is empty. The default is "type to
// filter". It has an effect only with [MultiSelect.WithFilter].
func (s MultiSelect[T]) WithPlaceholder(text string) MultiSelect[T] {
	s.placeholder = text
	return s
}

// WithMaxRows returns a copy of the prompt that shows at most rows options
// at a time and scrolls the rest, with a line that says how many more
// there are. The default is 7; a value of 0 or less restores it. The
// prompt never grows beyond the height of the terminal.
func (s MultiSelect[T]) WithMaxRows(rows int) MultiSelect[T] {
	s.maxRows = rows
	return s
}

// WithValidate returns a copy of the prompt that checks the ticked options
// with fn when the user submits. If fn returns an error, the prompt shows
// its message under the question and stays open. A default answer returned
// on a static output is not checked. A nil fn removes the check. A check
// is how a prompt asks for a least or a most number of options:
//
//	pterm.NewMultiSelect("Approvers", people).WithValidate(func(picked []string) error {
//		if len(picked) < 2 {
//			return errors.New("pick at least two approvers")
//		}
//		return nil
//	})
func (s MultiSelect[T]) WithValidate(fn func(answer []T) error) MultiSelect[T] {
	s.validate = fn
	return s
}

// WithKeyMap returns a copy of the prompt that uses the key bindings k
// instead of those of its output. With [MultiSelect.WithFilter] on, a
// character bound to an action no longer reaches the filter.
func (s MultiSelect[T]) WithKeyMap(k KeyMap) MultiSelect[T] {
	s.keys, s.hasKeys = k, true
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
// ask: Show returns nil and [ErrNoOptions] on every output.
func (s MultiSelect[T]) Show() ([]T, error) {
	return s.ShowContext(context.Background())
}

// ShowContext is [MultiSelect.Show] with a context. When ctx is done, the
// prompt closes and ShowContext returns the cause of ctx, see
// [context.Cause]. The line it leaves reads "canceled" for a canceled
// context and "timed out" when the deadline passed; the error then is
// [context.DeadlineExceeded].
func (s MultiSelect[T]) ShowContext(ctx context.Context) ([]T, error) {
	ctx = contextOf(ctx)

	ses, err := s.open()
	if err != nil {
		return nil, err
	}

	c := ses.t.canvas()
	src := s.source(c)

	if src.enabled == 0 {
		return nil, ErrNoOptions
	}

	ticked := s.preselected(src)

	var fallback []T
	if s.hasDef {
		fallback = s.picked(ticked)
	}

	question := c.lk().cleanLine(s.question)

	if !ses.t.live {
		if !s.hasDef {
			return nil, notInteractive(s.question)
		}

		ses.static(answeredLine(c, question, tickedAnswer(c, src, question, indices(ticked), hintDefault), hintDefault))

		return fallback, nil
	}

	m := newMenu(ses, src, question, -1)
	m.multi = true
	m.filtering = s.filter
	m.maxRows = s.rows()
	m.ticked = ticked

	for _, on := range ticked {
		if on {
			m.nticked++
		}
	}

	m.placeholder = defaultPlaceholder
	if s.placeholder != "" {
		m.placeholder = c.lk().cleanLine(s.placeholder)
	}

	if s.validate != nil {
		m.validate = func() error { return s.validate(s.picked(m.ticked)) }
	}

	m.load()

	err = ses.run(ctx, m, func(cv Canvas, e prompt.Ending) screen.Content {
		if e == prompt.Answered {
			return answeredLine(cv, question, tickedAnswer(cv, src, question, indices(m.ticked), ""), "")
		}

		return endLine(cv, question, e)
	})
	if err != nil {
		return fallback, err
	}

	return s.picked(m.ticked), nil
}

// preselected returns which options the default ticks: those it holds that
// are not disabled.
func (s MultiSelect[T]) preselected(src *source) []bool {
	ticked := make([]bool, len(s.options))

	if len(s.def) == 0 {
		return ticked
	}

	// Only safe values go into the map or look it up: hashing an interface
	// that holds a slice panics like comparing it.
	want := make(map[T]bool, len(s.def))

	for _, d := range s.def {
		if safe(d) {
			want[d] = true
		}
	}

	// Of an option that is in the list twice, the first one is meant.
	for i, o := range s.options {
		if safe(o) && want[o] {
			ticked[i] = !src.off[i]

			delete(want, o)
		}
	}

	return ticked
}

// picked returns the ticked options, in the order of the list. It is
// empty, not nil, when nothing is ticked.
func (s MultiSelect[T]) picked(ticked []bool) []T {
	answer := []T{}

	for i, on := range ticked {
		if on {
			answer = append(answer, s.options[i])
		}
	}

	return answer
}

// indices returns the indices of the ticked options.
func indices(ticked []bool) []int {
	var out []int

	for i, on := range ticked {
		if on {
			out = append(out, i)
		}
	}

	return out
}

// labels returns the labels of the options at indices, joined by ", " for
// the answered line.
func (s *source) labels(indices []int) string {
	parts := make([]string, len(indices))
	for k, i := range indices {
		parts[k] = s.entry(i).label
	}

	return strings.Join(parts, ", ")
}

// tickedAnswer lays out the answer of a MultiSelect for its line: the
// labels of the ticked options, or how many there are where the labels do
// not fit, or none.
func tickedAnswer(c Canvas, src *source, question string, ticked []int, hint string) string {
	if len(ticked) == 0 {
		return "none"
	}

	answer := src.labels(ticked)

	if width := c.Width(); width > 0 {
		used := c.Cells(questionMark(c)) + c.Cells(joinGap(question, answer, hint))
		if used > width {
			answer = chart.Thousands(int64(len(ticked))) + " of " + chart.Thousands(int64(src.n)) + " selected"
		}
	}

	return answer
}
