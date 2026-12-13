package screen

import (
	"io"
	"reflect"
	"strconv"
	"sync"
	"time"
)

// DefaultFrameInterval is the frame interval of a [Config] that sets none:
// 60 frames per second.
const DefaultFrameInterval = time.Second / 60

// Config describes the destination of a [Writer]. The zero value is a static
// writer of unknown size that shares its screen only with writers of the
// same io.Writer value.
//
// The function fields are the seams to the terminal and layout packages.
// They are called with a lock of this package held, so they must not call
// back into it, or they wait for that lock forever. Two functions run
// without a lock: the wait function that WatchSize returns, and the restore
// function that DisableEcho returns when a signal cannot wait.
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

	// DisableEcho stops the terminal from echoing what the user types, and
	// returns the function that lets it echo again, or nil if it changed
	// nothing. The screen calls it when the first live region opens and
	// restores the echo when the last one has closed, also on the way out
	// for a signal: an echoed Enter moves the cursor down a row, and the
	// next frame would erase the wrong rows. The restore function may run
	// on any goroutine, and without a lock of this package if a signal
	// cannot wait for one.
	DisableEcho func() (restore func())

	// Sanitize returns text without anything that moves the cursor in a way
	// the screen cannot count: tabs become spaces, and control characters
	// and escape sequences other than newlines, SGR and OSC 8 hyperlinks are
	// removed. The screen passes the content of regions and entries through
	// it, and never normal output. Without it, content must not contain
	// such characters.
	Sanitize func(text string) string

	// More returns the marker line that stands for the hidden lines of a
	// region that is taller than the rows it gets.
	More func(hidden int) string

	// NoReraise says that the program handles the signals of the package,
	// such as SIGINT and SIGTERM, itself with os/signal. Go delivers a signal to every handler of a program,
	// so such a program has seen the signal already when this package is
	// done with it, and sending it again would deliver it twice. With
	// NoReraise the package only restores the terminal. Without a handler
	// of its own the program then survives the signal.
	//
	// The handler of this package belongs to the process and not to one
	// writer. A signal is therefore not sent again if any writer that has a
	// live region open or a decorator with OnInterrupt pushed when the
	// signal arrives sets NoReraise: one writer that knows of a handler in
	// the program is enough. Other writers have no say.
	//
	// Windows has no way to send an interrupt to one process. There the
	// package ends the process itself, with the exit status that Windows
	// gives a program which Ctrl+C ended, 0xC000013A. This call of os.Exit,
	// in [Exit], is the one exception to the rule that the library never
	// ends the process, and NoReraise switches it off like the signal.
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

	// s is the screen of the destination. NewWriter sets it; the zero
	// Writer gets one of its own on first use.
	s    *screen
	once sync.Once
}

// NewWriter returns a Writer that writes to out as described by cfg.
// A nil out discards everything.
//
// Writers of the same terminal share one screen: those that wrap the same
// io.Writer value, and those for which cfg.Same says so, such as standard
// output and standard error of a program in a terminal. They see each
// other's regions, decorators and unfinished lines.
func NewWriter(out io.Writer, cfg Config) *Writer {
	w := &Writer{out: out, cfg: cfg}

	// The io.Writer itself names the destination if it can be a map key.
	var key any
	if out != nil && reflect.ValueOf(out).Comparable() {
		key = out
	}

	w.s = screenFor(w.dest(), key, cfg.Same)

	return w
}

// dest returns the io.Writer behind w.
func (w *Writer) dest() io.Writer {
	if w.out == nil {
		return io.Discard
	}

	return w.out
}

// screen returns the screen of w.
func (w *Writer) screen() *screen {
	w.once.Do(func() {
		if w.s == nil {
			w.s = newScreen(nil, io.Discard)
		}
	})

	return w.s
}

// Value returns the value that the screen of w keeps under key, which mk
// makes on the first call for that key. The writers that share a screen,
// see [NewWriter], share its values: it is where a caller keeps what
// belongs to a terminal and not to one writer. A value lives as long as
// its screen.
func (w *Writer) Value(key any, mk func() any) any {
	s := w.screen()

	s.valuesMu.Lock()
	defer s.valuesMu.Unlock()

	v, ok := s.values[key]
	if !ok {
		if s.values == nil {
			s.values = map[any]any{}
		}

		v = mk()
		s.values[key] = v
	}

	return v
}

// Write prints p as normal output: it scrolls, and it appears above the
// regions that are open on the screen. While regions are drawn, an
// unfinished line is held back until its newline arrives or the last region
// closes, because the regions take the rows below the last complete line.
// A line that is still unfinished after 64 KiB is printed as it is. Without
// regions an unfinished line shows at once, under decorators with their
// prefixes; what continues it goes on behind it and wraps where the whole
// line would. Sequences that only change the style begin no line: a color
// that ends behind the newline of its line holds nothing back.
//
// While regions are drawn, the first line after a pause reaches the terminal
// at once, and lines that follow within a frame interval are collected and
// printed by one frame, so a burst of output costs as many redraws of the
// regions as it takes frame intervals. The frame comes from a timer, or
// earlier from a region that closes, from [Restore] and from a signal. A
// program that ends while regions are open calls Restore first, or it may
// lose the lines that still wait.
//
// The bytes of p reach the terminal as they are, control characters and
// escape sequences included. The screen never counts the rows of normal
// output, so cursor movement in it cannot make a frame erase the wrong
// rows: a frame takes the regions away, prints the output where the regions
// started, and draws the regions again below the row on which the output
// left the cursor, on rows it clears first. What the movement does to the
// rows above is up to the program, as it is without regions. Two things
// differ from a bare terminal: the output arrives in whole lines, so a
// sequence waits for the newline behind it, and output that leaves the
// cursor above its own last line loses what the regions then cover.
//
// The result reports the bytes accepted, which includes bytes held back and
// bytes that wait for a frame. An error may be that of an earlier frame,
// which had no caller to return it to.
func (w *Writer) Write(p []byte) (int, error) {
	s := w.enter()
	defer s.unlock()

	return s.write(w, p)
}

// WriteEntry prints c as normal output on lines of its own. A status line
// is an entry whose mark is its glyph.
func (w *Writer) WriteEntry(c Content) error {
	s := w.enter()
	defer s.unlock()

	err := s.entry(w, c)
	s.pump(false)

	return s.result(err)
}

// Clear erases the terminal of w and puts the cursor in its top left
// corner. The scrollback stays. Writers that are not live clear nothing.
//
// Open regions stay open: the next frame draws them from the top row, so
// a spinner that runs while the screen is cleared goes on at the top.
// Normal output that waits for a frame is printed before the terminal is
// cleared, and an unfinished line that waits for its newline goes on at
// the top. While a fullscreen region shows, the main screen is cleared
// when it comes back, before the output that waits for it, and what
// waited until Clear is dropped. Decorators stay pushed, and the next line
// starts in the first column with their prefixes.
func (w *Writer) Clear() error {
	s := w.enter()
	defer s.unlock()

	if !w.cfg.Live {
		return nil
	}

	return s.result(s.clear(w))
}

// Open opens a region below the regions that are already open on the screen
// of w. The region is empty until its content is set. It must be closed with
// [Region.Finish] or [Region.Erase].
func (w *Writer) Open(o Options) *Region {
	s := w.enter()
	defer s.unlock()

	r := &Region{
		w:           w,
		s:           s,
		live:        w.cfg.Live,
		announce:    o.Announce,
		tail:        o.Tail,
		fullscreen:  o.Fullscreen && w.cfg.Live,
		onInterrupt: o.OnInterrupt,
		done:        make(chan struct{}),
	}

	s.hold()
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

// clampCol returns col as a cell of text: not in front of it, and not
// further behind it than the one cell that follows its last character.
func (w *Writer) clampCol(text string, col int) int {
	col = max(col, 0)

	// Without the seam the width of the text is unknown.
	if w.cfg.Width == nil {
		return col
	}

	return min(col, w.width(text))
}

// sanitize returns s as Config.Sanitize cleans it.
func (w *Writer) sanitize(s string) string {
	if w.cfg.Sanitize == nil || s == "" {
		return s
	}

	return w.cfg.Sanitize(s)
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
