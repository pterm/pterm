//nolint:revive // stub bodies leave their parameters unused; remove with the implementation
package pterm

import (
	"context"
	"fmt"
	"io"
	"slices"
	"time"
)

// noCopy makes go vet report a copy of the struct that embeds it.
type noCopy struct{}

func (*noCopy) Lock()   {}
func (*noCopy) Unlock() {}

// A Spinner shows that work of unknown length is running: a turning mark,
// a text and, after a second, the elapsed time. When the work ends, the
// spinner collapses into a status line where it stands.
//
//	⠋ Installing dependencies  3.2s
//	✓ Installed 214 packages  4.1s
//
// The short form wraps a function:
//
//	err := pterm.NewSpinner("Building").Run(build)
//
// The long form gives you a handle to update and finish:
//
//	s := pterm.NewSpinner("Connecting").Start()
//	defer s.Stop()
//	// ...
//	s.Success("Connected to ", host)
//
// The lines a spinner can leave behind, with what ends it:
//
//	✓ Installed 214 packages  4.1s             Success, or Run returned nil
//	✗ Installing dependencies  4.1s            Fail, or Run returned an error
//	▲ Installing dependencies  4.1s            Warning
//	○ Installing dependencies  stopped after 4.1s    Stop
//	▲ Installing dependencies  canceled        the context was canceled
//	▲ Installing dependencies  timed out       the deadline of the context passed
//	▲ Installing dependencies  interrupted     SIGINT or SIGTERM arrived
//
// A final line is the mark, the text and a faint hint. The text is the
// running text, unless the final method got operands or
// [Spinner.WithSuccessText] or [Spinner.WithFailText] names another. The
// hint is the hint of [Spinner.WithHint], if set, and the elapsed time,
// if the spinner ran for a second or more. For a line that reads exactly
// the text and nothing else, switch the time off and set no hint:
//
//	s := pterm.NewSpinner("Building").WithTimer(false).Start()
//	s.Success("Built 12 packages") // ✓ Built 12 packages
//
// Several spinners and progress bars may run at once: a multi spinner is
// several spinners that were started. They stack in the order they
// started, and each collapses where it stands. Anything printed through
// PTerm in the meantime appears above them. A spinner never wraps: on a
// line that is too narrow the hint goes first, and the text is cut only
// when it does not fit alone.
//
// On a static output nothing moves: a spinner prints "○ text" once when it
// starts and its final line when it ends. While a [Flow] is open the mark
// of the spinner sits on the flow's rail.
//
// The zero Spinner is a spinner without text.
type Spinner struct {
	out *Output

	text, hint            string
	successText, failText string

	tone    Tone
	hasTone bool

	// frames holds the frames of WithFrames. A Spinner never writes into
	// the slices it shares with its copies.
	frames   glyphFrames
	interval time.Duration

	noTimer   bool
	tail      int
	transient bool
}

// NewSpinner returns a spinner with the given text. Options word the final
// line ([Spinner.WithSuccessText], [Spinner.WithFailText]), add a hint,
// show the last lines of output of a command under the spinner
// ([Spinner.WithTail]) and make it vanish when it is done
// ([Spinner.WithTransient]).
func NewSpinner(text string) Spinner {
	return Spinner{text: text}
}

// WithHint returns a copy of the spinner that shows hint in the faint
// tone, two spaces behind the text. The elapsed time follows it after a
// comma: "214 packages, 3.2s". [RunningSpinner.SetHint] changes it while
// the spinner runs. The final line keeps the hint.
func (s Spinner) WithHint(hint string) Spinner {
	s.hint = hint

	return s
}

// WithSuccessText returns a copy of the spinner whose success line reads
// text instead of the text the spinner ran with: "Installed 214 packages"
// after "Installing dependencies". It applies when [Spinner.Run] ends
// without an error and when [RunningSpinner.Success] is called without
// operands. It replaces the text only; the hint and the elapsed time
// still follow. The default of "" keeps the running text.
func (s Spinner) WithSuccessText(text string) Spinner {
	s.successText = text

	return s
}

// WithFailText returns a copy of the spinner whose failure line reads text
// instead of the text the spinner ran with: "Build failed" after
// "Building". It is the failure text for [Spinner.Run] when its function
// returns an error, and for [RunningSpinner.Fail] without operands. The
// default of "" keeps the running text.
//
//	err := pterm.NewSpinner("Building").
//		WithSuccessText("Built 12 packages").
//		WithFailText("Build failed").
//		Run(build)
func (s Spinner) WithFailText(text string) Spinner {
	s.failText = text

	return s
}

// WithTone returns a copy of the spinner whose mark uses tone. The default
// is [ToneAccent].
func (s Spinner) WithTone(tone Tone) Spinner {
	s.tone, s.hasTone = tone, true

	return s
}

// WithFrames returns a copy of the spinner that cycles through frames of
// your own: unicode where the output draws Unicode glyphs, ascii where it
// draws ASCII. All frames of a set should have the same width. An empty
// set keeps the default for its glyph form: the braille dot that turns,
// ⠋ ⠙ ⠹ ⠸ ⠼ ⠴ ⠦ ⠧ ⠇ ⠏, and | / - \ in ASCII. The animation starts at
// the first frame. For a dot that grows and shrinks:
//
//	s := pterm.NewSpinner("Building").
//		WithFrames([]string{"·", "•", "●", "•"}, []string{".", "o", "O", "o"}).
//		WithInterval(130 * time.Millisecond)
func (s Spinner) WithFrames(unicode, ascii []string) Spinner {
	s.frames = glyphFrames{
		unicode: frameSet{frames: slices.Clone(unicode)},
		ascii:   frameSet{frames: slices.Clone(ascii)},
	}

	return s
}

// WithInterval returns a copy of the spinner that shows each frame for d.
// The default is 80ms for the Unicode frames and 130ms for the ASCII ones;
// a d of 0 or less restores it.
func (s Spinner) WithInterval(d time.Duration) Spinner {
	s.interval = max(d, 0)

	return s
}

// WithTimer returns a copy of the spinner with the elapsed time switched on
// or off. By default the time appears as the hint once the spinner has run
// for a second, and the final line carries the total; a spinner that ends
// within its first second never shows a time. With false neither the
// running line nor the final line shows one, which keeps output the same
// from run to run.
func (s Spinner) WithTimer(on bool) Spinner {
	s.noTimer = !on

	return s
}

// WithTail returns a copy of the spinner that shows the last lines lines
// of output written to its handle under the spinner in the faint tone,
// like the tail of a build log; WithTail(3) shows the last three lines.
// The handle is an [io.Writer], so the output of a command goes straight
// into it. The tail disappears when the spinner succeeds. When it fails,
// the last 10 lines stay on the screen, whatever number was showing,
// because a failure needs more context than a glance; on a static output
// they are printed then. With the default of 0, text written to the handle
// is printed above the spinner as normal output.
//
//	s := pterm.NewSpinner("Installing").WithTail(3).Start()
//	cmd.Stdout, cmd.Stderr = s, s
//	if err := cmd.Run(); err != nil {
//		s.Fail()
//		return err
//	}
//	s.Success()
func (s Spinner) WithTail(lines int) Spinner {
	s.tail = max(lines, 0)

	return s
}

// WithTransient returns a copy of the spinner that vanishes when it is
// done, if on is true: Success and Stop leave no line behind. A line that
// reports a problem stays: Fail, Warning, canceled and interrupted. On a
// static output a transient spinner prints no start line either. The
// default is false.
//
// Use it for short waits whose result the next line of output shows
// anyway.
func (s Spinner) WithTransient(on bool) Spinner {
	s.transient = on

	return s
}

// WithOutput returns a copy of the spinner that runs on o instead of the
// default output. A nil o is the default output.
func (s Spinner) WithOutput(o *Output) Spinner {
	s.out = o
	return s
}

// Start shows the spinner and returns its handle. Finish it with one of
// [RunningSpinner.Success], [RunningSpinner.Fail], [RunningSpinner.Warning]
// or [RunningSpinner.Stop]. Until then the spinner keeps a goroutine and
// the cursor hidden; a deferred Stop makes sure it ends.
func (s Spinner) Start() *RunningSpinner {
	return &RunningSpinner{line: s.startLine()}
}

// StartContext is [Spinner.Start] with a context. When ctx is done before
// the spinner was finished, the spinner ends with the line
// "▲ text  canceled", or "▲ text  timed out" when the deadline of ctx
// passed.
func (s Spinner) StartContext(ctx context.Context) *RunningSpinner {
	return &RunningSpinner{line: s.startLine().watch(ctx)}
}

// Run shows the spinner while fn runs and returns what fn returned.
//
//   - fn returns nil: the spinner ends with the success line, "✓ text" or
//     the text of [Spinner.WithSuccessText].
//   - fn returns an error: the spinner ends with the failure line,
//     "✗ text" or the text of [Spinner.WithFailText]. Run does not print
//     the error and nothing else does: print it yourself, where the
//     program knows whether it is handled.
//   - fn panics: the spinner ends with the failure line, the terminal is
//     put back in order and the panic continues.
//
// The usual call:
//
//	if err := pterm.NewSpinner("Building").Run(build); err != nil {
//		pterm.Error.Println(err)
//	}
func (s Spinner) Run(fn func() error) error {
	rs := s.Start()

	return rs.run(fn)
}

// RunContext is [Spinner.Run] with a context, which it passes to fn. It
// ends like Run, with one more case: when ctx is done before fn returns,
// the spinner ends at once with the line "▲ text  canceled", or
// "▲ text  timed out" when the deadline of ctx passed. RunContext still
// waits for fn and returns what fn returned, which is usually the error
// of the context: [context.Canceled] or [context.DeadlineExceeded].
func (s Spinner) RunContext(ctx context.Context, fn func(ctx context.Context) error) error {
	if ctx == nil {
		ctx = context.Background()
	}

	rs := s.StartContext(ctx)

	return rs.run(func() error {
		var err error
		if fn != nil {
			err = fn(ctx)
		}

		// The context ends the spinner on a goroutine of its own. If it was
		// done before fn returned, its line must win over that of the
		// result.
		if l := rs.running(); l != nil && ctx.Err() != nil {
			l.finish(endingOf(ctx), nil)
		}

		return err
	})
}

// A RunningSpinner is the handle of a started [Spinner]. Its methods are
// safe for concurrent use.
//
// The spinner ends with the first call of Success, Fail, Warning or Stop,
// and leaves one status line with the elapsed time as its hint. Later
// calls do nothing, so a deferred Stop is always safe.
//
// The zero RunningSpinner is a spinner that has ended: every method does
// nothing. A handle must not be copied; pass the pointer.
type RunningSpinner struct {
	_ noCopy

	// line is the running line, or nil for a spinner that never showed:
	// the zero handle and the handle of a quiet output.
	line *liveLine
}

// run calls fn and ends the spinner with the line for what fn did: success
// for nil, failure for an error and for a panic, which goes on after the
// spinner has left the terminal in order.
func (rs *RunningSpinner) run(fn func() error) error {
	returned := false

	defer func() {
		if !returned {
			rs.Fail()
		}
	}()

	var err error
	if fn != nil {
		err = fn()
	}

	returned = true

	if err != nil {
		rs.Fail()

		return err
	}

	rs.Success()

	return nil
}

// running returns the line of the handle, or nil if there is none.
func (rs *RunningSpinner) running() *liveLine {
	if rs == nil {
		return nil
	}

	return rs.line
}

// Update replaces the text of the running spinner. The operands are
// formatted like [fmt.Sprint].
func (rs *RunningSpinner) Update(a ...any) {
	if l := rs.running(); l != nil {
		l.update(fmt.Sprint(a...))
	}
}

// SetHint replaces the hint of the running spinner, see
// [Spinner.WithHint]. An empty hint removes it.
func (rs *RunningSpinner) SetHint(hint string) {
	if l := rs.running(); l != nil {
		l.setHint(hint)
	}
}

// Write takes p as log lines of the work the spinner stands for, which
// makes the handle an [io.Writer] for the output of a command. With
// [Spinner.WithTail] the last lines show under the spinner; without it
// they are printed above the spinner as normal output. Write never fails.
func (rs *RunningSpinner) Write(p []byte) (n int, err error) {
	if l := rs.running(); l != nil {
		l.write(p)
	}

	return len(p), nil
}

// Success ends the spinner with a success line, "✓ text". The operands
// are formatted like [fmt.Sprint] and replace the text; without operands
// the line reads the text of [Spinner.WithSuccessText], or the running
// text. The hint and the elapsed time follow the text, so do not repeat
// them in it; see [Spinner] for a line without them.
func (rs *RunningSpinner) Success(a ...any) {
	if l := rs.running(); l != nil {
		l.finish(endSuccess, a)
	}
}

// Fail ends the spinner with a line that carries the error mark, "✗ text".
// It does not print an error block: print the error yourself with [Error].
// The operands are formatted like [fmt.Sprint] and replace the spinner's
// text; without operands the line reads the text of
// [Spinner.WithFailText], or the running text.
func (rs *RunningSpinner) Fail(a ...any) {
	if l := rs.running(); l != nil {
		l.finish(endFail, a)
	}
}

// Warning ends the spinner with a line that carries the warning mark,
// "▲ text". The operands are formatted like [fmt.Sprint] and replace the
// spinner's text; without operands the text stays.
func (rs *RunningSpinner) Warning(a ...any) {
	if l := rs.running(); l != nil {
		l.finish(endWarning, a)
	}
}

// Stop ends the spinner without a verdict. It leaves a quiet line that says
// how long the spinner ran:
//
//	○ Installing dependencies  stopped after 4.1s
//
// With the timer off, or when the spinner ran for less than a second, the
// hint reads "stopped". A spinner made with [Spinner.WithTransient] leaves
// nothing. Stop returns when the animation goroutine has exited.
func (rs *RunningSpinner) Stop() {
	if l := rs.running(); l != nil {
		l.finish(endStop, nil)
	}
}

// A Progress shows how far work of known length has come: a spinner line
// with a bar, the percentage, the count and the estimated time left.
//
//	● Downloading  ▄▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁   38%  11.2 of 29.5 MB  8s left
//	✓ Downloaded acme-1.4.2.tar.gz  29.5 MB in 7.4s
//
//	bar := pterm.NewProgress("Uploading", int64(len(files))).Start()
//	defer bar.Stop()
//	for _, f := range files {
//		upload(f)
//		bar.Add(1)
//	}
//	bar.Success("Uploaded ", len(files), " files")
//
// A bar does not finish by itself. It ends like a [Spinner], with Success,
// Fail, Warning or Stop. Several bars that run at once line up: their
// texts are padded to the longest.
//
// The lines a bar can leave behind, here for a bar of 50 files. None has
// a bar or a percentage:
//
//	✓ Downloading  12s                         Success, all 50 done
//	✓ Downloaded 50 files  12s                 Success("Downloaded 50 files")
//	✗ Downloading  7 of 50 in 4.1s             Fail
//	▲ Downloading  7 of 50 in 4.1s             Warning
//	○ Downloading  stopped at 7 of 50 after 4.1s    Stop before the total
//	▲ Downloading  canceled                    the context was canceled
//	▲ Downloading  timed out                   the deadline of the context passed
//	▲ Downloading  interrupted                 SIGINT or SIGTERM arrived
//
// A final line is the mark, the text and a faint hint. The text follows
// the rules of a spinner: operands of the final method, or
// [Progress.WithSuccessText] or [Progress.WithFailText], or the running
// text. The hint is made of up to three parts:
//
//   - the hint of [Progress.WithHint], if set;
//   - the count, where it tells something the text does not: how far a
//     bar came that did not reach its total ("7 of 50"), and the amount of
//     a byte bar ("29.5 MB"). A count bar that reached its total shows no
//     count, because the text names what was done;
//   - the elapsed time, if the bar ran for a second or more ("in 7.4s"
//     after a count, "12s" alone).
//
// [Progress.WithCount] and [Progress.WithTimer] switch the count and the
// time off, on the final line too. For a line that reads exactly the text
// and nothing else:
//
//	bar := pterm.NewProgress("Downloading", 50).WithCount(false).WithTimer(false).Start()
//	// ...
//	bar.Success("Downloaded 50 files") // ✓ Downloaded 50 files
//
// On a static output a progress bar prints "○ text" once when it starts
// and its final line when it ends, with no percentages in between.
//
// The zero Progress has no text and no total, and runs as a spinner.
type Progress struct {
	out *Output
}

// NewProgress returns a progress bar with the given text that is complete
// at total steps. With a total of 0 or less it runs as a spinner, without
// bar and percentage, until [RunningProgress.SetTotal] sets one.
//
// For a download or a copy, count bytes with [Progress.WithBytes] and
// [RunningProgress.Reader].
func NewProgress(text string, total int64) Progress {
	return Progress{}
}

// WithHint returns a copy of the progress bar that shows hint in the faint
// tone as one more detail at the end of the line. [RunningProgress.SetHint]
// changes it while the bar runs. In the final line the hint comes first
// and the count and time follow after a comma.
func (p Progress) WithHint(hint string) Progress {
	return p
}

// WithSuccessText returns a copy of the progress bar whose success line
// reads text instead of the text the bar ran with: "Downloaded" after
// "Downloading". It applies when [RunningProgress.Success] is called
// without operands and when [RunningProgress.Stop] ends a bar that reached
// its total. It replaces the text only; the hint described at [Progress]
// still follows. The default of "" keeps the running text.
func (p Progress) WithSuccessText(text string) Progress {
	return p
}

// WithFailText returns a copy of the progress bar whose failure line reads
// text instead of the text the bar ran with: "Download failed" after
// "Downloading". It is the failure text for [RunningProgress.Fail]
// without operands. The default of "" keeps the running text.
func (p Progress) WithFailText(text string) Progress {
	return p
}

// WithTone returns a copy of the progress bar whose mark and fill use
// tone. The default is [ToneAccent].
func (p Progress) WithTone(tone Tone) Progress {
	return p
}

// WithPercentage returns a copy of the progress bar with the percentage
// switched on or off. The default is on.
func (p Progress) WithPercentage(on bool) Progress {
	return p
}

// WithCount returns a copy of the progress bar with the count, such as
// "3 of 12", switched on or off, on the running line and on the final
// line. The default is on.
func (p Progress) WithCount(on bool) Progress {
	return p
}

// WithETA returns a copy of the progress bar with the estimated time left,
// such as "8s left", switched on or off. The default is on.
func (p Progress) WithETA(on bool) Progress {
	return p
}

// WithTimer returns a copy of the progress bar with the time in its final
// line switched on or off. The default is on. With false, and with
// [Progress.WithETA] off, the bar shows no time at all, which keeps output
// the same from run to run.
func (p Progress) WithTimer(on bool) Progress {
	return p
}

// WithBytes returns a copy of the progress bar that counts bytes when on is
// true: the count reads "11.2 of 29.5 MB" instead of plain numbers. Use it
// with [RunningProgress.Reader] for downloads and copies. The default is
// false.
//
// Sizes are decimal, in steps of 1000: B, kB, MB, GB, TB. The unit follows
// the total, and the position is written in the same unit, so the count
// never changes its unit while the bar runs. From kB on a size has one
// decimal. A total of 29,500,000 bytes gives:
//
//	● Downloading  ▄▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁   38%  11.2 of 29.5 MB  8s left
//	✓ Downloaded acme-1.4.2.tar.gz  29.5 MB in 7.4s
//
// Without a total the unit follows the position.
func (p Progress) WithBytes(on bool) Progress {
	return p
}

// WithBarWidth returns a copy of the progress bar whose bar is columns
// terminal columns long. The default is 24. The bar shrinks when the
// output is narrower than the line.
func (p Progress) WithBarWidth(columns int) Progress {
	return p
}

// WithTail returns a copy of the progress bar that shows the last lines
// lines written to its handle under the bar in the faint tone. It works
// like [Spinner.WithTail]: the tail disappears on success, and the last 10
// lines stay when the bar fails. With the default of 0, text written to
// the handle is printed above the bar as normal output.
func (p Progress) WithTail(lines int) Progress {
	return p
}

// WithTransient returns a copy of the progress bar that vanishes when it
// is done, if on is true: Success and Stop leave no line behind. A line
// that reports a problem stays: Fail, Warning, canceled and interrupted.
// On a static output a transient bar prints no start line either. The
// default is false.
func (p Progress) WithTransient(on bool) Progress {
	return p
}

// WithOutput returns a copy of the progress bar that runs on o instead of
// the default output. A nil o is the default output.
func (p Progress) WithOutput(o *Output) Progress {
	p.out = o
	return p
}

// Start shows the progress bar at zero and returns its handle. Finish it
// with [RunningProgress.Success], [RunningProgress.Fail],
// [RunningProgress.Warning] or [RunningProgress.Stop]. Until then it keeps
// a goroutine and the cursor hidden; a deferred Stop makes sure it ends.
func (p Progress) Start() *RunningProgress {
	return &RunningProgress{}
}

// StartContext is [Progress.Start] with a context. When ctx is done before
// the bar was finished, the bar ends with the line "▲ text  canceled", or
// "▲ text  timed out" when the deadline of ctx passed.
func (p Progress) StartContext(ctx context.Context) *RunningProgress {
	return &RunningProgress{}
}

// A RunningProgress is the handle of a started [Progress]. Its methods are
// safe for concurrent use.
//
// The bar ends with the first call of Success, Fail, Warning or Stop, and
// leaves one status line; [Progress] shows every one of them. Later calls
// do nothing, so a deferred Stop is always safe.
//
// The zero RunningProgress is a bar that has ended: every method does
// nothing. A handle must not be copied; pass the pointer.
type RunningProgress struct {
	_ noCopy
}

// Add moves the bar forward by n steps. A negative n moves it back. The
// count stays between 0 and the total. Reaching the total does not end
// the bar.
func (rp *RunningProgress) Add(n int64) {}

// Set moves the bar to n steps, for work that reports its position and
// not its steps.
func (rp *RunningProgress) Set(n int64) {}

// SetTotal changes the number of steps at which the bar is complete, for
// work whose length is only known after it started.
func (rp *RunningProgress) SetTotal(total int64) {}

// Update replaces the text of the running bar. The operands are formatted
// like [fmt.Sprint].
func (rp *RunningProgress) Update(a ...any) {}

// SetHint replaces the hint of the running bar, see [Progress.WithHint].
// An empty hint removes it.
func (rp *RunningProgress) SetHint(hint string) {}

// Write takes p as log lines of the work the bar stands for, exactly like
// [RunningSpinner.Write]: with [Progress.WithTail] the last lines show
// under the bar, without it they are printed above it. Write does not
// move the bar; to count bytes, use [RunningProgress.Reader]. Write never
// fails.
func (rp *RunningProgress) Write(p []byte) (n int, err error) {
	return len(p), nil
}

// Reader returns a reader that reads from r and moves the bar forward by
// the number of bytes read. Together with [Progress.WithBytes] it is the
// progress of a download or a copy:
//
//	bar := pterm.NewProgress("Downloading", resp.ContentLength).WithBytes(true).Start()
//	defer bar.Stop()
//	if _, err := io.Copy(file, bar.Reader(resp.Body)); err != nil {
//		bar.Fail()
//		return err
//	}
//	bar.Success("Downloaded ", name)
//
// A nil r gives a reader that is at its end.
func (rp *RunningProgress) Reader(r io.Reader) io.Reader {
	return r
}

// Success ends the bar with a success line, "✓ text". The operands are
// formatted like [fmt.Sprint] and replace the text; without operands the
// line reads the text of [Progress.WithSuccessText], or the running text.
//
// A hint follows the text: the amount of a byte bar and the elapsed time,
// as in "✓ Downloaded acme.tar.gz  29.5 MB in 7.4s". Do not repeat them in
// the text. [Progress.WithCount] and [Progress.WithTimer] switch them off.
func (rp *RunningProgress) Success(a ...any) {}

// Fail ends the bar with a line that carries the error mark, "✗ text". It
// does not print an error block: print the error yourself with [Error]. The
// operands are formatted like [fmt.Sprint] and replace the text; without
// operands the line reads the text of [Progress.WithFailText], or the
// running text. The hint says how far the bar came: "7 of 50 in 4.1s".
func (rp *RunningProgress) Fail(a ...any) {}

// Warning ends the bar with a line that carries the warning mark,
// "▲ text". The operands are formatted like [fmt.Sprint] and replace the
// text; without operands the text stays.
func (rp *RunningProgress) Warning(a ...any) {}

// Stop ends the bar. A bar that reached its total ends with the success
// line, as if by Success without operands. Any other bar ends without a
// verdict and leaves a quiet line that says how far it came:
//
//	○ Uploading  stopped at 7 of 12 after 4.1s
//
// With the count off the line reads "stopped after 4.1s", and with the
// time off as well "stopped".
//
// A bar made with [Progress.WithTransient] leaves nothing. Stop returns
// when the redraw goroutine has exited.
func (rp *RunningProgress) Stop() {}

// An Area is a region of the terminal whose content you replace as often as
// you like: a dashboard, a clock, a table that refreshes.
//
//	area := pterm.NewArea().Start()
//	defer area.Stop()
//	for range ticker.C {
//		area.Update(pterm.NewTable(snapshot()).WithHeader(true))
//	}
//
// An area draws nothing of its own around the content. On a static output
// nothing is drawn while the area runs, and Stop prints the last content
// once.
//
// The zero Area is the area [NewArea] returns.
type Area struct {
	out *Output
}

// NewArea returns an area that is as high as its content and sits below
// the output printed so far.
func NewArea() Area {
	return Area{}
}

// WithFullscreen returns a copy of the area that takes over the whole
// terminal on the alternate screen when on is true. The previous terminal
// content comes back when the area stops. The default is false.
func (a Area) WithFullscreen(on bool) Area {
	return a
}

// WithCenter returns a copy of the area that centers its content
// horizontally when on is true, and vertically as well when the area is
// fullscreen. The default is false.
func (a Area) WithCenter(on bool) Area {
	return a
}

// WithTransient returns a copy of the area that vanishes when it stops, if
// on is true: Stop leaves nothing on the screen, and on a static output
// nothing is printed at all. The default is false: the last content
// stays. A fullscreen area leaves nothing either way.
func (a Area) WithTransient(on bool) Area {
	return a
}

// WithOutput returns a copy of the area that runs on o instead of the
// default output. A nil o is the default output.
func (a Area) WithOutput(o *Output) Area {
	a.out = o
	return a
}

// Start opens the empty area and returns its handle. End it with
// [RunningArea.Stop]. Until then the area keeps the cursor hidden; a
// deferred Stop makes sure it ends.
func (a Area) Start() *RunningArea {
	return &RunningArea{}
}

// StartContext is [Area.Start] with a context: when ctx is done, the area
// stops as if by [RunningArea.Stop]. An area has no line of its own, so it
// leaves no "canceled" line.
func (a Area) StartContext(ctx context.Context) *RunningArea {
	return &RunningArea{}
}

// A RunningArea is the handle of a started [Area]. Its methods are safe for
// concurrent use.
//
// The zero RunningArea is an area that has stopped: every method does
// nothing. A handle must not be copied; pass the pointer.
type RunningArea struct {
	_ noCopy
}

// Update replaces the content of the area. The operands are content
// operands: strings and Viewers, and any other value formatted like
// [fmt.Sprint] does. Each operand starts on a new line. Viewers are
// rendered again when the terminal is resized. Update without operands
// empties the area.
func (ra *RunningArea) Update(content ...any) {}

// Stop ends the area and leaves its last content on the screen as normal
// output. An area made with [Area.WithTransient] and a fullscreen area
// leave nothing. Later calls do nothing.
func (ra *RunningArea) Stop() {}
