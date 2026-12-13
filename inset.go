package pterm

import (
	"sync"

	"github.com/pterm/pterm/internal/screen"
)

// An Inset is a column of the terminal that everything printed while it is
// open stays in: printers, status lines, live printers and prompts. It
// centers output that would start at the left edge, here between the bars
// that stand for the edges of the terminal:
//
//	|                    Order 4711                    |
//	|                    ✓ Ground 36 g of Kenya AA     |
//	|                    ⠋ Heating water  3s           |
//
// The printers do not know about the inset. Call them as you would
// without one:
//
//	in := pterm.NewInset().WithWidth(60).Start()
//	defer in.Stop()
//	pterm.NewTable(rows).WithHeader(true).Render() // at most 60 columns
//	err := pterm.NewSpinner("Brewing").Run(brew)   // inside the column
//
// While the inset is open, every line on the terminal starts at the left
// edge of the column, and printers get the width of the column as theirs:
// a table shrinks, a paragraph wraps, a box fits. A line that is wider
// wraps at the right edge of the column. Content narrower than the column
// stands at its left edge; to center a block inside the column, put it in
// a [Stack] with [AlignCenter].
//
// The column is as wide as [Inset.WithWidth] says and never wider than
// the terminal. Where it is placed is up to [Inset.WithAlign]. When the
// terminal is resized, live printers and prompts move to the new place of
// the column; lines printed before stay where they are.
//
// The inset belongs to the terminal the output prints to, like the rail of
// a [Flow]: every output that prints there joins it, and so does output
// from other goroutines. Insets and flows nest in either order. A flow
// inside an inset draws its rail in the column; an inset inside a flow
// centers its column in the room behind the rail.
//
// Only an interactive terminal has columns. On a static output, in a pipe,
// a file, CI or under an AI agent, and where the width of the terminal is
// unknown, an inset changes nothing and the output starts at the left edge
// as always. PTERM_WIDTH and [Output.WithWidth] narrow the layout as
// usual, and the column is placed by the real width of the terminal.
//
// An inset has no lines of its own and no outcome, so it needs no context:
// Ctrl+C ends the program with the terminal in order. Vertical placement
// is up to the program: [Clear] and blank lines put content lower.
//
// The zero Inset is the inset that [NewInset] returns.
type Inset struct {
	out *Output

	width int

	// align is where the column stands, when aligned is set.
	align   Alignment
	aligned bool
}

// NewInset returns an inset of 80 columns in the middle of the terminal.
func NewInset() Inset {
	return Inset{}
}

// WithWidth returns a copy of the inset whose column is columns terminal
// columns wide, or as wide as the terminal if that is narrower. 0 is the
// default, 80 columns, the width that prose reads best at.
func (in Inset) WithWidth(columns int) Inset {
	in.width = max(columns, 0)

	return in
}

// WithAlign returns a copy of the inset whose column stands at the left,
// in the middle or at the right of the terminal. The default is
// [AlignCenter]. An inset at the left keeps output from getting wider
// than the column and moves nothing.
func (in Inset) WithAlign(alignment Alignment) Inset {
	if alignment < AlignLeft || alignment > AlignRight {
		return in
	}

	in.align, in.aligned = alignment, true

	return in
}

// WithOutput returns a copy of the inset that opens on o instead of the
// default output. A nil o is the default output. The column belongs to the
// terminal of o: what any output prints there stays in it.
func (in Inset) WithOutput(o *Output) Inset {
	in.out = o

	return in
}

// Start opens the column and returns its handle. Close it with
// [RunningInset.Stop]; a deferred Stop makes sure it closes.
func (in Inset) Start() *RunningInset {
	return &RunningInset{pop: in.open()}
}

// Run opens the column, calls fn and closes the column. It returns what fn
// returned. The column also closes when fn panics.
func (in Inset) Run(fn func() error) error {
	ri := in.Start()
	defer ri.Stop()

	if fn == nil {
		return nil
	}

	return fn()
}

// A RunningInset is the handle of an open [Inset]. Its methods are safe
// for concurrent use.
//
// The zero RunningInset is an inset that has closed: Stop does nothing.
// A handle must not be copied; pass the pointer.
type RunningInset struct {
	_ noCopy

	// pop closes the column, nil for an inset that never opened one.
	pop func()
}

// Stop closes the column: what is printed next starts at the left edge
// of the terminal again, and live printers that still run move there.
// Later calls do nothing.
func (ri *RunningInset) Stop() {
	if ri != nil && ri.pop != nil {
		ri.pop()
	}
}

// open puts the column on the terminals of the output and returns what
// closes it again, or nil where there is no column to show.
func (in Inset) open() func() {
	deco := screen.Decorator{Margins: in.margins}

	var (
		pops   []func()
		pushed []target
	)

	for _, s := range []stream{streamOut, streamErr} {
		t := in.out.target(s)
		if t.set.quiet || !t.live {
			continue
		}

		// Standard output and standard error of one terminal share a
		// screen and so the column.
		if len(pushed) > 0 && sameScreen(pushed[0].dest, t.dest) {
			continue
		}

		pops = append(pops, t.sw.Push(deco))
		pushed = append(pushed, t)
	}

	if len(pops) == 0 {
		return nil
	}

	return sync.OnceFunc(func() {
		for _, pop := range pops {
			pop()
		}
	})
}

// margins returns the blank columns in front of the column and behind it
// on a terminal of cols columns. The screen calls it again whenever the
// width changes.
func (in Inset) margins(cols int) (left, right int) {
	width := in.width
	if width == 0 {
		width = readingWidth
	}

	align := AlignCenter
	if in.aligned {
		align = in.align
	}

	free := max(cols-width, 0)
	left = offset(free, align)

	return left, free - left
}
