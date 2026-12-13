package screen

import (
	"io"
	"reflect"
	"strconv"
	"sync/atomic"
	"time"
	"weak"
)

// DefaultFrameInterval is the frame interval of a [Config] that sets none:
// 60 frames per second.
const DefaultFrameInterval = time.Second / 60

// Config describes the destination of a [Writer]. The zero value is a static
// writer of unknown size that shares its screen only with writers of the
// same io.Writer value.
//
// The function fields are the seams to the terminal and layout packages.
// All but WatchSize are called with a lock of this package held, so they
// must not call back into it.
type Config struct {
	// Live reports whether regions are drawn in place. Set it when the
	// writer is a terminal that understands escape sequences and the output
	// is interactive. Regions of other writers are static.
	Live bool

	// Same reports whether a and b write to the same terminal. Writers on
	// the same terminal share one screen, which is how standard output and
	// standard error coordinate. Without it, writers share a screen only
	// when they wrap the same io.Writer value.
	Same func(a, b io.Writer) bool

	// Size returns the size of the terminal in cells, as the terminal wraps
	// and scrolls: not a layout width that an option or the environment
	// overrides. A dimension that is zero is unknown: lines are then
	// assumed not to wrap, and regions are not cut to the height.
	Size func() (cols, rows int)

	// WatchSize starts watching the size of the terminal while live regions
	// are open. The returned wait blocks until the size changed and reports
	// true, or until quit is closed and reports false. The returned stop
	// ends the watch. Without it the screen notices a new size at the next
	// frame.
	WatchSize func() (wait func(quit <-chan struct{}) bool, stop func())

	// Rows returns the number of terminal rows that line occupies when the
	// terminal wraps it at cols columns. Without it every line counts as one
	// row.
	Rows func(line string, cols int) int

	// Wrap breaks line into lines of at most cols cells and returns them
	// separated by newlines. The screen calls it for lines under a
	// [Decorator]. Every resulting line must close the styles it opens.
	// Without it decorated lines are not wrapped.
	Wrap func(line string, cols int) string

	// Width returns the number of cells that s takes on the terminal. The
	// screen measures the prefixes of decorators and the marks of entries
	// with it. Without it they count as zero cells wide.
	Width func(s string) int

	// More returns the marker line that stands for the last hidden lines of
	// regions that are taller than the terminal.
	More func(hidden int) string

	// NoReraise says that the program handles SIGINT and SIGTERM itself
	// with os/signal. Go delivers a signal to every handler of a program,
	// so such a program has seen the signal already when this package is
	// done with it, and sending it again would deliver it twice. With
	// NoReraise the package only restores the terminal. Without a handler
	// of its own the program then survives the signal.
	NoReraise bool

	// FrameInterval is the shortest time between two frames that only
	// update region content. Zero means [DefaultFrameInterval].
	FrameInterval time.Duration
}

// Writer sends output to its destination through the screen of that
// destination, so the output and the regions on that screen never tear each
// other. Create one with [NewWriter]. A Writer holds no resources and needs
// no cleanup. The zero Writer discards its output.
//
// All methods are safe for concurrent use.
type Writer struct {
	out io.Writer
	cfg Config

	// key is the registry key of the screen this writer creates: the
	// io.Writer itself if it can be a map key.
	key any

	// mid records that the last output ended inside a line, so the cursor
	// is not in the first column. Siblings on one terminal share one flag;
	// a writer without siblings uses own.
	mid *atomic.Bool
	own atomic.Bool

	// peer is the screen of another writer that this one was compared with
	// last, and same the answer. The registry guards both. The pointer is
	// weak so that a Writer never keeps a finished screen alive.
	peer weak.Pointer[screen]
	same bool
}

// NewWriter returns a Writer that writes to out as described by cfg.
// A nil out discards everything.
func NewWriter(out io.Writer, cfg Config) *Writer {
	w := &Writer{out: out, cfg: cfg}

	if out != nil && reflect.ValueOf(out).Comparable() {
		w.key = out
	}

	return w
}

// Sibling returns a Writer for another stream of the same program, such as
// standard error next to standard output. If cfg.Same says that out is the
// terminal of w, the two know about each other's unfinished lines: a region
// or an entry of one starts on a fresh line also when the other left the
// cursor inside a line. Writers that are not siblings only know their own
// output.
func (w *Writer) Sibling(out io.Writer, cfg Config) *Writer {
	sib := NewWriter(out, cfg)

	if sib.id() == w.id() || (cfg.Same != nil && cfg.Same(w.dest(), sib.dest())) {
		sib.mid = w.midline()
	}

	return sib
}

// dest returns the io.Writer behind w.
func (w *Writer) dest() io.Writer {
	if w.out == nil {
		return io.Discard
	}

	return w.out
}

// id returns the registry key of w. A writer whose io.Writer cannot be a
// map key coordinates only with itself.
func (w *Writer) id() any {
	if w.key == nil {
		return w
	}

	return w.key
}

// midline returns the flag that says whether the cursor is inside a line.
func (w *Writer) midline() *atomic.Bool {
	if w.mid == nil {
		return &w.own
	}

	return w.mid
}

// Write prints p as normal output: it scrolls, and it appears above the
// regions that are open on the screen. While regions are drawn, an
// unfinished line is held back until its newline arrives or the last region
// closes, because the regions take the rows below the last complete line.
// Decorators hold an unfinished line back in the same way, because they
// wrap whole lines.
//
// The result reports the bytes accepted, which includes bytes held back.
func (w *Writer) Write(p []byte) (int, error) {
	s := w.enter()
	defer s.release(false)
	defer s.unlock()

	return s.write(w, p)
}

// WriteEntry prints text as normal output on lines of its own, with mark in
// front of the first line. A status line passes its glyph as the mark: the
// glyph then moves into the rail of a [Decorator] with a Mark function,
// while without decorators it simply precedes the text and the lines after
// the first are indented by its width. A missing newline at the end of text
// is added.
func (w *Writer) WriteEntry(mark, text string) error {
	s := w.enter()
	defer s.release(false)
	defer s.unlock()

	return s.entry(w, mark, text)
}

// Open opens a region below the regions that are already open on the screen
// of w. The region is empty until its content is set. It must be closed with
// [Region.Finish] or [Region.Erase].
func (w *Writer) Open(o Options) *Region {
	s := w.acquire(true)
	r := &Region{w: w, s: s, live: w.cfg.Live, announce: o.Announce, onInterrupt: o.OnInterrupt}

	s.mu.Lock()
	defer s.unlock()

	s.open(r)

	return r
}

// size returns the terminal size, with unknown dimensions as zero.
func (w *Writer) size() (cols, rows int) {
	if w.cfg.Size == nil {
		return 0, 0
	}

	cols, rows = w.cfg.Size()

	return max(cols, 0), max(rows, 0)
}

// cols returns the width of the terminal, zero if unknown.
func (w *Writer) cols() int {
	cols, _ := w.size()

	return cols
}

// width returns the number of cells s takes.
func (w *Writer) width(s string) int {
	if w.cfg.Width == nil || s == "" {
		return 0
	}

	return max(w.cfg.Width(s), 0)
}

// rows returns the number of terminal rows line takes at cols columns.
func (w *Writer) rows(line string, cols int) int {
	if cols <= 0 || w.cfg.Rows == nil {
		return 1
	}

	return max(w.cfg.Rows(line, cols), 1)
}

// more returns the marker line for hidden lines.
func (w *Writer) more(hidden int) string {
	if w.cfg.More != nil {
		return w.cfg.More(hidden)
	}

	if hidden == 1 {
		return "... 1 more line"
	}

	return "... " + strconv.Itoa(hidden) + " more lines"
}

// interval returns the frame interval.
func (w *Writer) interval() time.Duration {
	if w.cfg.FrameInterval > 0 {
		return w.cfg.FrameInterval
	}

	return DefaultFrameInterval
}
