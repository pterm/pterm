package pterm

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/pterm/pterm/internal/screen"
)

// failTail is the number of log lines that stay under a failed live line,
// however few were showing while it ran: a failure needs more context than
// a glance.
const failTail = 10

// An ending says how a live line ended, which decides the mark, the tone
// and the hint of the line it leaves.
type ending int

const (
	endSuccess ending = iota
	endFail
	endWarning
	endStop
	endCanceled
	endTimedOut
	endInterrupted
)

// A liveLine is a running live printer of one line: a turning mark, a text,
// a faint hint and, if asked for, the last lines of a log under it. It owns
// one region of the screen and the goroutine that advances the animation.
//
// It is the state behind a [RunningSpinner] and a [RunningProgress]. A
// progress bar is the same line with a bar between text and hint, and ends
// the same way.
//
// Text reaches a liveLine clean: its methods clean what the caller passes
// in, so the view only fits and never cleans.
type liveLine struct {
	cfg    Spinner
	t      target
	c      Canvas
	region *screen.Region
	start  time.Time

	// place is where the line stands in the rhythm of an open flow.
	place railPlace

	// quit is closed when the line ends, and gone when the animation
	// goroutine has returned.
	quit, gone chan struct{}

	mu sync.Mutex

	text, hint string

	// tail holds the newest log lines, the last one last, and partial the
	// text behind the last line break.
	tail    []string
	partial string

	frame int
	ended bool

	// finished is closed when the ending has left its final line and
	// released the region. finish makes it when it sets ended.
	finished chan struct{}

	// handled is closed when the screen is done with the signal that ended
	// the line, nil when no signal did.
	handled <-chan struct{}

	// bar is the state of a progress bar, nil for a spinner.
	bar *barState

	// detach stops the watch of the context the line was started with.
	detach func() bool
}

// startLine shows s on its output and returns the running line, or nil on
// a quiet output, which shows no live printer at all.
func (s Spinner) startLine() *liveLine {
	return s.openLine(nil)
}

// openLine is [Spinner.startLine] for a line that shows bar, if it is not
// nil, between its text and its hint.
func (s Spinner) openLine(bar *barState) *liveLine {
	live := s.out.liveStream()

	t := s.out.target(live)
	if t.set.quiet {
		return nil
	}

	l := &liveLine{
		cfg:   s,
		t:     t,
		c:     t.canvas(),
		start: time.Now(),
		quit:  make(chan struct{}),
		gone:  make(chan struct{}),
		bar:   bar,
	}

	l.text = t.look.cleanLine(s.text)
	l.hint = t.look.cleanLine(s.hint)

	t.shared.live.Add(1)

	if bar != nil && t.live {
		// The bar is in its group and on the taskbar before the first
		// frame asks for either.
		bar.show(l, t.set.writer(live))
	}

	l.place = t.settle(pieceMark, func() {
		l.region = t.sw.Open(screen.Options{
			// A reader of piped output sees that the work started, unless
			// the spinner is meant to leave nothing.
			Announce: !s.transient,
			OnInterrupt: func() {
				l.interrupted()
				t.shared.interrupted()
			},
		})
	})

	if t.live {
		l.region.SetFunc(l.view)

		go l.animate()
	} else {
		// A static region prints the first line of this content and its
		// final content. It is the one place where a live line looks at the
		// mode: the start line carries the pending mark, which no frame of
		// the animation is.
		l.region.Set(markLine(l.c, l.c.Glyph(GlyphPending), ToneFaint, false, l.text, ""))
		close(l.gone)
	}

	return l
}

// watch ends the line as canceled or timed out when ctx is done before the
// line ended. A nil line and a nil ctx have nothing to watch.
func (l *liveLine) watch(ctx context.Context) *liveLine {
	if l == nil || ctx == nil {
		return l
	}

	// A context that is done already ends the line here and not on a
	// goroutine, so that nothing the caller does next can end it first.
	if ctx.Err() != nil {
		l.finish(endingOf(ctx), nil)

		return l
	}

	detach := context.AfterFunc(ctx, func() { l.finish(endingOf(ctx), nil) })

	l.mu.Lock()
	l.detach = detach
	l.mu.Unlock()

	return l
}

// endingOf returns how a line ends whose context is done: timed out if its
// deadline passed, canceled otherwise.
func endingOf(ctx context.Context) ending {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return endTimedOut
	}

	return endCanceled
}

// animate advances the frames until the line ends or the screen closes its
// region, as it does for a signal.
func (l *liveLine) animate() {
	defer close(l.gone)

	ticker := time.NewTicker(l.frameSet().interval)
	defer ticker.Stop()

	for {
		select {
		case <-l.quit:
			return
		case <-l.region.Done():
			// The screen closed the region for a signal or for Restore.
			// What the bar showed outside the region goes with it.
			l.bar.hide(l)

			return

		case now := <-ticker.C:
			l.mu.Lock()
			l.frame++
			l.bar.sample(now)
			l.mu.Unlock()

			l.region.Refresh()
		}
	}
}

// view returns the running line for the room the screen gives it. It runs
// on a goroutine of the screen, so it only reads the state and calls nothing
// of the caller's.
func (l *liveLine) view(size screen.Size) screen.Content {
	l.mu.Lock()
	defer l.mu.Unlock()

	// The flow the line opened in may have closed since.
	c := l.t.markCanvas(l.c)

	cols := viewCols(l.t, size)

	frames := l.frameSet().frames
	mark := c.SprintStyle(Style{fg: l.tone(), bold: true}, frames[l.frame%len(frames)]) + " "

	// On the rail of a flow the mark takes the place of the rail.
	room := 0
	if cols > 0 && c.rail {
		room = cols
	} else if cols > 0 {
		room = max(cols-c.Cells(mark), 1)
	}

	if cols > 0 && !c.rail && cols <= c.Cells(mark) {
		// Not even the space behind the mark fits, and a cut text would
		// wrap onto a row of its own.
		return screen.Content{Mark: strings.TrimSuffix(mark, " ")}
	}

	var text string

	if l.bar != nil {
		text = l.barLine(c, room)
	} else {
		text = fitLive(c, l.text, joinHint(l.hint, l.elapsed()), room)
	}

	shown := l.tail
	if len(shown) > l.cfg.tail {
		shown = shown[len(shown)-l.cfg.tail:]
	}

	return screen.Content{Mark: mark, Text: text + tailLines(c, shown, room)}
}

// tone returns the tone of the running mark.
func (l *liveLine) tone() Tone {
	if l.cfg.hasTone {
		return l.cfg.tone
	}

	return ToneAccent
}

// tailLines returns the log lines under a live line: faint, two cells in
// from its text, each cut to the room. The result starts with a line break
// if there are lines.
func tailLines(c Canvas, lines []string, room int) string {
	var b strings.Builder

	for _, line := range lines {
		if room > 0 {
			line = c.Truncate(line, max(room-c.Cells(tailIndent), 1))
		}

		b.WriteString("\n" + tailIndent + c.Sprint(ToneFaint, line))
	}

	return b.String()
}

// tailIndent sets the log lines of a live line apart from its text.
const tailIndent = "  "

// joinHint returns the parts of a hint that are not empty, joined by a
// comma.
func joinHint(parts ...string) string {
	return joinKept(parts, ", ")
}

// joinKept returns the parts that are not empty, joined by sep.
func joinKept(parts []string, sep string) string {
	kept := parts[:0:0]

	for _, part := range parts {
		if part != "" {
			kept = append(kept, part)
		}
	}

	return strings.Join(kept, sep)
}

// update replaces the text of the running line.
func (l *liveLine) update(text string) {
	l.mu.Lock()
	l.text = l.t.look.cleanLine(text)
	l.mu.Unlock()

	// The group of a progress bar learns the new width first, so that the
	// frame of this line pads to the right length.
	l.bar.align(l)
	l.region.Refresh()
}

// setHint replaces the hint of the running line.
func (l *liveLine) setHint(hint string) {
	l.mu.Lock()
	l.hint = l.t.look.cleanLine(hint)
	l.mu.Unlock()

	l.region.Refresh()
}

// write takes p as log lines. With a tail they show under the line, and
// without one they are normal output of the screen, which prints it above
// the line.
func (l *liveLine) write(p []byte) {
	if l.cfg.tail <= 0 {
		l.t.write(string(p))

		return
	}

	l.mu.Lock()

	lines := strings.Split(l.partial+string(p), "\n")
	l.partial = lines[len(lines)-1]

	for _, line := range lines[:len(lines)-1] {
		l.log(line)
	}

	l.mu.Unlock()

	l.region.Refresh()
}

// log appends one line to the tail and forgets the lines that neither the
// running line nor a failure would show. The caller holds the lock.
func (l *liveLine) log(line string) {
	l.tail = append(l.tail, l.t.look.cleanLine(strings.TrimSuffix(line, "\r")))

	if keep := max(l.cfg.tail, failTail); len(l.tail) > keep {
		l.tail = append(l.tail[:0], l.tail[len(l.tail)-keep:]...)
	}
}

// interrupted is the OnInterrupt of the region: SIGINT or SIGTERM arrived.
func (l *liveLine) interrupted() {
	l.mu.Lock()
	l.handled = screen.Interrupting()
	l.mu.Unlock()

	l.end(endInterrupted, nil)
}

// finish ends the line the way end says, see [liveLine.end]. When a
// signal ended the line, finish returns only once the screen has passed
// the signal on: a program without a handler for it ends then, and does
// not go on to exit with status 0.
func (l *liveLine) finish(end ending, a []any) {
	l.end(end, a)

	l.mu.Lock()
	handled := l.handled
	l.mu.Unlock()

	if handled != nil {
		<-handled
	}
}

// end ends the line the way end says and leaves its final line, or
// nothing. a are the operands of the final method, which replace the text.
//
// Only the first call ends the line. Every call returns only after the
// final line is written, the region is released and the animation
// goroutine has exited, whoever started the ending: a verb of the handle,
// the watcher of the context or the interrupt path. A later call waits for
// the first one. end holds no lock of its own while it calls into the
// screen, which runs the interrupt callbacks without its lock, so a call
// from there and one from another goroutine cannot block each other.
func (l *liveLine) end(end ending, a []any) {
	l.mu.Lock()

	if l.ended {
		finished := l.finished
		l.mu.Unlock()

		<-finished

		return
	}

	l.ended = true
	l.finished = make(chan struct{})

	if l.partial != "" {
		l.log(l.partial)
		l.partial = ""
	}

	final, tail := l.final(end, a)
	detach := l.detach

	l.mu.Unlock()

	if detach != nil {
		detach()
	}

	close(l.quit)

	switch {
	case final.Mark == "" && final.Text == "":
		l.region.Erase()
	case l.t.live:
		// The log stays where it stood, under the line.
		final.Text += tailLines(l.c, tail, 0)
		l.t.settled(pieceMark, l.place, func() { l.region.Finish(final) })
	default:
		// Static output is a transcript: the log of the work comes before
		// the line that says how it ended.
		if len(tail) > 0 {
			l.t.write(strings.TrimPrefix(tailLines(l.c, tail, 0), "\n") + "\n")
		}

		l.t.settled(pieceMark, l.place, func() { l.region.Finish(final) })
	}

	<-l.gone

	l.bar.hide(l)
	l.t.shared.live.Add(-1)
	close(l.finished)
}

// final returns the line that the ending leaves and the log lines that stay
// with it. The zero content means that nothing stays. The caller holds the
// lock.
func (l *liveLine) final(end ending, a []any) (line screen.Content, tail []string) {
	c := l.c

	text := l.text
	if len(a) > 0 {
		text = l.t.look.cleanLine(fmt.Sprint(a...))
	}

	var (
		glyph = GlyphWarning
		tone  = ToneWarning
		muted = true
		hint  string
	)

	if end == endStop && l.bar.full() {
		end = endSuccess
	}

	switch end {
	case endSuccess:
		if l.cfg.transient {
			return screen.Content{}, nil
		}

		if len(a) == 0 && l.cfg.successText != "" {
			text = l.t.look.cleanLine(l.cfg.successText)
		}

		glyph, tone, muted = GlyphSuccess, ToneSuccess, false
		hint = joinHint(l.hint, l.result())

	case endFail:
		if len(a) == 0 && l.cfg.failText != "" {
			text = l.t.look.cleanLine(l.cfg.failText)
		}

		glyph, tone, muted = GlyphError, ToneDanger, false
		hint = joinHint(l.hint, l.result())

		tail = l.tail
		if len(tail) > failTail {
			tail = tail[len(tail)-failTail:]
		}

	case endWarning:
		muted = false
		hint = joinHint(l.hint, l.result())
	case endStop:
		if l.cfg.transient {
			return screen.Content{}, nil
		}

		glyph, tone = GlyphPending, ToneFaint
		hint = "stopped"

		if amount := l.amount(); amount != "" {
			hint += " at " + amount
		}

		if elapsed := l.elapsed(); elapsed != "" {
			hint += " after " + elapsed
		}

		hint = joinHint(l.hint, hint)

	case endCanceled:
		hint = "canceled"
	case endTimedOut:
		hint = "timed out"
	case endInterrupted:
		hint = "interrupted"
	}

	return markLine(c, c.Glyph(glyph), tone, muted, text, hint), tail
}

// result returns what the final line of a verdict says after the hint: the
// elapsed time and, for a progress bar, how far it came, "7 of 50 in
// 4.1s". The caller holds the lock.
func (l *liveLine) result() string {
	amount, elapsed := l.amount(), l.elapsed()

	if amount != "" && elapsed != "" {
		return amount + " in " + elapsed
	}

	return amount + elapsed
}
