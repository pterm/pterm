package pterm

import (
	"context"
	"fmt"
	"io"
	"math"
	"math/bits"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pterm/pterm/internal/chart"
	"github.com/pterm/pterm/internal/term"
)

// minBarText is the least room the text of a progress bar keeps before
// the bar goes to make space.
const minBarText = 10

// detailGap stands between the details of a running progress bar: the
// count, the estimate and the hint.
const detailGap = "  "

// A Progress shows how far work of known length has come: a spinner line
// with a bar, the percentage, the count and the estimated time left.
//
//	⠋ Downloading  ▄▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁   38%  11.2 of 29.5 MB  8s left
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
// Fail, Warning or Stop. Several bars that run at once on one output line
// up: their texts are padded to the longest, and in a narrow terminal they
// shrink together, so their percentages stay in one column. A bar that
// ends leaves its final line above the bars that still run.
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
//	▲ Downloading  interrupted                 a signal, such as SIGINT, ended it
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
// A line that does not fit the terminal gives up room in this order: the
// bar shrinks to 8 cells, the details go, the text is cut down to 10
// cells, the bar goes, and the text is cut further.
//
// On a static output a progress bar prints "○ text" once when it starts
// and its final line when it ends, with no percentages in between.
//
// On Windows Terminal, ConEmu and Ghostty a running bar also shows its
// percentage on the tab or the taskbar, and takes it away when it ends.
//
// The zero Progress has no text and no total, and runs as a spinner.
type Progress struct {
	// line holds what a progress bar has in common with a spinner: the
	// output, the texts, the tone, the timer, the tail and whether it is
	// transient.
	line Spinner

	total int64

	noPercentage, noCount, noETA bool
	bytes                        bool

	barWidth int
}

// NewProgress returns a progress bar with the given text that is complete
// at total steps. With a total of 0 or less it runs as a spinner, without
// bar and percentage, until [RunningProgress.SetTotal] sets one.
//
// For a download or a copy, count bytes with [Progress.WithBytes] and
// [RunningProgress.Reader].
func NewProgress(text string, total int64) Progress {
	return Progress{line: Spinner{text: text}, total: max(total, 0)}
}

// WithHint returns a copy of the progress bar that shows hint in the faint
// tone as one more detail at the end of the line. [RunningProgress.SetHint]
// changes it while the bar runs. In the final line the hint comes first
// and the count and time follow after a comma.
func (p Progress) WithHint(hint string) Progress {
	p.line.hint = hint

	return p
}

// WithSuccessText returns a copy of the progress bar whose success line
// reads text instead of the text the bar ran with: "Downloaded" after
// "Downloading". It applies when [RunningProgress.Success] is called
// without operands and when [RunningProgress.Stop] ends a bar that reached
// its total. It replaces the text only; the hint described at [Progress]
// still follows. The default of "" keeps the running text.
func (p Progress) WithSuccessText(text string) Progress {
	p.line.successText = text

	return p
}

// WithFailText returns a copy of the progress bar whose failure line reads
// text instead of the text the bar ran with: "Download failed" after
// "Downloading". It is the failure text for [RunningProgress.Fail]
// without operands. The default of "" keeps the running text.
func (p Progress) WithFailText(text string) Progress {
	p.line.failText = text

	return p
}

// WithTone returns a copy of the progress bar whose mark and fill use
// tone. The default is [ToneAccent].
func (p Progress) WithTone(tone Tone) Progress {
	p.line.tone, p.line.hasTone = tone, true

	return p
}

// WithPercentage returns a copy of the progress bar with the percentage
// switched on or off. The default is on.
func (p Progress) WithPercentage(on bool) Progress {
	p.noPercentage = !on

	return p
}

// WithCount returns a copy of the progress bar with the count, such as
// "3 of 12", switched on or off, on the running line and on the final
// line. The default is on.
func (p Progress) WithCount(on bool) Progress {
	p.noCount = !on

	return p
}

// WithETA returns a copy of the progress bar with the estimated time left,
// such as "8s left", switched on or off. The default is on. The estimate
// appears once the bar has moved for a second, and it follows the speed of
// the last seconds, smoothed so that it does not jump with every step.
func (p Progress) WithETA(on bool) Progress {
	p.noETA = !on

	return p
}

// WithTimer returns a copy of the progress bar with the time in its final
// line switched on or off. The default is on. A bar without a total shows
// the elapsed time while it runs, like a spinner, and false switches that
// off as well. With false, and with [Progress.WithETA] off, the bar shows
// no time at all, which keeps output the same from run to run.
func (p Progress) WithTimer(on bool) Progress {
	p.line.noTimer = !on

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
// decimal, which is cut and not rounded, so a size never reads more than
// it is. A total of 29,500,000 bytes gives:
//
//	⠋ Downloading  ▄▄▄▄▄▄▄▄▄▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁   38%  11.2 of 29.5 MB  8s left
//	✓ Downloaded acme-1.4.2.tar.gz  29.5 MB in 7.4s
//
// Without a total the unit follows the position.
func (p Progress) WithBytes(on bool) Progress {
	p.bytes = on

	return p
}

// WithBarWidth returns a copy of the progress bar whose bar is columns
// terminal columns long. The default is 24, and a columns of 0 or less
// restores it. The bar shrinks when the output is narrower than the line,
// down to 8 columns.
func (p Progress) WithBarWidth(columns int) Progress {
	p.barWidth = max(columns, 0)

	return p
}

// WithTail returns a copy of the progress bar that shows the last lines
// lines written to its handle under the bar in the faint tone. It works
// like [Spinner.WithTail]: the tail disappears on success, and the last 10
// lines stay when the bar fails. With the default of 0, text written to
// the handle is printed above the bar as normal output.
func (p Progress) WithTail(lines int) Progress {
	p.line.tail = max(lines, 0)

	return p
}

// WithTransient returns a copy of the progress bar that vanishes when it
// is done, if on is true: Success and Stop leave no line behind. A line
// that reports a problem stays: Fail, Warning, canceled and interrupted.
// On a static output a transient bar prints no start line either. The
// default is false.
func (p Progress) WithTransient(on bool) Progress {
	p.line.transient = on

	return p
}

// WithOutput returns a copy of the progress bar that runs on o instead of
// the default output. A nil o is the default output.
func (p Progress) WithOutput(o *Output) Progress {
	p.line.out = o

	return p
}

// Start shows the progress bar at zero and returns its handle. Finish it
// with [RunningProgress.Success], [RunningProgress.Fail],
// [RunningProgress.Warning] or [RunningProgress.Stop]. Until then it keeps
// a goroutine and the cursor hidden; a deferred Stop makes sure it ends.
//
// [os.Exit] skips deferred calls, so a program finishes its bars before it
// exits that way. [Fatal] restores the terminal itself.
func (p Progress) Start() *RunningProgress {
	return &RunningProgress{line: p.line.openLine(p.newBar())}
}

// StartContext is [Progress.Start] with a context. When ctx is done before
// the bar was finished, the bar ends with the line "▲ text  canceled", or
// "▲ text  timed out" when the deadline of ctx passed.
func (p Progress) StartContext(ctx context.Context) *RunningProgress {
	return &RunningProgress{line: p.line.openLine(p.newBar()).watch(ctx)}
}

// newBar returns the state of a bar of p at zero.
func (p Progress) newBar() *barState {
	return &barState{cfg: p, total: p.total}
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

	// line is the running line, or nil for a bar that never showed: the
	// zero handle and the handle of a quiet output.
	line *liveLine
}

// running returns the line of the handle, or nil if there is none.
func (rp *RunningProgress) running() *liveLine {
	if rp == nil {
		return nil
	}

	return rp.line
}

// Add moves the bar forward by n steps. A negative n moves it back. The
// count stays between 0 and the total. Reaching the total does not end
// the bar.
func (rp *RunningProgress) Add(n int64) {
	if l := rp.running(); l != nil {
		l.move(func(b *barState) { b.pos = addClamped(b.pos, n) })
	}
}

// Set moves the bar to n steps, for work that reports its position and
// not its steps. The count stays between 0 and the total.
func (rp *RunningProgress) Set(n int64) {
	if l := rp.running(); l != nil {
		l.move(func(b *barState) { b.pos = n })
	}
}

// SetTotal changes the number of steps at which the bar is complete, for
// work whose length is only known after it started. A total below the
// position moves the bar back to the total. A total of 0 or less makes the
// bar a spinner again, which keeps counting.
func (rp *RunningProgress) SetTotal(total int64) {
	if l := rp.running(); l != nil {
		l.move(func(b *barState) { b.total = max(total, 0) })
	}
}

// Update replaces the text of the running bar. The operands are formatted
// like [fmt.Sprint].
func (rp *RunningProgress) Update(a ...any) {
	if l := rp.running(); l != nil {
		l.update(fmt.Sprint(a...))
	}
}

// SetHint replaces the hint of the running bar, see [Progress.WithHint].
// An empty hint removes it.
func (rp *RunningProgress) SetHint(hint string) {
	if l := rp.running(); l != nil {
		l.setHint(hint)
	}
}

// Write takes p as log lines of the work the bar stands for, exactly like
// [RunningSpinner.Write]: with [Progress.WithTail] the last lines show
// under the bar, without it they are printed above it. Write does not
// move the bar; to count bytes, use [RunningProgress.Reader]. Write never
// fails.
func (rp *RunningProgress) Write(p []byte) (n int, err error) {
	if l := rp.running(); l != nil {
		l.write(p)
	}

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
// A nil r gives a reader that is at its end. The reader of a bar that has
// ended still reads from r.
func (rp *RunningProgress) Reader(r io.Reader) io.Reader {
	if r == nil {
		return eof{}
	}

	if rp.running() == nil {
		return r
	}

	return &barReader{r: r, rp: rp}
}

// Success ends the bar with a success line, "✓ text". The operands are
// formatted like [fmt.Sprint] and replace the text; without operands the
// line reads the text of [Progress.WithSuccessText], or the running text.
//
// A hint follows the text: the amount of a byte bar and the elapsed time,
// as in "✓ Downloaded acme.tar.gz  29.5 MB in 7.4s". Do not repeat them in
// the text. [Progress.WithCount] and [Progress.WithTimer] switch them off.
func (rp *RunningProgress) Success(a ...any) {
	if l := rp.running(); l != nil {
		l.finish(endSuccess, a)
	}
}

// Fail ends the bar with a line that carries the error mark, "✗ text". It
// does not print an error block: print the error yourself with [Error]. The
// operands are formatted like [fmt.Sprint] and replace the text; without
// operands the line reads the text of [Progress.WithFailText], or the
// running text. The hint says how far the bar came: "7 of 50 in 4.1s".
func (rp *RunningProgress) Fail(a ...any) {
	if l := rp.running(); l != nil {
		l.finish(endFail, a)
	}
}

// Warning ends the bar with a line that carries the warning mark,
// "▲ text". The operands are formatted like [fmt.Sprint] and replace the
// text; without operands the text stays.
func (rp *RunningProgress) Warning(a ...any) {
	if l := rp.running(); l != nil {
		l.finish(endWarning, a)
	}
}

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
func (rp *RunningProgress) Stop() {
	if l := rp.running(); l != nil {
		l.finish(endStop, nil)
	}
}

// barReader is the reader of [RunningProgress.Reader].
type barReader struct {
	r  io.Reader
	rp *RunningProgress
}

func (br *barReader) Read(p []byte) (int, error) {
	n, err := br.r.Read(p)
	if n > 0 {
		br.rp.Add(int64(n))
	}

	return n, err
}

// addClamped returns pos, which is not negative, moved by n, stopped at
// the largest int64 instead of wrapping around.
func addClamped(pos, n int64) int64 {
	if n > 0 && pos > math.MaxInt64-n {
		return math.MaxInt64
	}

	return pos + n
}

// A barState is what a progress bar adds to its live line: the position,
// the total and the speed. The lock of the line guards it, except for the
// fields that say otherwise.
type barState struct {
	cfg Progress

	// pos is between 0 and total, or at least 0 without a total.
	pos, total int64

	// rate is the smoothed speed in steps per second, valid once rated is
	// set, and left the smoothed time left in seconds, valid while it is
	// above zero. sampled and sampledPos are the time and the position of
	// the last sample.
	rate       float64
	rated      bool
	left       float64
	sampled    time.Time
	sampledPos int64

	// clocked says that the time of the speed runs: from the first step,
	// and again from the first step after a stall.
	clocked bool

	// group holds the bars of the output, which line up. It is set before
	// the line runs and not changed after.
	group *barLineup

	// taskbar shows the percentage outside the terminal, nil where the
	// terminal does not.
	taskbar *taskbar
}

// rateWindow is the shortest time between two samples of the speed.
// rateSmoothing is the time over which a change of speed takes effect, and
// leftSmoothing the same for the time left, which a burst of steps would
// otherwise make jump.
const (
	rateWindow    = time.Second
	rateSmoothing = 5 * time.Second
	leftSmoothing = 3 * time.Second
)

// A bar stalls when no step arrived for stallWindow, and for the time that
// stallSteps steps take at its speed: a slow bar is not stalled between two
// of its steps.
const (
	stallWindow = 5 * time.Second
	stallSteps  = 3
)

// show gives the bar the group of its output and puts it on the taskbar,
// which w reaches. The line is not running yet, and its region may not be
// open: the bar joins the group with its first frame, when the other bars
// of the group can redraw it.
func (b *barState) show(l *liveLine, w io.Writer) {
	b.sampled = l.start
	b.group = &l.t.shared.bars

	if taskbarProgress(l.t.set.env()) {
		b.taskbar = &taskbar{w: w}
		b.taskbar.show(b.taskbarState())
	}
}

// hide takes the bar out of its group and off the taskbar. It is safe to
// call more than once, and on a nil bar.
func (b *barState) hide(l *liveLine) {
	if b == nil {
		return
	}

	b.taskbar.clear()

	if b.group == nil {
		return
	}

	for _, other := range b.group.leave(l) {
		other.region.Refresh()
	}
}

// align tells the group of the bar how wide the text of l is, and redraws
// the other bars when the longest text changed. A bar without a total has
// no bar to line up and counts as no text.
func (b *barState) align(l *liveLine) {
	if b == nil || b.group == nil {
		return
	}

	l.mu.Lock()

	if l.ended {
		l.mu.Unlock()

		return
	}

	width := 0
	if b.total > 0 {
		width = l.c.Cells(l.text)
	}

	l.mu.Unlock()

	for _, other := range b.group.setText(l, width) {
		other.region.Refresh()
	}
}

// move changes the position or the total of the bar with change, keeps
// the position in its range and redraws. It does nothing after the end.
func (l *liveLine) move(change func(b *barState)) {
	l.mu.Lock()

	if l.ended {
		l.mu.Unlock()

		return
	}

	b := l.bar
	wasBar, before := b.total > 0, b.pos

	change(b)

	b.pos = max(b.pos, 0)
	if b.total > 0 {
		b.pos = min(b.pos, b.total)
	}

	if b.pos < b.sampledPos || (!b.clocked && b.pos != before) {
		// The speed counts no steps back, and it is measured from the first
		// step on, not from the wait before it.
		b.sampled, b.sampledPos, b.clocked = time.Now(), b.pos, true
	}

	state := b.taskbarState()
	realign := wasBar != (b.total > 0)

	l.mu.Unlock()

	b.taskbar.show(state)

	if realign {
		b.align(l)
	}

	l.region.Refresh()
}

// sample measures the speed of the bar at now, once per rate window, and
// smooths it into the rate. A window lasts until a step arrives in it, so
// a bar that moves a step every few seconds gets the speed of its steps.
// The caller holds the lock.
func (b *barState) sample(now time.Time) {
	if b == nil || !b.clocked {
		return
	}

	dt := now.Sub(b.sampled)
	if dt < rateWindow {
		return
	}

	if b.pos == b.sampledPos {
		if b.rated && dt >= stallWindow && dt.Seconds()*b.rate >= stallSteps {
			// The work stalls: no estimate is better than one that grows
			// with every second of waiting. The speed stays as it was, and
			// it is measured anew from the first step after the stall.
			b.left, b.clocked = 0, false
		}

		return
	}

	speed := float64(b.pos-b.sampledPos) / dt.Seconds()
	b.sampled, b.sampledPos = now, b.pos

	if b.rated {
		b.rate += (speed - b.rate) * smoothing(dt, rateSmoothing)
	} else {
		b.rate, b.rated = speed, true
	}

	if b.rate <= 0 || b.total <= b.pos {
		b.left = 0

		return
	}

	left := float64(b.total-b.pos) / b.rate

	if b.left > 0 && b.left <= maxEstimate.Seconds() {
		// The last estimate counts down with the time that passed, and
		// moves toward the new one at the pace of leftSmoothing.
		counted := max(b.left-dt.Seconds(), 0)
		left = counted + (left-counted)*smoothing(dt, leftSmoothing)
	}

	b.left = left
}

// smoothing returns the share of a new value that an average takes in
// after dt, for an average that follows a change within about tau.
func smoothing(dt, tau time.Duration) float64 {
	return 1 - math.Exp(-dt.Seconds()/tau.Seconds())
}

// full reports whether the bar has a total and reached it. A nil bar is no
// bar. The caller holds the lock.
func (b *barState) full() bool {
	return b != nil && b.total > 0 && b.pos == b.total
}

// percent returns the share of the total that is done, in whole percent,
// cut so that 100 means done. The bar has a total. The caller holds the
// lock.
func (b *barState) percent() int {
	// pos*100 overflows int64 for large byte counts. Both are positive,
	// and the quotient is at most 100.
	hi, lo := bits.Mul64(uint64(b.pos), 100)    //nolint:gosec // pos is not negative
	q, _ := bits.Div64(hi, lo, uint64(b.total)) //nolint:gosec // total is positive

	return int(q) //nolint:gosec // q is at most 100
}

// width returns the width of the bar in cells.
func (b *barState) width() int {
	if b.cfg.barWidth > 0 {
		return b.cfg.barWidth
	}

	return defaultBarWidth
}

// barLine returns the running line of a progress bar after its mark for
// room cells. The caller holds the lock.
func (l *liveLine) barLine(c Canvas, room int) string {
	b := l.bar

	var (
		parts   barParts
		details []string
	)

	parts.text = l.text

	if b.total > 0 {
		parts.ratio = float64(b.pos) / float64(b.total)
		parts.width = b.width()
		parts.tone = l.tone()

		if !b.cfg.noPercentage {
			parts.percent = strconv.Itoa(b.percent()) + "%"
		}

		if !b.cfg.noCount {
			details = append(details, b.count())
		}

		if !b.cfg.noETA {
			details = append(details, b.estimate())
		}
	} else {
		if !b.cfg.noCount && b.pos > 0 {
			details = append(details, b.amountOf(b.pos, b.pos))
		}

		details = append(details, l.elapsed())
	}

	parts.details = joinKept(append(details, l.hint), detailGap)
	parts.wideDetails = c.Cells(parts.details)

	if b.total > 0 && b.group != nil && !l.ended {
		// The group decides for all its bars, after what each reported
		// last: the frames of the others are at most one turn old. A bar
		// joins the group with its first frame, and an ended one does
		// not join again.
		parts.pad, parts.wideDetails = b.group.fit(l, c.Cells(l.text), parts.wideDetails)
	}

	return parts.fit(c, room)
}

// amount returns how far a progress bar came, for its final line, where it
// tells something the text does not: "7 of 50" for a bar short of its
// total, the size of a byte bar, the count of a bar without a total. It is
// "" for a spinner and with the count switched off. The caller holds the
// lock.
func (l *liveLine) amount() string {
	b := l.bar

	switch {
	case b == nil || b.cfg.noCount:
		return ""
	case b.total <= 0:
		if b.pos == 0 {
			return ""
		}

		return b.amountOf(b.pos, b.pos)

	case !b.full():
		return b.count()
	case b.cfg.bytes:
		return b.amountOf(b.total, b.total)
	}

	return ""
}

// count returns the position and the total, "7 of 50" or "11.2 of
// 29.5 MB". The caller holds the lock.
func (b *barState) count() string {
	if !b.cfg.bytes {
		return chart.Thousands(b.pos) + " of " + chart.Thousands(b.total)
	}

	unit := sizeUnit(b.total)

	return sizeIn(b.pos, unit) + " of " + sizeIn(b.total, unit) + " " + sizeUnits[unit]
}

// amountOf returns n as a count, or as a size in the unit that scale
// calls for when the bar counts bytes.
func (b *barState) amountOf(n, scale int64) string {
	if !b.cfg.bytes {
		return chart.Thousands(n)
	}

	unit := sizeUnit(scale)

	return sizeIn(n, unit) + " " + sizeUnits[unit]
}

// estimate returns the time left as "8s left", or "" while the speed is
// unknown and once the bar is full. The caller holds the lock.
func (b *barState) estimate() string {
	if b.left <= 0 || b.pos >= b.total {
		return ""
	}

	seconds := math.Ceil(b.left)
	if seconds > maxEstimate.Seconds() {
		return ""
	}

	d := time.Duration(seconds) * time.Second
	if d < 10*time.Second {
		// Whole seconds: tenths of an estimate would flicker.
		return strconv.Itoa(int(seconds)) + "s left"
	}

	return durationText(d) + " left"
}

// maxEstimate is the longest time left a bar shows. A speed that promises
// more is too slow to tell anything.
const maxEstimate = 100 * time.Hour

// sizeUnits are the decimal units of a byte count.
var sizeUnits = [...]string{"B", "kB", "MB", "GB", "TB"}

// sizeUnit returns the index of the unit in sizeUnits that n bytes are
// written in: the largest that n reaches one of.
func sizeUnit(n int64) int {
	unit := 0

	for n >= 1000 && unit < len(sizeUnits)-1 {
		n /= 1000
		unit++
	}

	return unit
}

// sizeIn returns n bytes as a number in the unit with index unit of
// sizeUnits, without the unit: bytes as they are, larger units with one
// decimal that is cut, not rounded. Zero is "0" in every unit.
func sizeIn(n int64, unit int) string {
	if unit == 0 || n == 0 {
		return chart.Thousands(n)
	}

	tenth := int64(100)
	for range unit - 1 {
		tenth *= 1000
	}

	tenths := n / tenth

	return chart.Thousands(tenths/10) + "." + strconv.FormatInt(tenths%10, 10)
}

// barParts are the pieces of the running line of a progress bar.
type barParts struct {
	// text is the clean text, and pad the cells it is padded to so that
	// the bars of a group line up.
	text string
	pad  int

	// width is the width of the bar, 0 for a bar without a total, which
	// has neither bar nor percentage.
	ratio   float64
	width   int
	tone    Tone
	percent string

	// details are the faint details behind the bar, and wideDetails the
	// cells of the widest details in the group, which decide for every
	// bar of the group whether details show.
	details     string
	wideDetails int
}

// fit returns the line for room cells, 0 for no limit. A line that does
// not fit gives up room in this order: the bar shrinks to minBarWidth, the
// details go and the bar takes back the room they leave, the padding and
// then the text are cut down to minBarText, the bar goes, and the text is
// cut to the room. The bars of a group take the same steps, because pad
// and wideDetails are the same for all of them.
func (p barParts) fit(c Canvas, room int) string {
	textCells := c.Cells(p.text)
	pad := max(p.pad, textCells)

	// frame is what the bar takes besides its cells: the gap before it and
	// the percentage.
	frame := 0
	if p.width > 0 {
		frame = len(hintGap)
		if p.percent != "" {
			frame += len(hintGap) + percentCells
		}
	}

	detailCells := 0
	if details := max(p.wideDetails, c.Cells(p.details)); details > 0 {
		detailCells = len(hintGap) + details
	}

	if room <= 0 || pad+frame+p.width+detailCells <= room {
		return p.line(c, pad, p.width, true)
	}

	if p.width > 0 {
		least := min(p.width, minBarWidth)

		if width := room - pad - frame - detailCells; width >= least {
			return p.line(c, pad, width, true)
		}

		if width := room - pad - frame; width >= least {
			return p.line(c, pad, min(width, p.width), false)
		}

		if left := room - frame - least; left >= min(textCells, minBarText) {
			return p.line(c, min(pad, left), least, false)
		}
	}

	return c.Truncate(p.text, room)
}

// percentCells is the width the percentage is right-aligned in.
const percentCells = 4

// line returns the line with the text in cells cells, padded or cut, the
// bar width cells wide and the details, if with is set.
func (p barParts) line(c Canvas, cells, width int, withDetails bool) string {
	var b strings.Builder

	if textCells := c.Cells(p.text); textCells > cells {
		b.WriteString(c.Truncate(p.text, cells))
	} else {
		b.WriteString(p.text)

		if width > 0 {
			b.WriteString(strings.Repeat(" ", cells-textCells))
		}
	}

	if width > 0 {
		b.WriteString(hintGap + drawBar(c, p.ratio, width, p.tone))

		if p.percent != "" {
			b.WriteString(hintGap + strings.Repeat(" ", max(percentCells-len(p.percent), 0)) + p.percent)
		}
	}

	if withDetails && p.details != "" {
		b.WriteString(hintGap + c.Sprint(ToneFaint, p.details))
	}

	return b.String()
}

// A barLineup holds the progress bars that run on one output, so that they
// line up: their texts are padded to the longest, and they take one bar
// width and one decision whether the details show, made for the widest
// details. Its methods are safe for concurrent use. It never calls into a
// line, so a line may call it with its own lock held.
type barLineup struct {
	mu      sync.Mutex
	members map[*liveLine]barSize
}

// A barSize is what a bar reports to its group: the cells of its text, 0
// for a bar without a total, and the cells of its details.
type barSize struct {
	text, details int
}

// setText records text as the text width of l, a line of the group, and
// returns the other lines of the group if that changed the widest text. A
// line that has not joined, or has left, stays out.
func (g *barLineup) setText(l *liveLine, text int) []*liveLine {
	g.mu.Lock()
	defer g.mu.Unlock()

	size, ok := g.members[l]
	if !ok {
		return nil
	}

	before, _ := g.widest()

	size.text = text
	g.members[l] = size

	if after, _ := g.widest(); after == before {
		return nil
	}

	return g.others(l)
}

// fit records text and details as the widths of l, which joins the group
// if it is new, and returns the widest text and the widest details of the
// group.
func (g *barLineup) fit(l *liveLine, text, details int) (wideText, wideDetails int) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.members == nil {
		g.members = map[*liveLine]barSize{}
	}

	g.members[l] = barSize{text: text, details: details}

	return g.widest()
}

// leave takes l out of the group, and returns the other lines of the group
// if that changed the widest text.
func (g *barLineup) leave(l *liveLine) []*liveLine {
	g.mu.Lock()
	defer g.mu.Unlock()

	if _, ok := g.members[l]; !ok {
		return nil
	}

	before, _ := g.widest()
	delete(g.members, l)

	if after, _ := g.widest(); after == before {
		return nil
	}

	return g.others(l)
}

// widest returns the widest text and the widest details in the group. The
// caller holds the lock.
func (g *barLineup) widest() (text, details int) {
	for _, size := range g.members {
		text, details = max(text, size.text), max(details, size.details)
	}

	return text, details
}

// others returns the lines of the group other than l. The caller holds the
// lock.
func (g *barLineup) others(l *liveLine) []*liveLine {
	others := make([]*liveLine, 0, len(g.members))

	for other := range g.members {
		if other != l {
			others = append(others, other)
		}
	}

	return others
}

// A taskbar shows the state of a progress bar on the tab or the taskbar of
// the terminal, with the sequence OSC 9;4. Its methods are safe for
// concurrent use and do nothing on a nil taskbar.
type taskbar struct {
	mu sync.Mutex

	// w is the terminal. The sequence moves no cursor and prints nothing,
	// so it goes there directly and not through the screen, which would
	// hold it back as an unfinished line.
	w io.Writer

	// last is the sequence written last, and done is set once the state
	// is cleared: nothing is shown after that.
	last string
	done bool
}

// The states of OSC 9;4 that a progress bar uses.
const (
	taskbarClear         = "\x1b]9;4;0;0\x1b\\"
	taskbarIndeterminate = "\x1b]9;4;3;0\x1b\\"
)

// taskbarState returns the sequence for the state of the bar. The caller
// holds the lock.
func (b *barState) taskbarState() string {
	if b.total <= 0 {
		return taskbarIndeterminate
	}

	return "\x1b]9;4;1;" + strconv.Itoa(b.percent()) + "\x1b\\"
}

// show writes the state seq if it differs from the last one.
func (tb *taskbar) show(seq string) {
	if tb == nil {
		return
	}

	tb.mu.Lock()
	defer tb.mu.Unlock()

	if tb.done || seq == tb.last {
		return
	}

	tb.last = seq

	// The state is a hint outside the terminal. A write that fails here
	// fails for the screen as well, which reports it.
	_, _ = io.WriteString(tb.w, seq)
}

// clear takes the state away, once.
func (tb *taskbar) clear() {
	if tb == nil {
		return
	}

	tb.mu.Lock()
	defer tb.mu.Unlock()

	if tb.done {
		return
	}

	tb.done = true

	// See show for why the error does not matter.
	_, _ = io.WriteString(tb.w, taskbarClear)
}

// taskbarProgress reports whether the terminal shows OSC 9;4 as progress
// on its tab or taskbar: Windows Terminal, which sets WT_SESSION, ConEmu,
// which sets ConEmuANSI, and Ghostty. Other terminals do not get the
// sequence, because some of them take OSC 9 for a desktop notification.
func taskbarProgress(env term.Env) bool {
	if v, _ := env("WT_SESSION"); v != "" {
		return true
	}

	if v, _ := env("ConEmuANSI"); v == "ON" {
		return true
	}

	v, _ := env("TERM_PROGRAM")

	return v == "ghostty"
}
