//nolint:revive // stub bodies leave their parameters unused; remove with the implementation
package pterm

import "context"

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
//			return err // Esc and Ctrl+C end the flow as canceled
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
// The rail belongs to the destination, not to the goroutine: outputs
// derived from the flow's output with the With methods join it too, as
// does output from other goroutines. Content inside a container is not
// affected: a status line in a [Box] stays inside the box.
//
// Flows nest: a flow started while another is open on the same output
// draws its own rail behind the outer one, two columns further right, and
// ends without closing the outer flow. A flow is not a [Viewer], so it
// cannot be the content of a [Section] or a [Box].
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
//	└                                  Stop: the bare end of the rail
//
// Success is drawn in the success tone, failure in the danger tone,
// canceled and timed out in the warning tone. The hint is the time the
// flow took, if that was a second or more, or what [RunningFlow.SetHint]
// set.
//
// The rail is plain text, so a flow reads the same on a static output.
// Text written to the terminal without PTerm, as with [fmt.Println], does
// not join the rail; print it with [Println] or write it to the [Output].
//
// The zero Flow is a flow without a title.
type Flow struct {
	out *Output
}

// NewFlow returns a flow whose start line shows title in bold. The title
// names the run: "Deploy api". The end line derives from it unless you
// say otherwise.
func NewFlow(title string) Flow {
	return Flow{}
}

// WithHint returns a copy of the flow that prints hint in the faint tone,
// two spaces behind the title on the start line.
func (f Flow) WithHint(hint string) Flow {
	return f
}

// WithSuccessText returns a copy of the flow whose end line reads text when
// the flow succeeds without a message of its own: after [Flow.Run], or
// after [RunningFlow.Success] without operands. Say what was achieved:
// "Deployed api 1.4.2". The default is the title followed by "done":
// "Deploy api done".
func (f Flow) WithSuccessText(text string) Flow {
	return f
}

// WithFailText returns a copy of the flow whose end line reads text when
// the flow fails without a message of its own: after [Flow.Run] with an
// error, or after [RunningFlow.Fail] without operands. It is the failure
// text of the flow; name the failure: "Deploy failed". The default is the
// title followed by "failed": "Deploy api failed".
func (f Flow) WithFailText(text string) Flow {
	return f
}

// WithOutput returns a copy of the flow that opens on o instead of the
// default output. Only output printed through o joins its rail. A nil o
// is the default output.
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
	return &RunningFlow{}
}

// StartContext is [Flow.Start] with a context: when ctx is done before the
// flow was closed, the flow closes with the end line "Canceled", or
// "Timed out" when the deadline of ctx passed.
func (f Flow) StartContext(ctx context.Context) *RunningFlow {
	return &RunningFlow{}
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
//   - fn panics: the flow closes with the failure line, the terminal is
//     put back in order and the panic continues.
//
// The usual call:
//
//	if err := pterm.NewFlow("Deploy api").Run(deploy); err != nil {
//		pterm.Error.Println(err)
//		os.Exit(1)
//	}
func (f Flow) Run(fn func() error) error {
	return nil
}

// RunContext is [Flow.Run] with a context, which it passes to fn. It ends
// like Run, with one more case: when ctx is done before fn returns, the
// end line reads "Canceled", or "Timed out" when the deadline of ctx
// passed, once fn has returned. RunContext returns what fn returned.
func (f Flow) RunContext(ctx context.Context, fn func(ctx context.Context) error) error {
	return nil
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
}

// SetHint replaces the hint of the end line, by default the time the flow
// took. Use it to say what state things are in when a flow does not
// succeed: "production still runs 1.4.1", "nothing was changed". It has
// an effect only before the flow closes.
func (rf *RunningFlow) SetHint(hint string) {}

// Success closes the flow with an end line in [ToneSuccess]. The operands
// are formatted like [fmt.Sprint]; without operands the line shows the
// text set with [Flow.WithSuccessText], or "<title> done".
func (rf *RunningFlow) Success(a ...any) {}

// Fail closes the flow with an end line in [ToneDanger]. The operands are
// formatted like [fmt.Sprint] and should name the failure: "Deploy
// failed". Without operands the line reads the text of
// [Flow.WithFailText], or "<title> failed". Fail does not print an error
// block: print the error with [Error] before you close the flow, so that
// it stands behind the rail.
func (rf *RunningFlow) Fail(a ...any) {}

// Cancel closes the flow with an end line in [ToneWarning], for work the
// user called off. The operands are formatted like [fmt.Sprint] and
// replace the word "Canceled"; without operands the line reads
// "Canceled". What state things are in does not go here but into
// [RunningFlow.SetHint]:
//
//	flow.SetHint("nothing was changed")
//	flow.Cancel() // └ Canceled  nothing was changed
func (rf *RunningFlow) Cancel(a ...any) {}

// Stop closes the rail without stating an outcome: the end line is the
// bare end of the rail.
func (rf *RunningFlow) Stop() {}
