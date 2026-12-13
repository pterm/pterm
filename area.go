package pterm

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/pterm/pterm/internal/screen"
)

// The sequences that enter and leave the alternate screen of the terminal.
// Entering saves the cursor and starts with an empty screen, with the
// cursor at the top; leaving brings back the screen and the cursor as they
// were.
const (
	altScreenEnter = "\x1b[?1049h\x1b[H"
	altScreenLeave = "\x1b[?1049l"
)

// An Area is a region of the terminal whose content you replace as often as
// you like: a dashboard, a clock, a table that refreshes.
//
//	area := pterm.NewArea().Start()
//	defer area.Stop()
//	for range ticker.C {
//		area.Update(pterm.NewTable(snapshot()).WithHeader(true))
//	}
//
// An area draws nothing of its own around the content. Content that is
// taller than the terminal shows its first lines and a line that counts
// the others; the last content is printed whole when the area stops.
//
// On a static output nothing is drawn while the area runs, and Stop prints
// the last content once.
//
// The zero Area is the area [NewArea] returns.
type Area struct {
	out *Output

	fullscreen, center, transient bool
}

// NewArea returns an area that is as high as its content and sits below
// the output printed so far.
func NewArea() Area {
	return Area{}
}

// WithFullscreen returns a copy of the area that takes over the whole
// terminal on the alternate screen when on is true. The previous terminal
// content comes back when the area stops, and the area leaves nothing.
// Where nothing can be redrawn there is no alternate screen, and Stop
// prints the last content like that of any area. The default is false.
func (a Area) WithFullscreen(on bool) Area {
	a.fullscreen = on

	return a
}

// WithCenter returns a copy of the area that centers its content
// horizontally when on is true, and vertically as well when the area is
// fullscreen. The content is centered as one block, so its lines keep
// their alignment among each other. Where the width is unknown, nothing
// is centered. The default is false.
func (a Area) WithCenter(on bool) Area {
	a.center = on

	return a
}

// WithTransient returns a copy of the area that vanishes when it stops, if
// on is true: Stop leaves nothing on the screen, and on a static output
// nothing is printed at all. The default is false: the last content
// stays. A fullscreen area leaves nothing either way.
func (a Area) WithTransient(on bool) Area {
	a.transient = on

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
//
// [os.Exit] skips deferred calls, so a program stops its areas before it
// exits that way. [Fatal] restores the terminal itself.
func (a Area) Start() *RunningArea {
	return &RunningArea{area: a.open()}
}

// StartContext is [Area.Start] with a context: when ctx is done, the area
// stops as if by [RunningArea.Stop]. An area has no line of its own, so it
// leaves no "canceled" line.
func (a Area) StartContext(ctx context.Context) *RunningArea {
	return &RunningArea{area: a.open().watch(ctx)}
}

// A RunningArea is the handle of a started [Area]. Its methods are safe for
// concurrent use.
//
// The zero RunningArea is an area that has stopped: every method does
// nothing. A handle must not be copied; pass the pointer.
type RunningArea struct {
	_ noCopy

	// area is the running area, or nil for an area that never showed: the
	// zero handle and the handle of a quiet output.
	area *liveArea
}

// running returns the area of the handle, or nil if there is none.
func (ra *RunningArea) running() *liveArea {
	if ra == nil {
		return nil
	}

	return ra.area
}

// Update replaces the content of the area. The operands are content
// operands: strings and Viewers, and any other value formatted like
// [fmt.Sprint] does. Each operand starts on a new line. Strings are
// wrapped at the width of the terminal, and Viewers are rendered again
// when the terminal is resized. Update without operands empties the area.
//
// A Viewer is rendered on a goroutine of PTerm, after Update returned. Do
// not change the data it reads while the area shows it.
func (ra *RunningArea) Update(content ...any) {
	if a := ra.running(); a != nil {
		a.update(content)
	}
}

// Stop ends the area and leaves its last content on the screen as normal
// output. An area made with [Area.WithTransient] and a fullscreen area
// leave nothing. Later calls do nothing.
func (ra *RunningArea) Stop() {
	if a := ra.running(); a != nil {
		a.stop()
	}
}

// A liveArea is the state behind a [RunningArea]: the region of the screen
// and the content it shows.
type liveArea struct {
	cfg    Area
	t      target
	c      Canvas
	region *screen.Region

	// place is where the area stands in the rhythm of an open flow.
	place railPlace

	// alt is the terminal while the area is on its alternate screen, nil
	// otherwise. gone is closed when the goroutine that leaves the
	// alternate screen has returned.
	alt  io.Writer
	gone chan struct{}

	mu sync.Mutex

	// content holds the operands of the last Update: clean text, and
	// Viewers to render for the width at hand.
	content []any

	// cols is the width the view had last, 0 before the first frame.
	cols int

	ended bool

	// done is closed when the area has stopped.
	done chan struct{}

	// handled is closed when the screen is done with the signal that ended
	// the area, nil when no signal did.
	handled <-chan struct{}

	// detach stops the watch of the context the area was started with.
	detach func() bool
}

// open shows the empty area on its output and returns it, or nil on a quiet
// output, which shows no live printer at all.
func (a Area) open() *liveArea {
	live := a.out.liveStream()

	t := a.out.target(live)
	if t.set.quiet {
		return nil
	}

	la := &liveArea{
		cfg:  a,
		t:    t,
		c:    t.canvas(),
		done: make(chan struct{}),
	}

	t.shared.live.Add(1)

	if t.live && a.fullscreen {
		la.alt = t.set.writer(live)
		la.gone = make(chan struct{})

		// The region is drawn where the cursor stands, which is the top
		// of the alternate screen. The sequence moves no row the screen
		// counts, so it goes to the terminal directly.
		la.write(altScreenEnter)
	}

	// A signal stops the area like Stop does: the last content stays, also
	// one that no frame showed yet, and the alternate screen goes.
	opts := screen.Options{OnInterrupt: func() {
		la.interrupted()
		t.shared.interrupted()
	}}

	if la.alt != nil {
		la.region = t.sw.Open(opts)
	} else {
		// On the rail of a flow the area is a block.
		la.place = t.settle(pieceBlock, func() { la.region = t.sw.Open(opts) })
		t.track(la.place, la.end)
	}

	if t.live {
		la.region.SetFunc(la.view)
	}

	if la.alt != nil {
		go la.leaveAlt()
	}

	return la
}

// watch stops the area when ctx is done. A nil area and a nil ctx have
// nothing to watch.
func (la *liveArea) watch(ctx context.Context) *liveArea {
	if la == nil || ctx == nil {
		return la
	}

	if ctx.Err() != nil {
		la.stop()

		return la
	}

	detach := context.AfterFunc(ctx, la.stop)

	la.mu.Lock()
	la.detach = detach
	la.mu.Unlock()

	return la
}

// leaveAlt waits until the region is closed, by Stop, by an interrupt or
// by [screen.Restore], and then brings back the screen of the terminal.
func (la *liveArea) leaveAlt() {
	defer close(la.gone)

	<-la.region.Done()

	// The screen closes a region under its lock and writes what the region
	// leaves before it lets go. A call on the closed region waits for that
	// lock, so the alternate screen stays until the write is through.
	la.region.Erase()
	la.write(altScreenLeave)
}

// write sends seq to the terminal of the alternate screen.
func (la *liveArea) write(seq string) {
	// A failed write of the terminal fails for the screen as well, which
	// reports it.
	_, _ = io.WriteString(la.alt, seq)
}

// update replaces the content with the operands a.
func (la *liveArea) update(a []any) {
	content := make([]any, 0, len(a))

	for _, v := range a {
		if viewer, ok := viewerOf(v); ok {
			content = append(content, viewer)

			continue
		}

		if name, ok := notContent(v); ok {
			content = append(content, "%!v("+name+" is not a Viewer)")

			continue
		}

		content = append(content, la.t.look.clean(fmt.Sprint(v)))
	}

	la.mu.Lock()

	if la.ended {
		la.mu.Unlock()

		return
	}

	la.content = content
	la.mu.Unlock()

	la.region.Refresh()
}

// view returns the content for the room the screen gives it. It runs on a
// goroutine of the screen.
func (la *liveArea) view(size screen.Size) screen.Content {
	cols := viewCols(la.t, size)

	la.mu.Lock()
	content := la.content
	la.cols = cols
	la.mu.Unlock()

	text := la.render(content, cols)

	if lines := strings.Count(text, "\n") + 1; la.alt != nil && la.cfg.center && size.Rows > lines {
		text = strings.Repeat("\n", (size.Rows-lines)/2) + text
	}

	return screen.Text(text)
}

// render lays out content for cols columns, 0 for an unknown width.
func (la *liveArea) render(content []any, cols int) string {
	if len(content) == 0 {
		return ""
	}

	c := la.c.WithWidth(cols)
	parts := make([]string, len(content))

	for i, v := range content {
		switch v := v.(type) {
		case Viewer:
			parts[i] = viewSafely(c, v)
		case string:
			parts[i] = wrapText(c, v, cols)
		}
	}

	text := strings.Join(parts, "\n")

	if la.cfg.center && cols > 0 {
		text = centerBlock(c, text, cols)
	}

	return text
}

// viewSafely returns v rendered for c. A View method that panics gives a
// note in the way of fmt instead, because the view runs on a goroutine of
// the screen, where nobody could recover the panic.
func viewSafely(c Canvas, v Viewer) (s string) {
	defer func() {
		if r := recover(); r != nil {
			s = c.clean(fmt.Sprintf("%%!v(PANIC=View method: %v)", r))
		}
	}()

	return v.View(c)
}

// centerBlock returns text moved right so that its widest line sits in
// the middle of cols columns. Every line moves by the same cells.
func centerBlock(c Canvas, text string, cols int) string {
	lines := strings.Split(text, "\n")

	widest := 0
	for _, line := range lines {
		widest = max(widest, c.Cells(line))
	}

	indent := strings.Repeat(" ", max(cols-widest, 0)/2)
	if indent == "" {
		return text
	}

	for i, line := range lines {
		if line != "" {
			lines[i] = indent + line
		}
	}

	return strings.Join(lines, "\n")
}

// interrupted is the OnInterrupt of the region: SIGINT or SIGTERM arrived.
func (la *liveArea) interrupted() {
	la.mu.Lock()
	la.handled = screen.Interrupting()
	la.mu.Unlock()

	la.end()
}

// stop ends the area, see [liveArea.end]. When a signal ended the area,
// stop returns only once the screen has passed the signal on: a program
// without a handler for it ends then, and does not go on to exit with
// status 0.
func (la *liveArea) stop() {
	la.end()

	la.mu.Lock()
	handled := la.handled
	la.mu.Unlock()

	if handled != nil {
		<-handled
	}
}

// end ends the area. Only the first call does anything; every call returns
// when the area is gone from the terminal.
func (la *liveArea) end() {
	la.mu.Lock()

	if la.ended {
		la.mu.Unlock()
		<-la.done

		return
	}

	defer close(la.done)

	la.ended = true
	content, cols, detach := la.content, la.cols, la.detach

	la.mu.Unlock()

	if detach != nil {
		detach()
	}

	switch {
	case la.alt != nil:
		la.region.Erase()
		<-la.gone
	case la.cfg.transient:
		la.region.Erase()
	default:
		if cols == 0 {
			cols = la.c.Width()
		}

		// The last content goes into the normal output whole, however
		// tall it is.
		final := screen.Text(la.render(content, cols))
		la.t.settled(pieceBlock, la.place, func() { la.region.Finish(final) })
	}

	la.t.shared.live.Add(-1)
}
