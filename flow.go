package pterm

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/pterm/pterm/internal/layout"
	"github.com/pterm/pterm/internal/screen"
)

// A Flow tells a run from top to bottom along a rail, from a start line to
// an end line that states the outcome: the steps of a deploy, a wizard, an
// installer.
//
//	┌ Deploy api  production
//	│
//	✓ Built image  42s
//	│
//	│ Plan
//	│ CHANGE     FROM    TO
//	│ ─────────────────────────
//	│ version    1.4.1   1.4.2
//	│
//	✓ Deploy api to production?  yes
//	● Rolling out  2 of 5 replicas
//	│
//	└ Deployed api 1.4.2  2m 9s
//
// A flow needs no API of its own for what happens inside it. While a flow
// is open on an output, everything printed through that output joins the
// rail. The printers do not know about the flow. Call them as you would
// without one:
//
//	err := pterm.NewFlow("Deploy api").WithHint("production").Run(func() error {
//		if err := pterm.NewSpinner("Building image").Run(build); err != nil {
//			return err
//		}
//		pterm.NewSection("Plan", pterm.NewTable(plan).WithHeader(true)).Render()
//		ok, err := pterm.NewConfirm("Deploy api to production?").Show()
//		if err != nil {
//			return err // Esc ends the flow as canceled
//		}
//		if !ok {
//			return pterm.ErrCanceled // so does a "no"
//		}
//		return pterm.NewSpinner("Rolling out").Run(rollOut)
//	})
//
// What joins the rail, and how:
//
//   - A line that starts with a mark puts the mark on the rail: a status
//     line, a running or finished [Spinner] or [Progress], the question of
//     a prompt and its answered line.
//   - Everything else stands behind the rail and gets the width that is
//     left, two columns less: tables, key-value lists, boxes, callouts,
//     error blocks, charts, paragraphs, the options of an open prompt.
//   - A [Section] is a heading behind the rail and does not indent its
//     content: the rail is the structure.
//   - The flow sets the blank lines: one bare piece of rail after the start
//     line, before the end line, before a heading and around every block.
//     Consecutive status lines stay together.
//
// The rail belongs to the destination, the terminal, file or pipe the
// flow prints to, and not to the output or the goroutine: every output
// that prints there joins it, outputs derived from the flow's output with
// the With methods as well as outputs made with [New] for the same
// terminal, and so does output from other goroutines. Standard output and
// standard error count as one destination when they go to the same
// terminal, file or pipe. Content inside a container is not affected: a
// status line in a [Box] stays inside the box.
//
// Flows nest: a flow started while another is open on the same
// destination draws its own rail behind the outer one, two columns further
// right, and ends without closing the outer flow. That holds for a flow
// that another output or goroutine starts as well. A flow that closes
// while flows inside it are still open closes them first, as
// [RunningFlow.Stop] does. A flow is not a [Viewer], so it cannot be the
// content of a [Section] or a [Box].
//
// A flow has three endings, and its end line names the outcome in words,
// so that it reads the same without colors. The end lines of the flow
// "Deploy api", with what leads to them:
//
//	└ Deploy api done  2m 9s           Success, or Run returned nil
//	└ Deployed api 1.4.2  2m 9s        the same with WithSuccessText
//	└ Deploy api failed  2m 9s         Fail, or Run returned an error
//	└ Deploy failed  2m 9s             the same with WithFailText
//	└ Canceled  2m 9s                  Cancel, a canceled prompt or context
//	└ Timed out  2m 9s                 the deadline of the context passed
//	└ Interrupted  2m 9s               Ctrl+C or a signal ended the program
//	└                                  Stop: the bare end of the rail
//
// Success is drawn in the success tone, failure in the danger tone,
// canceled, timed out and interrupted in the warning tone. The hint is the
// time the flow took, if that was a second or more, or what
// [RunningFlow.SetHint] set.
//
// Ctrl+C and a signal that ends programs, such as SIGINT or SIGTERM, close
// the open flows with the end line "Interrupted" before the program ends,
// below the lines of the live printers and prompts that they end, so that
// the program ends below a closed rail. That holds while no live printer
// runs as well: an open flow handles these signals. A program that handles
// them itself, see [Output.WithSignalReraise], goes on, and its flows stay
// open: a prompt then returns [ErrInterrupted], and Run closes the flow
// with "Canceled". [Fatal] ends the live printers and prompts that run
// inside the open flows as failed, prints its error and closes the flows
// with their failure lines before it ends the program.
//
// The rail is plain text, so a flow reads the same on a static output.
// Text written to the terminal without PTerm, as with [fmt.Println], does
// not join the rail; print it with [Println] or write it to the [Output].
// Text without a newline at its end shows behind the rail at once, and
// what is printed next goes on in its line, as without a flow. While a
// live printer runs, the line waits for its newline, as it does without a
// flow. A quiet output prints no flow at all, see [Output.WithQuiet].
//
// The zero Flow is a flow without a title.
type Flow struct {
	out *Output

	title, hint           string
	successText, failText string
}

// NewFlow returns a flow whose start line shows title in bold. The title
// names the run: "Deploy api". The end line derives from it unless you
// say otherwise.
func NewFlow(title string) Flow {
	return Flow{title: title}
}

// WithHint returns a copy of the flow that prints hint in the faint tone,
// two spaces behind the title on the start line.
func (f Flow) WithHint(hint string) Flow {
	f.hint = hint

	return f
}

// WithSuccessText returns a copy of the flow whose end line reads text when
// the flow succeeds without a message of its own: after [Flow.Run], or
// after [RunningFlow.Success] without operands. Say what was achieved:
// "Deployed api 1.4.2". The default is the title followed by "done":
// "Deploy api done".
func (f Flow) WithSuccessText(text string) Flow {
	f.successText = text

	return f
}

// WithFailText returns a copy of the flow whose end line reads text when
// the flow fails without a message of its own: after [Flow.Run] with an
// error, or after [RunningFlow.Fail] without operands. It is the failure
// text of the flow; name the failure: "Deploy failed". The default is the
// title followed by "failed": "Deploy api failed".
func (f Flow) WithFailText(text string) Flow {
	f.failText = text

	return f
}

// WithOutput returns a copy of the flow that opens on o instead of the
// default output. A nil o is the default output. The rail belongs to the
// destination of o: what any output prints there joins it, see [Flow]. A
// writer that cannot be compared, such as a value of a func type, is no
// destination that a later print can find again; the flow then shows its
// start and end lines and no rail between them. Pass a pointer instead.
func (f Flow) WithOutput(o *Output) Flow {
	f.out = o

	return f
}

// Start prints the start line, opens the rail and returns the handle of
// the flow. Close the flow with [RunningFlow.Success], [RunningFlow.Fail],
// [RunningFlow.Cancel] or [RunningFlow.Stop]; until then the output stays
// behind the rail. A deferred Stop makes sure it closes.
//
// Use Start where Run does not fit: to word the end line yourself, or to
// show the error behind the rail before the flow closes.
//
//	flow := pterm.NewFlow("Deploy api").Start()
//	defer flow.Stop()
//	if err := deploy(); err != nil {
//		pterm.Error.Println(err) // the error block, behind the rail
//		flow.SetHint("production still runs 1.4.1")
//		flow.Fail("Deploy failed")
//		return err
//	}
//	flow.Success("Deployed api 1.4.2")
func (f Flow) Start() *RunningFlow {
	return &RunningFlow{flow: f.open()}
}

// StartContext is [Flow.Start] with a context: when ctx is done before the
// flow was closed, the flow closes with the end line "Canceled", or
// "Timed out" when the deadline of ctx passed.
func (f Flow) StartContext(ctx context.Context) *RunningFlow {
	return &RunningFlow{flow: f.open().watch(ctx)}
}

// Run opens the flow, calls fn and closes the flow with the outcome. It
// returns what fn returned.
//
//   - fn returns nil: the end line is the success line, with the text of
//     [Flow.WithSuccessText] or "<title> done".
//   - fn returns [ErrCanceled], [ErrInterrupted] or [context.Canceled], or
//     an error that wraps one: the end line reads "Canceled". A prompt
//     that the user left returns such an error, so returning the error of
//     a prompt is enough.
//   - fn returns [context.DeadlineExceeded] or an error that wraps it, as a
//     prompt does after a timeout: the end line reads "Timed out".
//   - fn returns any other error: the end line reads "<title> failed", or
//     the text of [Flow.WithFailText]. Run does not print the error and
//     nothing else does. Print it yourself: after Run, or inside fn with
//     [Error], where the block stands behind the rail.
//   - fn panics: the live printers and prompts that run inside the flow
//     end, as failed and as canceled, the flow closes with the failure
//     line, the terminal is put back in order and the panic continues.
//
// The usual call:
//
//	if err := pterm.NewFlow("Deploy api").Run(deploy); err != nil {
//		pterm.Error.Println(err)
//		os.Exit(1)
//	}
func (f Flow) Run(fn func() error) error {
	rf := f.Start()

	return rf.run(context.Background(), fn)
}

// RunContext is [Flow.Run] with a context, which it passes to fn. It ends
// like Run, with one more case: when ctx is done before fn returns, the
// end line reads "Canceled", or "Timed out" when the deadline of ctx
// passed, once fn has returned. RunContext returns what fn returned.
func (f Flow) RunContext(ctx context.Context, fn func(ctx context.Context) error) error {
	ctx = contextOf(ctx)
	rf := f.Start()

	return rf.run(ctx, func() error {
		if fn == nil {
			return nil
		}

		return fn(ctx)
	})
}

// A RunningFlow is the handle of an open [Flow]. Its methods are safe for
// concurrent use.
//
// The flow closes with the first call of Success, Fail, Cancel or Stop.
// Later calls do nothing, so a deferred Stop is always safe. The end line
// carries a message in bold and a hint, which is the time the flow took,
// if that was a second or more, unless [RunningFlow.SetHint] set another.
//
// The zero RunningFlow is a flow that has closed: every method does
// nothing. A handle must not be copied; pass the pointer.
type RunningFlow struct {
	_ noCopy

	// flow is the open flow, or nil for a flow that never showed: the zero
	// handle and the handle of a quiet output.
	flow *liveFlow
}

// SetHint replaces the hint of the end line, by default the time the flow
// took. Use it to say what state things are in when a flow does not
// succeed: "production still runs 1.4.1", "nothing was changed". It has
// an effect only before the flow closes.
func (rf *RunningFlow) SetHint(hint string) {
	if lf := rf.open(); lf != nil {
		lf.setHint(hint)
	}
}

// Success closes the flow with an end line in [ToneSuccess]. The operands
// are formatted like [fmt.Sprint]; without operands the line shows the
// text set with [Flow.WithSuccessText], or "<title> done".
func (rf *RunningFlow) Success(a ...any) {
	rf.end(flowSuccess, a)
}

// Fail closes the flow with an end line in [ToneDanger]. The operands are
// formatted like [fmt.Sprint] and should name the failure: "Deploy
// failed". Without operands the line reads the text of
// [Flow.WithFailText], or "<title> failed". Fail does not print an error
// block: print the error with [Error] before you close the flow, so that
// it stands behind the rail.
func (rf *RunningFlow) Fail(a ...any) {
	rf.end(flowFailed, a)
}

// Cancel closes the flow with an end line in [ToneWarning], for work the
// user called off. The operands are formatted like [fmt.Sprint] and
// replace the word "Canceled"; without operands the line reads
// "Canceled". What state things are in does not go here but into
// [RunningFlow.SetHint]:
//
//	flow.SetHint("nothing was changed")
//	flow.Cancel() // └ Canceled  nothing was changed
func (rf *RunningFlow) Cancel(a ...any) {
	rf.end(flowCanceled, a)
}

// Stop closes the rail without stating an outcome: the end line is the
// bare end of the rail.
func (rf *RunningFlow) Stop() {
	rf.end(flowStopped, nil)
}

// open returns the open flow of the handle, or nil.
func (rf *RunningFlow) open() *liveFlow {
	if rf == nil {
		return nil
	}

	return rf.flow
}

// end closes the flow as how says, with the operands a as its message.
func (rf *RunningFlow) end(how flowEnd, a []any) {
	if lf := rf.open(); lf != nil {
		lf.close(how, a)
	}
}

// run calls fn and closes the flow with the end line for what fn did, see
// [Flow.Run]. A ctx that is done when fn returns closes it as canceled or
// timed out, whatever fn returned.
func (rf *RunningFlow) run(ctx context.Context, fn func() error) error {
	returned := false

	// A panic and runtime.Goexit leave fn without a return. What runs
	// inside the flow ends before it, and the terminal is put back in
	// order: the panic may end the program.
	defer func() {
		if returned {
			return
		}

		lf := rf.open()
		if lf == nil {
			return
		}

		openRails.endLive(&lf.rail)
		rf.Fail()
		screen.Restore()
	}()

	var err error
	if fn != nil {
		err = fn()
	}

	returned = true

	switch {
	case ctx.Err() != nil:
		rf.end(flowEndOf(ctx), nil)
	case err == nil:
		rf.Success()
	case errors.Is(err, ErrCanceled), errors.Is(err, ErrInterrupted), errors.Is(err, context.Canceled):
		rf.Cancel()
	case errors.Is(err, context.DeadlineExceeded):
		rf.end(flowTimedOut, nil)
	default:
		rf.Fail()
	}

	return err
}

// A flowEnd says how a flow closed, which decides its end line.
type flowEnd int

const (
	flowSuccess flowEnd = iota
	flowFailed
	flowCanceled
	flowTimedOut
	flowInterrupted
	flowStopped
)

// flowEndOf returns how a flow closes whose context is done: timed out if
// its deadline passed, canceled otherwise.
func flowEndOf(ctx context.Context) flowEnd {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return flowTimedOut
	}

	return flowCanceled
}

// railGlyphs are the start, the rail and the end of a flow in their
// Unicode and ASCII forms. The ASCII ends are a dot and an apostrophe, so
// that they cannot be taken for the success mark.
var railGlyphs = [3]glyphForms{
	{"┌", "."},
	{"│", "|"},
	{"└", "'"},
}

// The parts of a rail, indexes into railGlyphs.
const (
	railTop = iota
	railMid
	railBottom
)

// railGlyph returns the part i of a rail as c draws it, in the border tone.
func railGlyph(c Canvas, i int) string {
	forms := railGlyphs[i]
	if c.lk().ascii {
		return c.Sprint(ToneBorder, forms.ascii)
	}

	return c.Sprint(ToneBorder, forms.unicode)
}

// A liveFlow is an open flow: its rail on the output and what its end line
// needs. The print lock of the rails guards it, see [rails].
type liveFlow struct {
	cfg Flow
	t   target

	// c is the canvas the flow was opened on, outside of its own rail.
	// The start and the end line are laid out for it.
	c Canvas

	rail  rail
	start time.Time

	// pop takes the rail off the screen.
	pop func()

	hint    string
	hasHint bool

	closed bool

	// detach stops the watch of the context the flow was started with.
	detach func() bool
}

// open prints the start line, puts the rail on the screen and returns the
// open flow, or nil on a quiet output, which shows no flow at all.
func (f Flow) open() *liveFlow {
	t := f.out.target(streamOut)
	if t.set.quiet {
		return nil
	}

	c := t.canvas()

	lf := &liveFlow{
		cfg:   f,
		t:     t,
		c:     c,
		rail:  rail{dest: t.dest, last: pieceBlank},
		start: time.Now(),
	}

	lf.rail.end = func(how railEnd) {
		switch how {
		case railFailed:
			lf.closeLocked(flowFailed, "", false)
		case railInterrupted:
			lf.closeLocked(flowInterrupted, "", false)
		default:
			lf.closeLocked(flowStopped, "", false)
		}
	}

	ruler := c.lk().ruler
	prefix := railGlyph(c, railMid) + " "

	head := c.SprintStyle(Style{bold: true}, c.lk().cleanLine(f.title))
	if f.hint != "" {
		head = joinGap(head, c.Sprint(ToneFaint, c.lk().cleanLine(f.hint)))
	}

	// A start line that wraps goes on beside the rail it starts.
	startLine := ruler.WrapPrefix(head, c.Width(), layout.KeepSpaces, railGlyph(c, railTop)+" ", prefix)

	deco := screen.Decorator{
		Prefix: prefix,
		Mark:   func(mark string) string { return railMark(ruler, mark) },
	}

	// A signal that ends the program closes the flow below the lines of
	// the live printers it ends. A program that handles the signal itself
	// goes on, and closes the flow as it sees fit.
	if !t.set.noReraise {
		deco.OnInterrupt = func() { lf.close(flowInterrupted, nil) }
	}

	// Standard error that goes to the same file or pipe, but not to the
	// same terminal, has a screen of its own, which needs the rail too.
	e := f.out.target(streamErr)
	both := sameDest(e.dest, t.dest) && !sameScreen(e.dest, t.dest)

	rs := &openRails

	rs.print.Lock()
	defer rs.print.Unlock()

	// A flow inside another one is a block on the outer rail.
	if outer := rs.top(t.dest); outer != nil {
		if outer.mid {
			outer.mid = false

			lf.print("\n")
		}

		if outer.bare(pieceBlock) {
			lf.print("\n")
		}

		outer.blanks = 0
	}

	lf.entry(startLine)

	// A view that runs for the push sees the rail open.
	rs.add(&lf.rail)

	pops := []func(){t.sw.Push(deco)}
	if both {
		pops = append(pops, e.sw.Push(deco))
	}

	lf.pop = func() {
		for _, pop := range pops {
			pop()
		}
	}

	lf.print("\n")

	return lf
}

// railMark returns mark as it takes the place of the rail: one cell and a
// space, as wide as the rail. A narrower mark is padded; a wider one
// pushes its text along.
func railMark(ruler layout.Ruler, mark string) string {
	return mark + strings.Repeat(" ", max(railWidth-ruler.Width(mark), 0))
}

// watch closes the flow as canceled or timed out when ctx is done before
// the flow closed. A nil flow and a nil ctx have nothing to watch.
func (lf *liveFlow) watch(ctx context.Context) *liveFlow {
	if lf == nil || ctx == nil {
		return lf
	}

	// A context that is done already closes the flow here and not on a
	// goroutine, so that nothing the caller prints next lands on the rail.
	if ctx.Err() != nil {
		lf.close(flowEndOf(ctx), nil)

		return lf
	}

	detach := context.AfterFunc(ctx, func() { lf.close(flowEndOf(ctx), nil) })

	openRails.print.Lock()
	defer openRails.print.Unlock()

	if lf.closed {
		detach()

		return lf
	}

	lf.detach = detach

	return lf
}

// print writes text to the output of the flow as it is, past the rhythm of
// the rail, and keeps the first error.
func (lf *liveFlow) print(text string) {
	lf.t.shared.fail(lf.t.raw(text))
}

// entry writes text, the start or the end line, on lines of its own, and
// keeps the first error.
func (lf *liveFlow) entry(text string) {
	lf.t.shared.fail(lf.t.sw.WriteEntry(screen.Text(text)))
}

// setHint replaces the hint of the end line.
func (lf *liveFlow) setHint(hint string) {
	openRails.print.Lock()
	defer openRails.print.Unlock()

	if !lf.closed {
		lf.hint, lf.hasHint = hint, true
	}
}

// close closes the flow as how says, with the operands a as its message.
// Only the first call does anything.
func (lf *liveFlow) close(how flowEnd, a []any) {
	// The operands may run code of the caller, which no lock may wait for.
	msg := fmt.Sprint(a...)

	openRails.print.Lock()
	defer openRails.print.Unlock()

	lf.closeLocked(how, msg, len(a) > 0)
}

// closeLocked is [liveFlow.close] for a caller that holds the print lock
// of the rails, with the message msg if hasMsg is set. Flows opened inside
// this one close first, with the bare end of their rails: their rails
// stand on this one.
func (lf *liveFlow) closeLocked(how flowEnd, msg string, hasMsg bool) {
	if lf.closed {
		return
	}

	lf.closed = true

	if lf.detach != nil {
		// The watch may be the caller; it is done either way.
		lf.detach()
	}

	rs := &openRails

	for r := lf.inner(); r != nil; r = lf.inner() {
		if r.end != nil {
			r.end(railStopped)
		}

		// A rail that its flow left open would stop the loop.
		rs.remove(r)
	}

	if lf.rail.mid {
		lf.print("\n")
	}

	if lf.rail.last != pieceBlank {
		lf.print("\n")
	}

	// A view that runs for the pop sees the rail closed.
	rs.remove(&lf.rail)
	lf.pop()

	// The flow was a block on the rail around it, which takes over what
	// still runs on this one.
	if outer := rs.top(lf.rail.dest); outer != nil {
		outer.shown(pieceBlock)
		outer.live = append(outer.live, lf.rail.live...)
	}

	lf.entry(lf.endLine(how, msg, hasMsg))
}

// inner returns the innermost rail that is open inside the rail of the
// flow, on the same destination, or nil. The caller holds the print lock.
func (lf *liveFlow) inner() *rail {
	open := openRails.list()

	i := slices.Index(open, &lf.rail)
	if i < 0 {
		return nil
	}

	for _, r := range slices.Backward(open[i+1:]) {
		if sameDest(r.dest, lf.rail.dest) {
			return r
		}
	}

	return nil
}

// endLine returns the end line of the flow for the ending how, with the
// message msg of the method that closed it if hasMsg is set. The caller
// holds the print lock of the rails.
func (lf *liveFlow) endLine(how flowEnd, msg string, hasMsg bool) string {
	c := lf.c
	end := railGlyph(c, railBottom)

	if how == flowStopped {
		return end
	}

	var (
		text string
		tone Tone
	)

	switch how {
	case flowSuccess:
		text, tone = lf.cfg.defaultText(lf.cfg.successText, "done", "Done"), ToneSuccess
	case flowFailed:
		text, tone = lf.cfg.defaultText(lf.cfg.failText, "failed", "Failed"), ToneDanger
	case flowCanceled:
		text, tone = "Canceled", ToneWarning
	case flowTimedOut:
		text, tone = "Timed out", ToneWarning
	default:
		text, tone = "Interrupted", ToneWarning
	}

	if hasMsg {
		text = msg
	}

	line := c.SprintStyle(Style{fg: tone, bold: true}, c.lk().cleanLine(text))

	hint := lf.hint
	if !lf.hasHint {
		hint = ""

		if d := time.Since(lf.start); d >= time.Second {
			hint = durationText(d)
		}
	}

	if hint = c.lk().cleanLine(hint); hint != "" {
		line = joinGap(line, c.Sprint(ToneFaint, hint))
	}

	// The rail has ended, so a line that wraps goes on under its text.
	return c.lk().ruler.WrapPrefix(line, c.Width(), layout.KeepSpaces, end+" ", "  ")
}

// defaultText returns text, or the title followed by word when text is
// empty, or alone when the flow has no title.
func (f Flow) defaultText(text, word, alone string) string {
	if text != "" {
		return text
	}

	if strings.TrimSpace(f.title) == "" {
		return alone
	}

	return f.title + " " + word
}
