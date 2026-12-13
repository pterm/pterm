package screen

import (
	"bytes"
	"io"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
	"weak"
)

// resizeSettle is how long the size must stay unchanged after a resize
// before content updates are drawn again. A frame at a new width cannot
// erase the previous one, so every frame drawn while a window is dragged
// would stay behind as a copy.
const resizeSettle = 100 * time.Millisecond

// registry knows the screens of the process.
var registry struct {
	sync.Mutex

	// known are the screens that writers hold. The pointers are weak, so a
	// screen goes away with its last writer.
	known []weak.Pointer[screen]

	// held are the screens with open regions or pushed decorators.
	held []*screen
}

// screen is the shared state of one destination: the regions open on it and
// what the engine has drawn below the scrolling output. All writers of one
// terminal hold the same screen.
//
// Every entry point takes the lock and defers unlock, also around code that
// runs caller-supplied views, so a panic in a view leaves the screen usable.
type screen struct {
	// key and out belong to the writer that created the screen.
	key any
	out io.Writer

	// holds counts the open regions and pushed decorators. The registry
	// guards it.
	holds int

	// values holds what the writers of the screen keep there, see
	// [Writer.Value]. valuesMu guards it.
	valuesMu sync.Mutex
	values   map[any]any

	// sem is the lock of the screen: a value in it means locked. It guards
	// the fields below. It is a channel and no mutex because a goroutine
	// that waits for a channel counts as blocked for testing/synctest,
	// which lets the tests of a stalled terminal run on a fake clock.
	sem chan struct{}

	// regions are the open regions in creation order, nlive of them live
	// and nfull of those fullscreen.
	regions []*Region
	nlive   int
	nfull   int

	// alt says that the terminal shows the alternate screen. wiped says
	// that the main screen is to be cleared when it shows again.
	alt   bool
	wiped bool

	// decos are the pushed decorators, the outermost first. decoGen changes
	// with every push and pop.
	decos   []*decoration
	decoGen uint64

	// lw is the writer whose terminal the frames go to. It is set exactly
	// while live regions are open, which is the live phase of the screen.
	lw *Writer

	// mid records that the output outside of a live phase ended inside a
	// line, so the cursor is not in the first column. cont says that the
	// decorators as they are now started that line, which then goes on
	// behind col cells of the row the cursor is on.
	mid  bool
	cont bool
	col  int

	// style is what the normal output so far left open, carry the start of
	// an escape sequence at its end that the next write may complete.
	// Outside of a live phase the terminal is in this style. During a live
	// phase it is in no style between two frames, and whatever a frame
	// prints opens and closes its own.
	style style
	carry string

	// lines are the lines drawn below the scrolling output, counts the rows
	// each of them takes at cols columns. While lines is not empty the
	// cursor rests behind the last of them, otherwise in the first column of
	// the row where the next frame starts.
	lines  []string
	counts []int
	cols   int

	// rows is the height of the terminal at the last frame, 0 for unknown.
	rows int

	// placed says that the cursor does not rest but shows in a cell of the
	// lines, where a region asked for it: up rows above the last row, in
	// column x. A frame that changes anything moves it back first.
	placed *placement

	hidden bool   // the cursor is hidden
	lead   []byte // written at the start of the next frame
	buf    []byte // frame buffer, reused

	// taskbar is the sequence of the progress that the tab or taskbar of
	// the terminal shows, "" for none. See Region.SetProgress.
	taskbar string

	// pending is an unfinished line of normal output that waits for its
	// newline during a live phase, holder the writer it came from.
	pending []byte
	holder  *Writer

	// scroll is the normal output that waits for the next frame: complete
	// lines that start and end in no style, with a carriage return in front
	// of every line feed.
	scroll []byte

	// dirty says that region content waits for a frame.
	dirty bool

	last       time.Time // time of the last frame that ran the views
	lastScroll time.Time // time of the last frame that printed normal output
	settle     time.Time // views wait until then after a resize
	timer      *frameTimer
	refreshing bool // a goroutine is running views
	stopWatch  func()

	// err is the error of a write to the terminal that no caller has been
	// told about. The next Write of a writer reports it.
	err error

	// paused says that the process is about to be stopped or was: the
	// regions are off the terminal, and no frame draws them until the
	// process runs again.
	paused bool

	// broken says that the write of a frame failed. What the terminal shows
	// of that frame is unknown: nothing, a part, or all but the count. The
	// next write that gets through repairs what it can.
	broken bool

	// echo restores the echo of the terminal, which is off during a live
	// phase. It is atomic because a signal that cannot wait for the lock
	// restores the echo without it.
	echo atomic.Pointer[func()]

	// after is run by unlock once the lock is released. It holds cleanup
	// that must not run under the lock.
	after []func()
}

// placement is a place of the cursor in the drawn lines: up rows above
// their last row, in column x.
type placement struct {
	up, x int
}

// frameTimer is the timer for the next frame, due at the time at. done is
// closed when its goroutine has returned.
type frameTimer struct {
	t    *time.Timer
	at   time.Time
	done chan struct{}
}

// screenFor returns the screen of the terminal behind out: the one another
// writer of that terminal holds, or a new one. key is out if it can be a map
// key, and same the terminal comparison of the writer that asks.
func screenFor(out io.Writer, key any, same func(a, b io.Writer) bool) *screen {
	registry.Lock()
	defer registry.Unlock()

	// Screens whose writers are gone leave the list on the way.
	known := registry.known[:0]

	var found *screen

	for _, p := range registry.known {
		s := p.Value()
		if s == nil {
			continue
		}

		known = append(known, p)

		if found == nil && ((key != nil && s.key == key) || (same != nil && same(s.out, out))) {
			found = s
		}
	}

	clear(registry.known[len(known):])
	registry.known = known

	if found != nil {
		return found
	}

	s := newScreen(key, out)
	registry.known = append(registry.known, weak.Make(s))

	return s
}

func newScreen(key any, out io.Writer) *screen {
	return &screen{key: key, out: out, sem: make(chan struct{}, 1)}
}

// lock takes the lock of the screen.
func (s *screen) lock() {
	s.sem <- struct{}{}
}

// enter returns the screen of w, locked. The caller unlocks it.
func (w *Writer) enter() *screen {
	s := w.screen()
	s.lock()

	return s
}

// hold counts one more open region or pushed decorator.
func (s *screen) hold() {
	registry.Lock()
	defer registry.Unlock()

	s.holds++

	if s.holds == 1 {
		registry.held = append(registry.held, s)
	}
}

// release counts one open region or pushed decorator less.
func (s *screen) release() {
	registry.Lock()
	defer registry.Unlock()

	s.holds--

	if s.holds == 0 {
		registry.held = slices.DeleteFunc(registry.held, func(c *screen) bool { return c == s })
	}
}

// unlock releases the lock and then runs the cleanup that piled up under it.
func (s *screen) unlock() {
	after := s.after
	s.after = nil

	<-s.sem

	for _, f := range after {
		f()
	}
}

// unlocked runs f without the lock. The caller holds the lock before and
// after, also when f panics.
func (s *screen) unlocked(f func()) {
	<-s.sem

	defer s.lock()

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

	if r.fullscreen {
		s.nfull++
	}

	watchRegion(r.w.cfg.NoReraise)

	if s.lw == nil {
		w := r.w
		s.lw = w

		if s.mid {
			// The regions need a row of their own to start on.
			s.lead = append(s.lead, seqNewline...)
			s.mid = false
		}

		s.lead = append(s.lead, s.style.close()...)

		s.watchSize(w)
		s.muteEcho(w)
	}

	// The frame hides the cursor.
	s.frame()
	s.resize()
}

// resize lets the views run again if the room they have has changed, which
// it does for all of them when a region opens or closes.
func (s *screen) resize() {
	if s.lw != nil && s.stale() {
		s.dirty = true
		s.pump(false)
	}
}

// close removes r from the screen. With keep, final is printed as normal
// output in its place, unless there is nothing in it to print or r is a
// fullscreen region, whose content goes with the alternate screen.
func (s *screen) close(r *Region, final Content, keep bool) {
	keep = keep && !final.empty() && !r.fullscreen

	r.closed = true
	r.view = nil
	close(r.done)

	s.regions = slices.DeleteFunc(s.regions, func(x *Region) bool { return x == r })

	if r.live {
		s.nlive--
		quiet := r.w.cfg.NoReraise

		if r.fullscreen {
			s.nfull--
		}

		s.after = append(s.after, func() { unwatchRegion(quiet) })
	}

	// Closing a region has no error path, so the next Write reports a
	// failure. The frame is drawn at once: closing waits for no frame slot.
	if keep {
		s.report(s.entry(r.w, final))
	}

	if s.lw != nil && (keep || r.live) {
		s.frame()
		s.resize()
	}

	s.after = append(s.after, s.release)
}

// maxCarry is the longest unfinished escape sequence that the screen keeps
// for the next write. A hyperlink with a long URI fits.
const maxCarry = 4096

// track updates the style of the normal output with p.
func (s *screen) track(p []byte) {
	if s.carry == "" && bytes.IndexByte(p, esc) < 0 {
		return
	}

	s.carry = s.style.scan(s.carry + string(p))
	if len(s.carry) > maxCarry {
		s.carry = ""
	}
}

// write prints p as normal output of w.
func (s *screen) write(w *Writer, p []byte) (int, error) {
	if s.lw == nil && len(s.decos) == 0 {
		// What a decorator held back of a sequence or a character goes
		// first.
		held := len(s.pending)
		if held > 0 {
			p = slices.Concat(s.pending, p)
			s.pending = s.pending[:0]
		}

		n, err := s.direct(w.dest(), p)
		if n > 0 {
			s.mid = s.midAfter(p[:n])
			s.cont = false
			s.track(p[:n])
		}

		return max(n-held, 0), s.result(err)
	}

	if s.lw == nil {
		_, err := s.direct(w.dest(), s.decorated(w, p))

		return len(p), s.result(err)
	}

	// The regions take the rows below the last complete line. An
	// unfinished line waits.
	s.holder = w

	var rest []byte

	lines := s.pending

	switch end := bytes.LastIndexByte(p, '\n') + 1; {
	case end > 0:
		lines = append(lines, p[:end]...)
		rest = p[end:]

	case len(s.pending)+len(p) <= maxPending:
		s.pending = append(s.pending, p...)

		return len(p), s.result(s.absorb(w))

	default:
		// This is no line any more. It leaves as if it had ended here.
		lines = append(append(lines, p...), '\n')
	}

	before := s.style
	s.pending = nil
	err := s.print(w, s.contain(w, lines), before)

	// Nothing refers to the bytes of the lines any more, so what follows
	// them reuses their memory.
	s.pending = lines[:0]
	s.pending = append(s.pending, rest...)
	s.report(err)

	err = s.absorb(w)

	s.pump(false)

	return len(p), s.result(err)
}

// decorated returns what prints p, normal output of w, under the
// decorators outside of a live phase. An unfinished line goes out at once
// with its prefixes, and what continues it later goes on behind it,
// wrapped to the room the row has left.
func (s *screen) decorated(w *Writer, p []byte) []byte {
	// A sequence or a character that the last write cut off waits for its
	// end, since a prefix or a style must not land inside it.
	if len(s.pending) > 0 {
		p = slices.Concat(s.pending, p)
		s.pending = s.pending[:0]
	}

	cut := cutTail(p)
	s.pending, s.holder = append(s.pending, p[cut:]...), w
	p = p[:cut]

	// The terminal is in the style of the normal output, and every
	// decorated row starts in no style.
	out := []byte(s.style.close())

	if s.mid && s.cont {
		end := bytes.IndexByte(p, '\n')
		if end < 0 {
			out = append(out, s.goOn(w, string(p))...)

			return append(out, s.style.open()...)
		}

		out = append(out, s.goOn(w, string(p[:end]))...)
		out = append(out, s.style.close()...)
		out = append(out, '\n')
		p = p[end+1:]
		s.mid = false
	}

	if len(p) == 0 {
		return append(out, s.style.open()...)
	}

	if s.mid {
		// The line on the terminal started without these prefixes.
		out = append(out, '\n')
		s.mid = false
	}

	end := bytes.LastIndexByte(p, '\n') + 1
	out = append(out, s.decorate(w, p[:end])...)

	if tail := p[end:]; len(tail) > 0 {
		if !printable(string(tail)) {
			// Sequences show nothing; the next row opens their style.
			s.track(tail)
		} else {
			out = append(out, s.startRow(w, string(tail))...)
		}
	}

	return append(out, s.style.open()...)
}

// cutTail returns where an escape sequence or a UTF-8 encoded character
// starts that p ends inside of, or len(p).
func cutTail(p []byte) int {
	for i := 0; i < len(p); {
		if p[i] != esc {
			i++

			continue
		}

		n, whole := sequence(string(p[i:]))
		if !whole && i+n == len(p) {
			return i
		}

		i += n
	}

	start := len(p) - 1
	for start > 0 && start > len(p)-utf8.UTFMax && !utf8.RuneStart(p[start]) {
		start--
	}

	if start >= 0 && !utf8.FullRune(p[start:]) {
		return start
	}

	return len(p)
}

// startRow returns the unfinished line text, normal output of w, laid out
// for the decorators from the first column, and notes where the line ends.
// The result starts and ends in no style.
func (s *screen) startRow(w *Writer, text string) string {
	lines, _ := s.layout(w, Text(text), s.colsFor(w), &s.style)
	last := lines[len(lines)-1]

	s.mid, s.cont, s.col = true, true, w.width(last)

	return strings.Join(lines, "\n")
}

// goOn returns text, normal output of w, as it continues the unfinished
// line that the decorators started, behind s.col cells. It starts and
// ends in no style.
func (s *screen) goOn(w *Writer, text string) string {
	cols := s.colsFor(w)
	_, rest, right := s.gutter(w, "", cols)
	gutter := w.width(rest)

	before := s.style
	s.track([]byte(text))

	width := 0
	if cols > 0 && w.cfg.Wrap != nil {
		width = max(cols-gutter-right, 1)
	}

	if width == 0 {
		s.col += w.width(text)

		return before.open() + text + s.style.close()
	}

	// Spaces in front stand for what the row shows already, so the line
	// breaks where the whole line would.
	pad := strings.Repeat(" ", max(s.col-gutter, 0))
	pieces := strings.Split(w.cfg.Wrap(pad+before.open()+text, width), "\n")

	var out strings.Builder

	if first, ok := strings.CutPrefix(pieces[0], pad); ok {
		out.WriteString(first)
		s.col += w.width(first)
		pieces = pieces[1:]
	}

	for _, piece := range pieces {
		out.WriteString("\n" + rest + piece)
		s.col = gutter + w.width(piece)
	}

	return out.String() + s.style.close()
}

// midAfter reports whether the cursor is inside a line after the normal
// output p went to the terminal as it is. Escape sequences put nothing on a
// line, so text that only changes the style behind a newline, as colored
// lines often end, leaves the cursor at the start of the line.
func (s *screen) midAfter(p []byte) bool {
	if end := bytes.LastIndexByte(p, '\n') + 1; end > 0 {
		return printable(string(p[end:]))
	}

	return s.mid || printable(s.carry+string(p))
}

// printable reports whether text holds anything but escape sequences. An
// unfinished sequence at its end counts as one.
func printable(text string) bool {
	for text != "" {
		if text[0] != esc {
			return true
		}

		n, _ := sequence(text)
		text = text[n:]
	}

	return false
}

// absorb takes an unfinished line that only changes the style out of the
// waiting: it holds nothing that needs a place on the terminal. During a
// live phase the style becomes the one that the next output opens. Outside
// of one the terminal is in the style of the normal output, so it gets the
// sequences at once.
func (s *screen) absorb(w *Writer) error {
	if len(s.pending) == 0 || !styleOnly(string(s.pending)) {
		return nil
	}

	var err error
	if s.lw == nil {
		_, err = s.direct(w.dest(), s.pending)
	}

	s.track(s.pending)
	s.pending = s.pending[:0]

	return err
}

// styleOnly reports whether text consists of complete SGR and OSC 8
// sequences and nothing else.
func styleOnly(text string) bool {
	for text != "" {
		if text[0] != esc {
			return false
		}

		// Neither kind is known before its last byte is there.
		n, _ := sequence(text)

		if _, sgr := sgrParams(text[:n]); !sgr {
			if _, link := linkURI(text[:n]); !link {
				return false
			}
		}

		text = text[n:]
	}

	return true
}

// maxPending is the longest unfinished line that waits for its newline.
const maxPending = 64 << 10

// contain returns lines, which are complete lines of normal output, in a
// form that starts and ends in no style: under decorators every line laid
// out for them, otherwise the lines between the sequences that open the
// style of the normal output and close what the lines leave open.
func (s *screen) contain(w *Writer, lines []byte) []byte {
	if len(s.decos) > 0 {
		return s.decorate(w, lines)
	}

	before := s.style
	s.track(lines)

	open, end := before.open(), s.style.close()
	if open == "" && end == "" {
		return lines
	}

	return slices.Concat([]byte(open), lines, []byte(end))
}

// entry prints c as normal output of w, on lines of its own. Like print it
// leaves the frame to the caller.
func (s *screen) entry(w *Writer, c Content) error {
	var block []byte

	before := s.style

	if len(s.pending) > 0 {
		// The entry ends the line that was waiting for its newline.
		block = s.contain(w, append(s.pending, '\n'))
		s.pending = nil
	}

	lines, _ := s.layout(w, c, s.colsFor(w), nil)
	for _, line := range lines {
		block = append(block, line...)
		block = append(block, '\n')
	}

	return s.print(w, block, before)
}

// print sends block to the terminal of w: directly outside of a live phase,
// and with the next frame during one, which the caller draws or leaves to
// pump. block holds complete lines of normal output that start and end in
// no style, and before is the style the normal output was in ahead of them.
func (s *screen) print(w *Writer, block []byte, before style) error {
	if s.lw == nil {
		// Outside of a live phase the terminal is in the style of the
		// normal output, which the block must not take.
		out := make([]byte, 0, len(block)+1)

		if s.mid {
			out = append(out, '\n')
			s.mid = false
		}

		out = append(out, before.close()...)
		out = append(out, block...)
		out = append(out, s.style.open()...)

		_, err := s.direct(w.dest(), out)

		return err
	}

	s.scroll = appendCRLF(s.scroll, block)

	return nil
}

// direct writes out to dest, a terminal of the screen, outside of a frame.
// After a frame that failed it first ends what the frame may have left
// behind: synchronized output, a style, a hidden cursor.
func (s *screen) direct(dest io.Writer, out []byte) (int, error) {
	if s.broken {
		repair := seqSyncEnd + seqResetStyle + seqCloseLink + seqShowCursor + s.style.open()

		if err := writeAll(dest, []byte(repair)); err != nil {
			return 0, err
		}

		s.broken = false
	}

	n, err := dest.Write(out)
	if err == nil && n < len(out) {
		err = io.ErrShortWrite
	}

	return n, err
}

// writeAll writes p to w, and takes a short write for the error that it is.
func writeAll(w io.Writer, p []byte) error {
	n, err := w.Write(p)
	if err == nil && n < len(p) {
		err = io.ErrShortWrite
	}

	return err
}

// report keeps err for the next Write to return, unless an older error is
// still waiting for that.
func (s *screen) report(err error) {
	if s.err == nil {
		s.err = err
	}
}

// result returns what a Write reports: its own error err, or else the error
// of an earlier write to the terminal that nobody has been told about.
func (s *screen) result(err error) error {
	s.report(err)
	err, s.err = s.err, nil

	return err
}

// clear erases the terminal of w, see [Writer.Clear].
func (s *screen) clear(w *Writer) error {
	if s.lw == nil {
		// Nothing is drawn below the normal output. The erased rows take
		// no style, and the output goes on in the style it left open.
		out := slices.Concat([]byte(s.style.close()), []byte(seqClear), []byte(s.style.open()))
		s.mid, s.cont, s.col = false, false, 0

		_, err := s.direct(w.dest(), out)

		return err
	}

	if s.altScreen() {
		// What waits would be erased as soon as the main screen is back.
		s.scroll = shrink(s.scroll)
		s.wiped = true

		return nil
	}

	if len(s.scroll) > 0 {
		s.frame()
	}

	// The frame draws the regions on a screen with nothing on it. The
	// cursor stays shown or hidden as it is; the frame puts it in place.
	s.lead = append(s.lead, seqClear...)
	s.lines, s.counts, s.placed = nil, nil, nil
	s.frame()

	return nil
}

// colsFor returns the width of the terminal that output of w is laid out
// for.
func (s *screen) colsFor(w *Writer) int {
	if s.lw != nil {
		return s.lw.cols()
	}

	return w.cols()
}

// stale reports whether the view of a region has to run again.
func (s *screen) stale() bool {
	if s.lw == nil {
		return false
	}

	size := s.viewSize()

	return slices.ContainsFunc(s.regions, func(r *Region) bool { return r.stale(size) })
}

// viewSize returns the room that the view of a live region has.
func (s *screen) viewSize() Size {
	cols, height := s.lw.size()
	size := Size{Cols: s.usable(cols)}

	if height > 0 {
		// Every other region that shows keeps a row, whatever this one
		// returns.
		shown := s.nlive
		if s.altScreen() {
			shown = s.nfull
		}

		size.Rows = max(height-(shown-1), 1)
	}

	return size
}

// frame brings the terminal up to date in one write: it erases the drawn
// lines that changed, prints the normal output that waits above the regions
// and draws the regions. Only the live phase has frames; the frame that
// finds no live region left ends the phase. A failed write is kept for the
// next Write to report.
func (s *screen) frame() {
	lw := s.lw
	cols, height := lw.size()
	lines, counts, cursor := s.compose(cols, height)

	// Normal output waits while the alternate screen shows.
	alt := s.altScreen()

	scroll := s.scroll
	if alt {
		scroll = nil
	}

	b := s.buf[:0]
	b = append(b, seqSyncBegin...)
	b = append(b, s.lead...)
	s.lead = nil

	if s.broken {
		// The last frame failed, maybe halfway. Its styles end here, and
		// whatever it drew stays where it is: the regions start over below.
		b = append(b, seqResetStyle...)
		b = append(b, seqCloseLink...)
		b = append(b, seqNewline...)
		b = append(b, seqEraseDown...)
		s.lines, s.counts, s.placed = nil, nil, nil
	}

	if cols != s.cols && s.rewrapped(cols) {
		// The terminal rewrapped or cut what is drawn, so the rows it takes
		// now are unknown. It stays where it is and the regions start over
		// below it. The cursor may be anywhere in it, which the line feed
		// does not mind.
		b = append(b, seqNewline...)
		b = append(b, seqEraseDown...)
		s.lines, s.counts, s.placed = nil, nil, nil
	}

	if height > 0 && height < s.rows && len(s.lines) > 0 {
		// A terminal that loses rows cuts them below the cursor or scrolls
		// them off the top, and which it does differs. The row of the
		// cursor is the only one still known, so the frame starts over at
		// the top of what is left of the drawn lines above it.
		up := -1
		for _, n := range s.counts {
			up += n
		}

		if p := s.placed; p != nil {
			up -= p.up

			b = append(b, seqHideCursor...)
			s.hidden = true
		}

		b = append(b, seqReturn...)
		b = appendCursorUp(b, up)
		b = append(b, seqEraseDown...)
		s.lines, s.counts, s.placed = nil, nil, nil
	}

	s.cols, s.rows = cols, height

	if alt != s.alt {
		b = s.switchScreen(b, alt)
	}

	// Lines at the top that stay as they are do not get redrawn, unless
	// scroll output has to go above them.
	keep := 0
	if len(scroll) == 0 {
		for keep < len(lines) && keep < len(s.lines) && lines[keep] == s.lines[keep] {
			keep++
		}
	}

	redraw := len(scroll) > 0 || keep < len(lines) || keep < len(s.lines)

	// The cell where the cursor shows after this frame.
	var place *placement
	if cursor != nil {
		place = placeIn(counts, cols, *cursor)
	}

	if p := s.placed; p != nil && (redraw || place == nil || *place != *p) {
		// The cursor goes back to where the drawing expects it, out of
		// sight while the frame moves it around.
		b = append(b, seqHideCursor...)
		b = appendCursorDown(b, p.up)
		s.hidden, s.placed = true, nil
	}

	if redraw {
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

		if len(scroll) > 0 {
			// Normal output may hold cursor movement and end on a row
			// that is not empty. The regions get clean rows either way.
			b = append(b, scroll...)
			b = append(b, seqEraseDown...)

			s.scroll = shrink(s.scroll)
			s.lastScroll = time.Now()
		}

		for i := keep; i < len(lines); i++ {
			if i > keep {
				b = append(b, seqNewline...)
			}

			b = append(b, lines[i]...)
		}

		s.lines, s.counts = lines, counts
	}

	switch {
	case place != nil:
		if s.placed == nil {
			b = append(b, seqReturn...)
			b = appendCursorUp(b, place.up)
			b = appendCursorRight(b, place.x)
			b = append(b, seqShowCursor...)
			s.hidden, s.placed = false, place
		}

	case s.paused && s.nlive > 0:
		if s.hidden || s.broken {
			b = append(b, seqShowCursor...)
			s.hidden = false
		}

	case s.nlive > 0:
		if !s.hidden || s.broken {
			b = append(b, seqHideCursor...)
			s.hidden = true
		}

	default:
		// Under a decorator the unfinished line leaves with the prefixes.
		if len(s.pending) > 0 && len(s.decos) > 0 {
			b = appendCRLF(b, []byte(s.startRow(s.holder, string(s.pending))))
			s.pending = nil
		}

		// The normal output goes on in the style it left open.
		b = append(b, s.style.open()...)

		if len(s.pending) > 0 {
			b = appendCRLF(b, s.pending)
			s.track(s.pending)
			s.pending = nil
			s.mid, s.cont = true, false
		}

		if s.hidden || s.broken {
			b = append(b, seqShowCursor...)
			s.hidden = false
		}

		s.stopLive()
	}

	if seq := s.progress(); seq != s.taskbar {
		if seq == "" {
			b = append(b, seqProgressClear...)
		} else {
			b = append(b, seq...)
		}

		s.taskbar = seq
	}

	s.buf = shrink(b)

	if len(b) == len(seqSyncBegin) {
		return
	}

	b = append(b, seqSyncEnd...)

	err := writeAll(lw.dest(), b)
	s.broken = err != nil
	s.report(err)
}

// progress returns the sequence of the progress that the taskbar is to
// show: that of the youngest region that set one, and none while the
// process is about to stop.
func (s *screen) progress() string {
	if s.paused {
		return ""
	}

	for _, r := range slices.Backward(s.regions) {
		if r.live && r.progress != "" {
			return r.progress
		}
	}

	return ""
}

// altScreen reports whether the terminal is to show the alternate screen:
// while a fullscreen region is open, unless the process is about to stop.
func (s *screen) altScreen() bool {
	return s.nfull > 0 && !s.paused
}

// switchScreen appends to b the change to the alternate screen if alt is
// set, and back to the main screen otherwise. The regions drawn on the main
// screen are erased before it goes, and the alternate screen takes what is
// drawn on it along. Either screen starts with nothing drawn, the cursor
// resting where the next frame starts.
func (s *screen) switchScreen(b []byte, alt bool) []byte {
	if p := s.placed; p != nil {
		b = append(b, seqHideCursor...)
		b = appendCursorDown(b, p.up)
		s.hidden, s.placed = true, nil
	}

	if alt {
		if len(s.lines) > 0 {
			up := -1
			for _, n := range s.counts {
				up += n
			}

			b = append(b, seqReturn...)
			b = appendCursorUp(b, up)
			b = append(b, seqEraseDown...)
		}

		b = append(b, seqAltEnter...)
	} else {
		b = append(b, seqAltLeave...)

		if s.wiped {
			b = append(b, seqClear...)
			s.wiped = false
		}
	}

	s.lines, s.counts, s.alt = nil, nil, alt

	return b
}

// maxBuffer is the largest buffer that the screen keeps for reuse.
const maxBuffer = 64 << 10

// shrink returns b emptied for reuse, or nil if b is a buffer that one
// large frame has blown up.
func shrink(b []byte) []byte {
	if cap(b) > maxBuffer {
		return nil
	}

	return b[:0]
}

// placeIn returns where the cursor goes for the cell at in lines that take
// the rows counts at cols columns.
func placeIn(counts []int, cols int, at spot) *placement {
	// The row of the line that the cell is on, and its column there. A
	// terminal that wraps late keeps the cursor on the last row of a line
	// that fills it, so the cell behind such a line is its last column.
	row, x := 0, at.col

	if cols > 0 {
		row, x = at.col/cols, at.col%cols

		if last := counts[at.line] - 1; row > last {
			row, x = last, cols-1
		}
	}

	up := counts[at.line] - 1 - row
	for _, n := range counts[at.line+1:] {
		up += n
	}

	return &placement{up: up, x: x}
}

// rewrapped reports whether a change of the width to cols columns may have
// changed the rows that the drawn lines take. A line that fits into one row
// at both widths is a line that no terminal touches.
func (s *screen) rewrapped(cols int) bool {
	for i, line := range s.lines {
		if s.counts[i] != 1 || s.lw.rows(line, cols) != 1 {
			return true
		}
	}

	return false
}

// compose returns the lines of all live regions and the rows each line
// takes, cut to the height of the terminal. cursor is the place in those
// lines where the cursor is asked for, nil for nowhere.
func (s *screen) compose(cols, height int) (lines []string, counts []int, cursor *spot) {
	if s.paused {
		return nil, nil, nil
	}

	var (
		shown []*Region
		needs []int
		total int
	)

	alt := s.altScreen()

	for _, r := range s.regions {
		if !r.live || (alt && !r.fullscreen) {
			continue
		}

		if r.laidCols != cols || r.laidGen != s.decoGen || !r.laid {
			r.lines, r.counts, r.cursor = nil, nil, nil
			if !r.content.empty() {
				r.lines, r.cursor = s.layout(r.w, r.content, cols, nil)
				r.counts = s.count(r.lines, cols)
			}

			r.laid, r.laidCols, r.laidGen = true, cols, s.decoGen
		}

		if len(r.lines) == 0 {
			continue
		}

		need := 0
		for _, n := range r.counts {
			need += n
		}

		shown = append(shown, r)
		needs = append(needs, need)
		total += need
	}

	// Rows that scroll off the top cannot be erased again.
	var share []int
	if height > 0 && total > height {
		share = budget(needs, height)
	}

	for i, r := range shown {
		l, c, kept := r.lines, r.counts, span{to: len(r.lines)}
		if share != nil && share[i] < needs[i] {
			l, c, kept = s.clip(r, share[i], cols)
		}

		// The youngest region that asks for the cursor gets it, if the
		// line it wants it on is among those that show.
		if at := r.cursor; at != nil && at.line >= kept.from && at.line < kept.to {
			cursor = &spot{line: len(lines) + kept.at + at.line - kept.from, col: at.col}
		}

		lines = append(lines, l...)
		counts = append(counts, c...)
	}

	return lines, counts, cursor
}

// count returns the rows that each of lines takes at cols columns.
func (s *screen) count(lines []string, cols int) []int {
	counts := make([]int, len(lines))
	for i, line := range lines {
		counts[i] = s.lw.rows(line, cols)
	}

	return counts
}

// budget splits limit rows among regions that need more than that together.
// The tallest gives up rows first, the older of two that are equally tall
// before the younger. Every region keeps one row that way, unless there are
// more regions than rows: then the oldest get none.
func budget(needs []int, limit int) []int {
	share := make([]int, len(needs))
	total := 0

	for i, n := range needs {
		share[i] = min(n, limit)
		total += share[i]
	}

	for ; total > limit; total-- {
		tallest := 0

		for i, n := range share {
			if n > share[tallest] {
				tallest = i
			}
		}

		share[tallest]--
	}

	return share
}

// clip returns the lines of r that fit into limit rows, which is less than
// the region needs: as many lines from its top, or with Options.Tail from
// its end, as fit together with the marker line that counts the others.
// kept says which lines of r those are and where they are in the result.
func (s *screen) clip(r *Region, limit, cols int) (lines []string, counts []int, kept span) {
	n := len(r.lines)

	// keep returns the k lines that stay and their rows.
	keep := func(k int) ([]string, []int) {
		if r.tail {
			return r.lines[n-k:], r.counts[n-k:]
		}

		return r.lines[:k], r.counts[:k]
	}

	// marker returns the lines of the marker for hidden lines, their rows
	// and the sum of those. The marker is a line like any other:
	// decorators apply to it.
	marker := func(hidden int) (lines []string, counts []int, rows int) {
		lines, _ = s.layout(s.lw, Text(s.lw.more(hidden)), cols, nil)
		counts = s.count(lines, cols)

		for _, c := range counts {
			rows += c
		}

		return lines, counts, rows
	}

	for k := n - 1; k >= 1; k-- {
		lines, counts = keep(k)

		used := 0
		for _, c := range counts {
			used += c
		}

		if used >= limit {
			continue
		}

		mark, markCounts, rows := marker(n - k)
		if used+rows > limit {
			continue
		}

		if r.tail {
			return slices.Concat(mark, lines), slices.Concat(markCounts, counts), span{from: n - k, to: n, at: len(mark)}
		}

		return slices.Concat(lines, mark), slices.Concat(counts, markCounts), span{to: k}
	}

	// No line fits next to the marker. One line of the region says more
	// than the marker, if it fits by itself.
	if lines, counts = keep(1); counts[0] <= limit {
		if r.tail {
			return lines, counts, span{from: n - 1, to: n}
		}

		return lines, counts, span{to: 1}
	}

	if mark, markCounts, rows := marker(n); rows <= limit {
		return mark, markCounts, span{}
	}

	return nil, nil, span{}
}

// span names the lines of a region that clipping kept: the lines from
// index from up to, but not including, index to. They start at index at of
// the lines that are shown for the region.
type span struct {
	from, to, at int
}

// request asks for a frame that shows new region content. It may release
// the lock while views run.
func (s *screen) request() {
	s.dirty = true
	s.pump(true)
}

// pump draws the frames that are due and sets the timer for the next one.
//
// Two things wait for frames: region content that changed, and normal
// output. Either is drawn at once after a pause and then at most once per
// frame interval, and content also waits until the terminal size has
// settled. A frame for one takes the other along.
//
// With views, pump runs the views that are out of date, and may release the
// lock while they run. Without, it leaves them to the timer: a write never
// runs a view.
func (s *screen) pump(views bool) {
	for s.lw != nil && !s.refreshing && !s.paused {
		now := time.Now()
		interval := s.lw.interval()

		content := s.last.Add(interval)
		if s.settle.After(content) {
			content = s.settle
		}

		output := s.lastScroll.Add(interval)

		// Normal output that waits for the alternate screen to go is not
		// due before that.
		scroll := len(s.scroll) > 0 && !s.altScreen()

		if s.dirty && views && !now.Before(content) {
			s.refresh()

			continue
		}

		if scroll && !now.Before(output) {
			s.frame()

			// The frame used the content the views produced last. If it
			// found a new width, they have to run again.
			s.dirty = s.dirty || s.stale()

			continue
		}

		var next time.Time

		if s.dirty {
			next = content
		}

		if scroll && (next.IsZero() || output.Before(next)) {
			next = output
		}

		if !next.IsZero() {
			s.schedule(next)
		}

		return
	}
}

// schedule sets the timer for a frame at the time at, unless it is set for
// an earlier time already.
func (s *screen) schedule(at time.Time) {
	if s.timer != nil && !at.Before(s.timer.at) {
		return
	}

	s.cancelTimer()

	ft := &frameTimer{at: at, done: make(chan struct{})}
	// The goroutine of the timer ends with tick, which never blocks on
	// anything but the lock.
	ft.t = time.AfterFunc(time.Until(at), func() {
		defer close(ft.done)

		s.tick(ft)
	})
	s.timer = ft
}

// cancelTimer drops the timer for the next frame.
func (s *screen) cancelTimer() {
	ft := s.timer
	if ft == nil {
		return
	}

	s.timer = nil

	if !ft.t.Stop() {
		// Its goroutine is already running and returns as soon as it gets
		// the lock.
		s.after = append(s.after, func() { <-ft.done })
	}
}

// tick draws the frames that the timer ft was set for.
func (s *screen) tick(ft *frameTimer) {
	s.lock()
	defer s.unlock()

	if s.timer != ft {
		return
	}

	s.timer = nil
	s.pump(true)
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
	s.lock()
	defer s.unlock()

	if s.lw == nil {
		return
	}

	s.settle = time.Now().Add(resizeSettle)
	s.request()
}

// refresh runs the views whose content is out of date and draws a frame.
// The views run without the lock, so they may print through the screen; one
// goroutine at a time runs them, which pump sees to.
func (s *screen) refresh() {
	type job struct {
		r       *Region
		view    func(size Size) Content
		viewGen uint64
		version uint64
		content Content
	}

	size := s.viewSize()

	var jobs []job

	for _, r := range s.regions {
		if r.stale(size) {
			jobs = append(jobs, job{r: r, view: r.view, viewGen: r.viewGen, version: r.version})
		}
	}

	s.dirty = false

	if len(jobs) > 0 {
		s.refreshing = true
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
					jobs[i].content = jobs[i].view(size)
				}
			})

			done = true
		}()

		for _, j := range jobs {
			// A view that was replaced in the meantime has nothing to say.
			if !j.r.closed && j.r.viewGen == j.viewGen {
				j.r.setContent(j.content)
				j.r.seen, j.r.seenSize = j.version, size
			}
		}

		// The last region may have closed while the views ran.
		if s.lw == nil {
			return
		}
	}

	s.frame()
	s.last = time.Now()

	// A view may have asked for the next frame while it ran, and the frame
	// may have found a width that the views have not seen.
	s.dirty = s.dirty || s.stale()
}

// abandon closes every live region with the content it showed last. It runs
// when the process is interrupted and when a view panicked: the signal or
// the panic goes on, and the terminal must not keep a hidden cursor or half
// a frame while it does.
func (s *screen) abandon() {
	for _, r := range slices.Clone(s.regions) {
		if r.live {
			s.close(r, r.content, true)
		}
	}
}

// stopLive ends the live phase after the frame that removed the last
// region.
func (s *screen) stopLive() {
	s.lw = nil
	s.lines, s.counts, s.placed = nil, nil, nil
	s.last, s.lastScroll, s.settle = time.Time{}, time.Time{}, time.Time{}
	s.dirty, s.paused = false, false

	s.cancelTimer()
	s.restoreEcho()

	if stop := s.stopWatch; stop != nil {
		s.stopWatch = nil
		s.after = append(s.after, stop)
	}
}

// muteEcho turns the echo of the terminal of w off for the live phase,
// unless it is off already.
func (s *screen) muteEcho(w *Writer) {
	if w.cfg.DisableEcho == nil || s.echo.Load() != nil {
		return
	}

	if restore := w.cfg.DisableEcho(); restore != nil {
		s.echo.Store(&restore)
	}
}

// restoreEcho lets the terminal echo again if the screen turned that off.
// It needs no lock.
func (s *screen) restoreEcho() {
	if restore := s.echo.Swap(nil); restore != nil {
		(*restore)()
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
