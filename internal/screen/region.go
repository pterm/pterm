package screen

import "strings"

// Options configure a [Region].
type Options struct {
	// Announce makes a static region print the first line of its first
	// content, so a reader of piped output sees that the work started.
	// Live regions ignore it.
	Announce bool

	// OnInterrupt is called when the process receives SIGINT or SIGTERM
	// while the region is open, or when [Interrupt] is called. It runs on
	// another goroutine than the caller's, before the screen closes the
	// region with its last content and passes the signal on. Typically it
	// finishes the region with a line that says what was interrupted and
	// tells its owner to stop. Static regions never get the call.
	OnInterrupt func()
}

// Region is a block of lines pinned below the scrolling output of a screen.
// Open one with [Writer.Open].
//
// The content comes from [Region.Set] or from a view set with
// [Region.SetFunc]. Closing the region with [Region.Finish] or
// [Region.Erase] is required: an open region keeps the cursor of the
// terminal hidden.
//
// A static region draws nothing. It prints the content it is finished with,
// and drops every other content except the one line [Options.Announce] asks
// for.
//
// All methods are safe for concurrent use. Methods of a closed region do
// nothing, and the zero Region is closed.
type Region struct {
	w *Writer
	s *screen

	live        bool
	announce    bool
	onInterrupt func()

	// The fields below are guarded by the lock of the screen.

	closed    bool
	announced bool

	// text is the current content and lines its split form.
	text  string
	lines []string

	// view produces the content when it is set. viewGen changes with every
	// Set and SetFunc, version also with every Refresh. seen and seenCols
	// say for which version and width the view ran last.
	view     func(cols int) string
	viewGen  uint64
	version  uint64
	seen     uint64
	seenCols int
}

// Set replaces the content of the region with text, which may hold any
// number of lines. A trailing newline is ignored, and an empty text leaves
// the region without rows.
func (r *Region) Set(text string) {
	s := r.s
	if s == nil {
		return
	}

	s.mu.Lock()
	defer s.unlock()

	if r.closed {
		return
	}

	r.view = nil
	r.viewGen++
	r.version++
	r.setText(text)

	if r.live {
		s.request()

		return
	}

	s.announce(r)
}

// SetFunc makes view the source of the content. The screen calls view with
// the width of the terminal in cells, or zero if that is unknown, when it
// draws the frame after SetFunc or [Region.Refresh], and again when the
// width changes. Any number of refreshes between two frames cost one call.
//
// view runs on the goroutine that draws the frame, which may be another one
// than the caller's, and never concurrently with itself. It may print
// through the screen. If view panics, the screen first closes every region
// with its last content and shows the cursor, and then lets the panic go on.
func (r *Region) SetFunc(view func(cols int) string) {
	if view == nil {
		r.Set("")

		return
	}

	s := r.s
	if s == nil {
		return
	}

	s.mu.Lock()
	defer s.unlock()

	if r.closed {
		return
	}

	r.view = view
	r.viewGen++
	r.version++

	if r.live {
		s.request()

		return
	}

	if !r.announce || r.announced {
		return
	}

	// The announcement is the only time a static region needs its view.
	r.announced = true
	cols, _ := r.w.size()

	var text string

	s.unlocked(func() { text = view(cols) })

	if !r.closed {
		r.announced = false
		r.setText(text)
		s.announce(r)
	}
}

// Refresh tells the screen that the view set with [Region.SetFunc] has new
// content to show.
func (r *Region) Refresh() {
	s := r.s
	if s == nil {
		return
	}

	s.mu.Lock()
	defer s.unlock()

	if r.closed || !r.live || r.view == nil {
		return
	}

	r.version++

	s.request()
}

// Finish closes the region and prints final in its place as normal output,
// where it scrolls away with the rest. A missing newline at the end of final
// is added. Finish does not wait for the frame interval.
func (r *Region) Finish(final string) {
	r.end(final, true)
}

// Erase closes the region and leaves nothing of it behind.
func (r *Region) Erase() {
	r.end("", false)
}

func (r *Region) end(final string, keep bool) {
	s := r.s
	if s == nil {
		return
	}

	s.mu.Lock()
	defer s.unlock()

	if r.closed {
		return
	}

	s.close(r, final, keep)
}

// setText stores text as the content of the region.
func (r *Region) setText(text string) {
	r.text = text
	r.lines = nil

	if text != "" {
		r.lines = strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	}
}

// stale reports whether the view of r has to run before the next frame at
// cols columns.
func (r *Region) stale(cols int) bool {
	return r.live && r.view != nil && (r.seen != r.version || r.seenCols != cols)
}

// announce prints the first line of a static region once.
func (s *screen) announce(r *Region) {
	if !r.announce || r.announced || len(r.lines) == 0 {
		return
	}

	r.announced = true

	// Announcing has no error path; a broken destination fails the next
	// Write through the writer.
	_, _ = s.output(r.w, []byte(r.lines[0]+"\n"), true)
}
