package pterm

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"

	"github.com/pterm/pterm/internal/input"
	"github.com/pterm/pterm/internal/prompt"
	"github.com/pterm/pterm/internal/screen"
)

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
// A typed character that cannot be part of an N is not taken. A paste is
// taken whole or not at all: one that does not keep the field a number,
// such as "1.5" for an integer or "1e3", is refused with the message of
// the field. Like every single-line field, the field drops one line break
// at the end of a paste.
//
// Ctrl+Z does not suspend the program while the prompt is open: the
// terminal is in raw mode, so the key sends no signal. The limits of every
// prompt are listed at [Confirm].
//
// The zero NumberInput is a prompt without a question, a range or a
// default.
type NumberInput[N Number] struct {
	asking

	question    string
	def         N
	hasDef      bool
	placeholder string
	low, high   N
	hasRange    bool
	step        N
	validate    func(answer N) error
}

// NewNumberInput returns a prompt with the given question that asks for a
// number of type N. Name the type when you call it, as in
// NewNumberInput[float64]("Ratio"). It has no default answer: the empty
// field cannot be submitted, and on a static output Show returns
// [ErrNotInteractive].
func NewNumberInput[N Number](question string) NumberInput[N] {
	return NumberInput[N]{question: question}
}

// WithDefault returns a copy of the prompt with a default answer. The empty
// field shows it in the faint tone, submitting the empty field returns it,
// and it is what [NumberInput.Show] returns on a static output.
func (i NumberInput[N]) WithDefault(answer N) NumberInput[N] {
	i.def, i.hasDef = answer, true
	return i
}

// WithPlaceholder returns a copy of the prompt that shows text in the faint
// tone while the field is empty, in place of the default answer or the
// range. Submitting the empty field still returns the default.
func (i NumberInput[N]) WithPlaceholder(text string) NumberInput[N] {
	i.placeholder = text
	return i
}

// WithRange returns a copy of the prompt that accepts only numbers from low
// to high, both included. A number outside the range cannot be submitted:
// the prompt says so under the question and stays open. A high below low
// removes the range.
func (i NumberInput[N]) WithRange(low, high N) NumberInput[N] {
	i.low, i.high, i.hasRange = low, high, high >= low
	return i
}

// WithStep returns a copy of the prompt in which one press of the up or
// down key changes the value by step. The default is 1; a step of 0 or
// less restores it.
func (i NumberInput[N]) WithStep(step N) NumberInput[N] {
	i.step = step
	return i
}

// WithValidate returns a copy of the prompt that checks the number with fn
// when the user submits it, after the range. If fn returns an error, the
// prompt shows its message under the question and stays open. fn gets the
// answer Show would return, which is the default when the field was
// submitted empty. A default answer returned on a static output is not
// checked. A nil fn removes the check. fn may take its time: as for
// [Input.WithValidate], the prompt keeps reading keys while it runs, and
// Ctrl+C, a signal or the end of the context end the prompt at once.
//
//	pterm.NewNumberInput[int]("Replicas").WithValidate(func(n int) error {
//		if n%2 == 0 {
//			return errors.New("use an odd number of replicas")
//		}
//		return nil
//	})
func (i NumberInput[N]) WithValidate(fn func(answer N) error) NumberInput[N] {
	i.validate = fn
	return i
}

// WithKeyMap returns a copy of the prompt that uses the key bindings k
// instead of those of its output.
func (i NumberInput[N]) WithKeyMap(k KeyMap) NumberInput[N] {
	i.keys, i.hasKeys = k, true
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
	return i.ShowContext(context.Background())
}

// ShowContext is [NumberInput.Show] with a context. When ctx is done, the
// prompt closes and ShowContext returns the cause of ctx, see
// [context.Cause]. The line it leaves reads "canceled" for a canceled
// context and "timed out" when the deadline passed; the error then is
// [context.DeadlineExceeded].
func (i NumberInput[N]) ShowContext(ctx context.Context) (N, error) {
	ctx = contextOf(ctx)

	s, err := i.open()
	if err != nil {
		return i.def, err
	}

	c := s.t.canvas()
	question := c.lk().cleanLine(i.question)

	if !s.t.live {
		if !i.hasDef {
			return 0, notInteractive(i.question)
		}

		s.static(answeredLine(c, question, fmt.Sprint(i.def), hintDefault))

		return i.def, nil
	}

	m := &numberModel[N]{cfg: i, s: s, c: c, question: question, field: newField(c, false)}

	switch {
	case i.placeholder != "":
		m.field.placeholder = c.lk().cleanLine(i.placeholder)
	case i.hasDef:
		m.field.placeholder = fmt.Sprint(i.def)
	case i.hasRange:
		m.field.placeholder = fmt.Sprint(i.low) + " to " + fmt.Sprint(i.high)
	}

	err = s.run(ctx, m, func(cv Canvas, e prompt.Ending) screen.Content {
		if e == prompt.Answered {
			return answeredLine(cv, question, m.shown, "")
		}

		return endLine(cv, question, e)
	})
	if err != nil {
		return i.def, err
	}

	return m.answer, nil
}

// numberModel is a NumberInput while it is open.
type numberModel[N Number] struct {
	cfg      NumberInput[N]
	s        session
	c        Canvas
	question string
	field    *field

	answer N

	// shown is the answer as the answered line shows it.
	shown string
}

func (m *numberModel[N]) Key(k input.Key) prompt.Step {
	keys := m.s.keys
	m.field.message = ""

	switch {
	case keys.is(ActionCancel, k):
		return prompt.Cancel
	case keys.is(ActionSubmit, k):
		answer, msg := m.check()
		if msg != "" {
			m.field.message = msg

			return prompt.Stay
		}

		m.answer, m.shown = answer, m.answerText(answer)

		return prompt.Submit

	case keys.is(ActionUp, k):
		m.stepBy(1)

		return prompt.Stay

	case keys.is(ActionDown, k):
		m.stepBy(-1)

		return prompt.Stay
	}

	if k.Text == "" {
		m.field.ed.Edit(k)

		return prompt.Stay
	}

	text := k.Text
	if k.Paste {
		text = pasted(text)
	}

	// The field only ever takes the ASCII characters of numbers, so a
	// cluster of the editor is a byte, and its cursor indexes the text.
	before, at := m.field.ed.Text(), m.field.ed.Cursor()

	switch {
	case partialNumber[N](before[:at] + text + before[at:]):
		m.field.ed.Insert(text)
	case k.Paste:
		m.field.message = m.wanted()
	}

	return prompt.Stay
}

func (m *numberModel[N]) View(size screen.Size) screen.Content {
	return m.field.view(m.s.t.onRail(), viewCols(m.s.t, size), size.Rows, m.question, "")
}

// answerText returns answer as the answered line shows it: a float with
// as many decimals as the field showed, so 0.30 stays 0.30.
func (m *numberModel[N]) answerText(answer N) string {
	text := m.field.ed.Text()
	if text == "" || !isFloat[N]() {
		return fmt.Sprint(answer)
	}

	return formatNumber(answer, fraction(text))
}

// check returns the answer of the field, or the message that says why it
// cannot be submitted.
func (m *numberModel[N]) check() (answer N, msg string) {
	cfg := m.cfg
	text := m.field.ed.Text()

	switch {
	case text == "" && cfg.hasDef:
		answer = cfg.def
	case text == "":
		return 0, m.wanted()
	default:
		n, err := parseNumber[N](text)
		if err != nil {
			return 0, m.wanted()
		}

		answer = n
	}

	if cfg.hasRange && (answer < cfg.low || answer > cfg.high) {
		return 0, m.wanted()
	}

	if cfg.validate != nil {
		if err := cfg.validate(answer); err != nil {
			return 0, messageOf(m.c, err)
		}
	}

	return answer, ""
}

// wanted returns the message for a field that holds no number the prompt
// takes: the range, or the numbers of type N up to 32 bits.
func (m *numberModel[N]) wanted() string {
	if m.cfg.hasRange {
		return "Enter a number from " + fmt.Sprint(m.cfg.low) + " to " + fmt.Sprint(m.cfg.high)
	}

	if isFloat[N]() {
		return "Enter a number"
	}

	// The limits of a 64-bit type are too long to help anyone.
	if bitsOf[N]() == 64 {
		return "Enter a whole number"
	}

	low, high := limits[N]()

	return "Enter a whole number from " + fmt.Sprint(low) + " to " + fmt.Sprint(high)
}

// stepBy changes the value of the field by one step up (dir 1) or down
// (dir -1). An empty field or one that holds no number starts from the
// default, or from 0 inside the range.
func (m *numberModel[N]) stepBy(dir int) {
	cfg := m.cfg

	step := cfg.step
	if step <= 0 {
		step = 1
	}

	text := m.field.ed.Text()

	value, err := parseNumber[N](text)
	if err != nil {
		value = 0
		if cfg.hasDef {
			value = cfg.def
		}
	}

	next := value + step
	if dir < 0 {
		next = value - step
	}

	// An integer that wraps around stays at the end it ran into.
	switch low, high := limits[N](); {
	case dir > 0 && next < value:
		next = high
	case dir < 0 && next > value:
		next = low
	}

	if cfg.hasRange {
		next = min(max(next, cfg.low), cfg.high)
	}

	m.field.ed.SetText(formatNumber(next, decimals(text, step)))
}

// decimals returns the digits behind the decimal point that a value
// stepped from text by step shows: as many as text or step have.
func decimals[N Number](text string, step N) int {
	if !isFloat[N]() {
		return 0
	}

	return max(fraction(text), fraction(strconv.FormatFloat(float64(step), 'f', -1, bitsOf[N]())))
}

// fraction returns the number of digits behind the decimal point of s.
func fraction(s string) int {
	if _, frac, ok := strings.Cut(s, "."); ok {
		return len(frac)
	}

	return 0
}

// formatNumber returns n as the field shows it, a float with dec digits
// behind the decimal point.
func formatNumber[N Number](n N, dec int) string {
	if isFloat[N]() {
		return strconv.FormatFloat(float64(n), 'f', dec, bitsOf[N]())
	}

	return fmt.Sprint(n)
}

// kindOf returns the kind of N.
func kindOf[N Number]() reflect.Kind {
	return reflect.TypeFor[N]().Kind()
}

// bitsOf returns the size of N in bits.
func bitsOf[N Number]() int {
	return reflect.TypeFor[N]().Bits()
}

// isFloat reports whether N is a floating-point type.
func isFloat[N Number]() bool {
	k := kindOf[N]()

	return k == reflect.Float32 || k == reflect.Float64
}

// isSigned reports whether N takes negative numbers.
func isSigned[N Number]() bool {
	switch kindOf[N]() {
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return false
	}

	return true
}

// limits returns the smallest and the largest value of N.
func limits[N Number]() (low, high N) {
	bits := bitsOf[N]()

	// The limits are variables: a constant that N cannot hold does not
	// compile for every N.
	var (
		maxFloat        = math.MaxFloat64
		maxInt   int64  = math.MaxInt64
		maxUint  uint64 = math.MaxUint64
	)

	switch {
	case isFloat[N]() && bits == 32:
		maxFloat = math.MaxFloat32

		return N(-maxFloat), N(maxFloat)

	case isFloat[N]():
		return N(-maxFloat), N(maxFloat)
	case isSigned[N]():
		high := maxInt >> (64 - bits)

		return N(-high - 1), N(high)
	}

	return 0, N(maxUint >> (64 - bits))
}

// errNotNumber is the error of text that is no number of the type asked.
var errNotNumber = errors.New("pterm: not a number")

// parseNumber returns text as an N.
func parseNumber[N Number](text string) (N, error) {
	bits := bitsOf[N]()

	switch {
	case isFloat[N]():
		f, err := strconv.ParseFloat(text, bits)
		if err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
			return 0, errNotNumber
		}

		return N(f), nil

	case isSigned[N]():
		n, err := strconv.ParseInt(text, 10, bits)
		if err != nil {
			return 0, errNotNumber
		}

		return N(n), nil
	}

	n, err := strconv.ParseUint(text, 10, bits)
	if err != nil {
		return 0, errNotNumber
	}

	return N(n), nil
}

// partialNumber reports whether text can still become a number of type N
// by typing more: digits, a minus sign in front for a signed type and one
// decimal point for a float.
func partialNumber[N Number](text string) bool {
	digits := strings.TrimPrefix(text, "-")
	if digits != text && !isSigned[N]() {
		return false
	}

	point := false

	for _, r := range digits {
		switch {
		case r >= '0' && r <= '9':
		case r == '.' && isFloat[N]() && !point:
			point = true
		default:
			return false
		}
	}

	return true
}
