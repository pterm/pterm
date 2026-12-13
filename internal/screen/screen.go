package screen

import (
	"bytes"
	"io"
	"slices"
	"strings"
	"sync"
	"time"
	"weak"
)

// resizeSettle is how long the size must stay unchanged after a resize
// before content updates are drawn again. A frame at a new width cannot
// erase the previous one, so every frame drawn while a window is dragged
// would stay behind as a copy.
const resizeSettle = 100 * time.Millisecond

// registry holds the screens that currently have work. An entry lives from
// the first reference to the last.
var registry struct {
	sync.Mutex

	// screens maps the key of the writer that created a screen to it.
	screens map[any]*screen

	// held are the screens with open regions. Only they are worth the
	// question whether another writer shares their terminal.
	held []*screen
}

// screen is the shared state of one destination: the regions open on it and
// what the engine has drawn below the scrolling output.
//
// Every entry point locks mu and defers unlock, also around code that runs
// caller-supplied views, so a panic in a view leaves the screen usable.
type screen struct {
	// key and out belong to the writer that created the screen.
	key any
	out io.Writer

	// refs counts open regions and running writes, holds the open regions
	// among them. The registry guards both.
	refs  int
	holds int

	mu sync.Mutex

	// gone is set when the screen was retired in favor of another screen
	// of the same terminal. Nothing may be written through it any more.
	gone bool

	// regions are the open regions in creation order, nlive of them live.
	regions []*Region
	nlive   int

	// lw is the writer whose terminal the frames go to. It is set exactly
	// while live regions are open, which is the live phase of the screen.
	lw *Writer

	// lines are the lines drawn below the scrolling output, counts the rows
	// each of them takes at cols columns. While lines is not empty the
	// cursor rests behind the last of them, otherwise in the first column of
	// the row where the next frame starts.
	lines  []string
	counts []int
	cols   int

	hidden bool   // the cursor is hidden
	lead   []byte // written at the start of the next frame
	buf    []byte // frame buffer, reused

	// pending is an unfinished line of normal output that waits for its
	// newline, holder the writer it came from.
	pending []byte
	holder  *Writer

	last       time.Time // time of the last content frame
	settle     time.Time // content frames wait until then after a resize
	timer      *frameTimer
	refreshing bool // a goroutine is running views
	again      bool // content changed while views were running
	stopWatch  func()

	// after is run by unlock once the lock is released. It holds cleanup
	// that must not run under the lock.
	after []func()
}

// frameTimer is a pending content frame. done is closed when its goroutine
// has returned.
type frameTimer struct {
	t    *time.Timer
	done chan struct{}
}

// enter returns the screen of w, locked and with one more reference. The
// caller unlocks and releases it.
func (w *Writer) enter() *screen {
	for {
		s := w.acquire(false)

		s.mu.Lock()

		if !s.gone {
			return s
		}

		// The screen was retired while this call was on its way to it.
		s.mu.Unlock()
		s.release(false)
	}
}

// acquire returns the screen of w with one more reference, creating it if
// this is the first. hold says that the reference is an open region.
//
// A screen that starts to hold must be the only one of its terminal. Other
// writers of the terminal may have screens of their own for writes that are
// running. Those screens are retired: their writes finish first, and calls
// that have not started yet move to the holding screen through enter.
func (w *Writer) acquire(hold bool) *screen {
	registry.Lock()

	// A screen with regions on the terminal of w comes first: the regions
	// have to see everything that reaches their terminal.
	i := slices.IndexFunc(registry.held, w.shares)

	var s *screen

	switch {
	case i >= 0:
		s = registry.held[i]
	case registry.screens[w.id()] != nil:
		s = registry.screens[w.id()]
	}

	var retired []*screen

	if hold && i < 0 {
		for key, c := range registry.screens {
			switch {
			case c == s || !w.shares(c):
			case s == nil:
				s = c
			default:
				delete(registry.screens, key)

				retired = append(retired, c)
			}
		}
	}

	if s == nil {
		s = &screen{key: w.id(), out: w.dest()}

		if registry.screens == nil {
			registry.screens = make(map[any]*screen)
		}

		registry.screens[w.id()] = s
	}

	s.refs++

	if hold {
		s.holds++

		if s.holds == 1 {
			registry.held = append(registry.held, s)
		}
	}

	registry.Unlock()

	// Taking the lock of a retired screen waits for the write that is
	// running on it.
	for _, c := range retired {
		c.mu.Lock()
		c.gone = true
		c.mu.Unlock()
	}

	return s
}

// shares reports whether w belongs on s. The registry must be locked.
func (w *Writer) shares(s *screen) bool {
	if s.key == w.id() {
		return true
	}

	if w.cfg.Same == nil {
		return false
	}

	if w.peer.Value() != s {
		w.peer = weak.Make(s)
		w.same = w.cfg.Same(s.out, w.dest())
	}

	return w.same
}

// release gives up one reference and drops the screen with the last one.
func (s *screen) release(hold bool) {
	registry.Lock()
	defer registry.Unlock()

	if hold {
		s.holds--

		if s.holds == 0 {
			registry.held = slices.DeleteFunc(registry.held, func(c *screen) bool { return c == s })
		}
	}

	s.refs--
	if s.refs > 0 {
		return
	}

	// A retired screen left the registry when it was retired.
	if registry.screens[s.key] == s {
		delete(registry.screens, s.key)
	}

	if len(registry.screens) == 0 {
		registry.screens, registry.held = nil, nil
	}
}

// unlock releases the lock and then runs the cleanup that piled up under it.
func (s *screen) unlock() {
	after := s.after
	s.after = nil

	s.mu.Unlock()

	for _, f := range after {
		f()
	}
}

// unlocked runs f without the lock. The caller holds the lock before and
// after, also when f panics.
func (s *screen) unlocked(f func()) {
	s.mu.Unlock()
	defer s.mu.Lock()

	f()
}

// open adds r to the screen and, if it is the first live region, starts the
// live phase.
func (s *screen) open(r *Region) {
	s.regions = append(s.regions, r)

	if !r.live {
		return
	}

	s.nlive++

	watchRegion(r.w.cfg.NoReraise)

	if s.lw == nil {
		w := r.w
		s.lw = w

		if w.midline().Swap(false) {
			// The regions need a row of their own to start on.
			s.lead = append(s.lead, seqNewline...)
		}

		s.watchSize(w)
	}

	// The frame hides the cursor. A failed write shows up again on the next
	// Write through the writer, which reports it.
	_ = s.frame(nil)
}

// close removes r from the screen. With keep, final is printed as normal
// output in its place.
func (s *screen) close(r *Region, final string, keep bool) {
	r.closed = true
	r.view = nil
	s.regions = slices.DeleteFunc(s.regions, func(x *Region) bool { return x == r })

	if r.live {
		s.nlive--
		s.after = append(s.after, unwatchRegion)
	}

	// Write errors are dropped in both branches: closing a region has no
	// error path, and a broken destination fails the next Write as well.
	switch {
	case keep:
		if !strings.HasSuffix(final, "\n") {
			final += "\n"
		}

		_, _ = s.output(r.w, []byte(final), true)

	case r.live:
		_ = s.frame(nil)
	}

	s.after = append(s.after, func() { s.release(true) })
}

// output prints p as normal output of w. An entry is a block of whole lines:
// it starts on a fresh line.
func (s *screen) output(w *Writer, p []byte, entry bool) (int, error) {
	if s.lw == nil {
		if entry && w.midline().Load() {
			p = append([]byte{'\n'}, p...)
		}

		n, err := w.dest().Write(p)
		if n > 0 {
			w.midline().Store(p[n-1] != '\n')
		}

		return n, err
	}

	if entry && len(s.pending) > 0 {
		s.pending = append(s.pending, '\n')
	}

	s.pending = append(s.pending, p...)

	end := bytes.LastIndexByte(s.pending, '\n') + 1
	if end == 0 {
		s.holder = w

		return len(p), nil
	}

	scroll := appendCRLF(nil, s.pending[:end])
	s.pending = append(s.pending[:0], s.pending[end:]...)

	if len(s.pending) > 0 {
		s.holder = w
	}

	w.midline().Store(false)

	err := s.frame(scroll)

	// The frame used the content the views produced last. If it found a new
	// width, they have to run again, which a write does not do itself.
	if s.lw != nil && !s.refreshing && slices.ContainsFunc(s.regions, func(r *Region) bool { return r.stale(s.cols) }) {
		s.schedule(s.lw.interval())
	}

	return len(p), err
}

// frame brings the terminal up to date in one write: it erases the drawn
// lines that changed, prints scroll above the regions and draws the regions.
// scroll must end with a newline. Only the live phase has frames; the frame
// that finds no live region left ends the phase.
func (s *screen) frame(scroll []byte) error {
	lw := s.lw
	cols, height := lw.size()
	lines, counts := s.compose(cols, height)

	b := s.buf[:0]
	b = append(b, seqSyncBegin...)
	b = append(b, s.lead...)
	s.lead = nil

	if len(s.lines) > 0 && cols != s.cols {
		// The terminal rewrapped or cut what is drawn, so the rows it takes
		// now are unknown. It stays where it is and the regions start over
		// below it.
		b = append(b, seqNewline...)
		b = append(b, seqEraseDown...)
		s.lines, s.counts = nil, nil
	}

	s.cols = cols

	// Lines at the top that stay as they are do not get redrawn, unless
	// scroll output has to go above them.
	keep := 0
	if len(scroll) == 0 {
		for keep < len(lines) && keep < len(s.lines) && lines[keep] == s.lines[keep] {
			keep++
		}
	}

	if len(scroll) > 0 || keep < len(lines) || keep < len(s.lines) {
		if keep > 0 && keep == len(lines) {
			// Lines at the bottom go away. Redrawing the last line that
			// stays puts the cursor behind it again.
			keep--
		}

		switch {
		case keep < len(s.lines):
			up := -1
			for _, n := range s.counts[keep:] {
				up += n
			}

			b = append(b, seqReturn...)
			b = appendCursorUp(b, up)
			b = append(b, seqEraseDown...)

		case keep > 0:
			b = append(b, seqNewline...)
		}

		b = append(b, scroll...)

		for i := keep; i < len(lines); i++ {
			if i > keep {
				b = append(b, seqNewline...)
			}

			b = append(b, lines[i]...)
		}

		if keep < len(lines) {
			b = append(b, seqResetStyle...)
		}

		s.lines, s.counts = lines, counts
	}

	switch {
	case s.nlive > 0:
		if !s.hidden {
			b = append(b, seqHideCursor...)
			s.hidden = true
		}

	default:
		if len(s.pending) > 0 {
			b = appendCRLF(b, s.pending)
			s.holder.midline().Store(true)
			s.pending, s.holder = nil, nil
		}

		if s.hidden {
			b = append(b, seqShowCursor...)
			s.hidden = false
		}

		s.stopLive()
	}

	s.buf = b

	if len(b) == len(seqSyncBegin) {
		return nil
	}

	b = append(b, seqSyncEnd...)
	s.buf = b

	_, err := lw.dest().Write(b)

	return err
}

// compose returns the lines of all live regions and the rows each line
// takes, cut to the height of the terminal.
func (s *screen) compose(cols, height int) (lines []string, counts []int) {
	for _, r := range s.regions {
		if r.live {
			lines = append(lines, r.lines...)
		}
	}

	counts = make([]int, len(lines))
	total := 0

	for i, line := range lines {
		counts[i] = s.lw.rows(line, cols)
		total += counts[i]
	}

	// Rows that scroll off the top cannot be erased again, and the last row
	// stays free so the frame never makes the terminal scroll by itself.
	limit := max(height-1, 1)
	if height == 0 || total <= limit {
		return lines, counts
	}

	return s.clip(lines, counts, cols, limit)
}

// clip keeps as many lines from the top as fit into limit rows together
// with the marker line that counts the hidden ones.
func (s *screen) clip(lines []string, counts []int, cols, limit int) ([]string, []int) {
	used := make([]int, len(lines)+1)
	for i, n := range counts {
		used[i+1] = used[i] + n
	}

	for k := range slices.Backward(lines) {
		if used[k] >= limit {
			continue
		}

		marker := s.lw.more(len(lines) - k)
		rows := s.lw.rows(marker, cols)

		if used[k]+rows <= limit {
			return append(lines[:k:k], marker), append(counts[:k:k], rows)
		}
	}

	// Not even the marker fits.
	return nil, nil
}

// request asks for a frame that shows new region content. It draws at once
// when the last content frame is older than the frame interval, and
// otherwise schedules one frame for the end of the interval. It may release
// the lock while views run.
func (s *screen) request() {
	if s.refreshing {
		s.again = true

		return
	}

	now := time.Now()
	wait := max(s.lw.interval()-now.Sub(s.last), s.settle.Sub(now))

	if wait <= 0 {
		s.refresh()

		return
	}

	s.schedule(wait)
}

// schedule arranges a content frame in wait from now, unless one is
// scheduled already.
func (s *screen) schedule(wait time.Duration) {
	if s.timer != nil {
		return
	}

	ft := &frameTimer{done: make(chan struct{})}
	// The goroutine of the timer ends with tick, which never blocks on
	// anything but the lock.
	ft.t = time.AfterFunc(wait, func() {
		defer close(ft.done)

		s.tick(ft)
	})
	s.timer = ft
}

// tick runs a scheduled content frame.
func (s *screen) tick(ft *frameTimer) {
	s.mu.Lock()
	defer s.unlock()

	if s.timer != ft {
		return
	}

	s.timer = nil
	s.request()
}

// watchSize starts the goroutine that reports size changes of the terminal
// of w. The goroutine ends when stopWatch runs, which the end of the live
// phase arranges.
func (s *screen) watchSize(w *Writer) {
	if w.cfg.WatchSize == nil {
		return
	}

	wait, stop := w.cfg.WatchSize()
	if wait == nil {
		return
	}

	quit, done := make(chan struct{}), make(chan struct{})

	go func() {
		defer close(done)

		for wait(quit) {
			s.resized()
		}
	}()

	s.stopWatch = func() {
		close(quit)
		<-done

		if stop != nil {
			stop()
		}
	}
}

// resized reacts to a new terminal size.
func (s *screen) resized() {
	s.mu.Lock()
	defer s.unlock()

	if s.lw == nil {
		return
	}

	s.settle = time.Now().Add(resizeSettle)
	s.request()
}

// refresh runs the views whose content is out of date and draws a frame.
// The views run without the lock, so they may print through the screen; one
// goroutine at a time runs them.
func (s *screen) refresh() {
	type job struct {
		r       *Region
		view    func(cols int) string
		viewGen uint64
		version uint64
		text    string
	}

	cols, _ := s.lw.size()

	var jobs []job

	for _, r := range s.regions {
		if r.stale(cols) {
			jobs = append(jobs, job{r: r, view: r.view, viewGen: r.viewGen, version: r.version})
		}
	}

	if len(jobs) > 0 {
		s.refreshing = true
		s.again = false
		done := false

		func() {
			defer func() {
				s.refreshing = false

				if !done {
					s.abandon()
				}
			}()

			s.unlocked(func() {
				for i := range jobs {
					jobs[i].text = jobs[i].view(cols)
				}
			})

			done = true
		}()

		for _, j := range jobs {
			// A view that was replaced in the meantime has nothing to say.
			if !j.r.closed && j.r.viewGen == j.viewGen {
				j.r.setText(j.text)
				j.r.seen, j.r.seenCols = j.version, cols
			}
		}

		// The last region may have closed while the views ran.
		if s.lw == nil {
			return
		}
	}

	// A failed write shows up again on the next Write through the writer.
	_ = s.frame(nil)
	s.last = time.Now()

	if s.again || slices.ContainsFunc(s.regions, func(r *Region) bool { return r.stale(cols) }) {
		s.again = false
		s.request()
	}
}

// abandon closes every live region with the content it showed last. It runs
// when the process is interrupted and when a view panicked: the signal or
// the panic goes on, and the terminal must not keep a hidden cursor or half
// a frame while it does.
func (s *screen) abandon() {
	for _, r := range slices.Clone(s.regions) {
		if r.live {
			s.close(r, r.text, true)
		}
	}
}

// stopLive ends the live phase after the frame that removed the last
// region.
func (s *screen) stopLive() {
	s.lw = nil
	s.lines, s.counts = nil, nil
	s.settle = time.Time{}

	if ft := s.timer; ft != nil {
		s.timer = nil

		if !ft.t.Stop() {
			// Its goroutine is already running and returns as soon as it
			// gets the lock.
			s.after = append(s.after, func() { <-ft.done })
		}
	}

	if stop := s.stopWatch; stop != nil {
		s.stopWatch = nil
		s.after = append(s.after, stop)
	}
}

// appendCRLF appends src to dst with every line feed that lacks a carriage
// return turned into the pair. Output that passes the regions may hit a
// terminal in raw mode, which does not return the carriage by itself.
func appendCRLF(dst, src []byte) []byte {
	for i, c := range src {
		if c == '\n' && (i == 0 || src[i-1] != '\r') {
			dst = append(dst, '\r')
		}

		dst = append(dst, c)
	}

	return dst
}
