package pterm

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pterm/pterm/internal/screen"
)

// failTail is the number of log lines that stay under a failed live line,
// however few were showing while it ran: a failure needs more context than
// a glance.
const failTail = 10

// minLiveText is the least room the text of a live line keeps before its
// hint is dropped to make space.
const minLiveText = 10

// braille is the default animation of a live line: a dot that turns in
// one braille cell. Few monospace fonts carry braille, so terminals draw it
// from a fallback font; the ASCII form is the way out where that fails.
var braille = glyphFrames{
	unicode: frameSet{
		frames:   []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"},
		interval: 80 * time.Millisecond,
	},
	ascii: frameSet{
		frames:   []string{"|", "/", "-", "\\"},
		interval: 130 * time.Millisecond,
	},
}

// glyphFrames are the frames of an animation in both glyph forms.
type glyphFrames struct {
	unicode, ascii frameSet
}

// A frameSet is the frames of an animation in one glyph form and how long
// each one shows. An interval of 0 means the interval of the default set.
type frameSet struct {
	frames   []string
	interval time.Duration
}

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
// It is the state behind a [RunningSpinner]. A progress bar is the same
// line with a bar between text and hint, and ends the same way.
//
// Text reaches a liveLine clean: its methods clean what the caller passes
// in, so the view only fits and never cleans.
type liveLine struct {
	cfg    Spinner
	t      target
	c      Canvas
	region *screen.Region
	start  time.Time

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

	// detach stops the watch of the context the line was started with.
	detach func() bool
}

// startLine shows s on its output and returns the running line, or nil on
// a quiet output, which shows no live printer at all.
func (s Spinner) startLine() *liveLine {
	t := s.out.target(s.out.liveStream())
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
	}

	l.text = t.look.cleanLine(s.text)
	l.hint = t.look.cleanLine(s.hint)

	t.shared.live.Add(1)

	l.region = t.sw.Open(screen.Options{
		// A reader of piped output sees that the work started, unless the
		// spinner is meant to leave nothing.
		Announce:    !s.transient,
		OnInterrupt: func() { l.finish(endInterrupted, nil) },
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
			return
		case <-ticker.C:
			l.mu.Lock()
			l.frame++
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

	c := l.c

	// The screen redraws by the real size of the terminal. A layout width
	// that is pinned below it still limits the line.
	cols := size.Cols
	if pinned := l.t.pinned; pinned > 0 && (cols == 0 || pinned < cols) {
		cols = pinned
	}

	frames := l.frameSet().frames
	mark := c.SprintStyle(Style{fg: l.tone(), bold: true}, frames[l.frame%len(frames)]) + " "

	room := 0
	if cols > 0 {
		room = max(cols-c.Cells(mark), 1)
	}

	hint := joinHint(l.hint, l.elapsed())
	text := fitLive(c, l.text, hint, room)

	shown := l.tail
	if len(shown) > l.cfg.tail {
		shown = shown[len(shown)-l.cfg.tail:]
	}

	return screen.Content{Mark: mark, Text: text + tailLines(c, shown, room)}
}

// frameSet returns the animation in the glyph form of the output: the
// frames of [Spinner.WithFrames] if it set any for that form, the default
// ones otherwise, shown for the interval of [Spinner.WithInterval] or of
// the set. The frames of the caller are cleaned to one line each, and a
// frame that takes no cell is left out.
func (l *liveLine) frameSet() frameSet {
	set, def := l.cfg.frames.unicode, braille.unicode
	if l.c.lk().ascii {
		set, def = l.cfg.frames.ascii, braille.ascii
	}

	frames := make([]string, 0, len(set.frames))

	for _, frame := range set.frames {
		if frame = l.t.look.cleanLine(frame); l.c.Cells(frame) > 0 {
			frames = append(frames, frame)
		}
	}

	set.frames = frames
	if len(set.frames) == 0 {
		set.frames = def.frames
	}

	switch {
	case l.cfg.interval > 0:
		set.interval = l.cfg.interval
	case set.interval <= 0:
		set.interval = def.interval
	}

	return set
}

// tone returns the tone of the running mark.
func (l *liveLine) tone() Tone {
	if l.cfg.hasTone {
		return l.cfg.tone
	}

	return ToneAccent
}

// elapsed returns the time the line has run as text, or "" while it is
// under a second or the timer is off.
func (l *liveLine) elapsed() string {
	if l.cfg.noTimer {
		return ""
	}

	d := time.Since(l.start)
	if d < time.Second {
		return ""
	}

	return durationText(d)
}

// fitLive returns text and hint as one line of at most room cells. A live
// line never wraps: the text is cut first, and the hint goes when the text
// would be left with too little. A room of 0 cuts nothing.
func fitLive(c Canvas, text, hint string, room int) string {
	withHint := func(text string) string {
		if hint == "" {
			return text
		}

		return text + hintGap + c.Sprint(ToneFaint, hint)
	}

	if room <= 0 {
		return withHint(text)
	}

	need := c.Cells(text)
	behind := 0

	if hint != "" {
		behind = c.Cells(hintGap) + c.Cells(hint)
	}

	if need+behind <= room {
		return withHint(text)
	}

	if left := room - behind; hint != "" && left >= min(need, minLiveText) {
		return withHint(c.Truncate(text, left))
	}

	return c.Truncate(text, room)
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
	kept := parts[:0:0]

	for _, part := range parts {
		if part != "" {
			kept = append(kept, part)
		}
	}

	return strings.Join(kept, ", ")
}

// durationText returns d the way PTerm writes a time that passed: 850ms,
// 3.2s below ten seconds, 42s, 1m 12s, 1h 4m. It cuts and does not round,
// so a time never reads longer than it was.
func durationText(d time.Duration) string {
	switch {
	case d < time.Second:
		return strconv.FormatInt(d.Milliseconds(), 10) + "ms"
	case d < 10*time.Second:
		tenths := d / (100 * time.Millisecond)

		return fmt.Sprintf("%d.%ds", tenths/10, tenths%10)

	case d < time.Minute:
		return fmt.Sprintf("%ds", d/time.Second)
	case d < time.Hour:
		return fmt.Sprintf("%dm %ds", d/time.Minute, d%time.Minute/time.Second)
	}

	return fmt.Sprintf("%dh %dm", d/time.Hour, d%time.Hour/time.Minute)
}

// update replaces the text of the running line.
func (l *liveLine) update(text string) {
	l.mu.Lock()
	l.text = l.t.look.cleanLine(text)
	l.mu.Unlock()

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

// finish ends the line the way end says and leaves its final line, or
// nothing. a are the operands of the final method, which replace the text.
//
// Only the first call ends the line. Every call returns only after the
// final line is written, the region is released and the animation
// goroutine has exited, whoever started the ending: a verb of the handle,
// the watcher of the context or the interrupt path. A later call waits for
// the first one. finish holds no lock of its own while it calls into the
// screen, which runs the interrupt callbacks without its lock, so a call
// from there and one from another goroutine cannot block each other.
func (l *liveLine) finish(end ending, a []any) {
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
		l.region.Finish(final)
	default:
		// Static output is a transcript: the log of the work comes before
		// the line that says how it ended.
		if len(tail) > 0 {
			l.t.write(strings.TrimPrefix(tailLines(l.c, tail, 0), "\n") + "\n")
		}

		l.region.Finish(final)
	}

	<-l.gone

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

	switch end {
	case endSuccess:
		if l.cfg.transient {
			return screen.Content{}, nil
		}

		if len(a) == 0 && l.cfg.successText != "" {
			text = l.t.look.cleanLine(l.cfg.successText)
		}

		glyph, tone, muted = GlyphSuccess, ToneSuccess, false
		hint = joinHint(l.hint, l.elapsed())

	case endFail:
		if len(a) == 0 && l.cfg.failText != "" {
			text = l.t.look.cleanLine(l.cfg.failText)
		}

		glyph, tone, muted = GlyphError, ToneDanger, false
		hint = joinHint(l.hint, l.elapsed())

		tail = l.tail
		if len(tail) > failTail {
			tail = tail[len(tail)-failTail:]
		}

	case endWarning:
		muted = false
		hint = joinHint(l.hint, l.elapsed())
	case endStop:
		if l.cfg.transient {
			return screen.Content{}, nil
		}

		glyph, tone = GlyphPending, ToneFaint
		hint = "stopped"

		if elapsed := l.elapsed(); elapsed != "" {
			hint = "stopped after " + elapsed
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
