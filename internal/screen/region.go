package screen

import "strings"

// Options configure a [Region].
type Options struct {
	// Announce makes a static region print the first line of its first
	// content, so a reader of piped output sees that the work started.
	// Live regions ignore it.
	Announce bool

	// Tail says which lines stay when the region is taller than the rows it
	// gets: the last ones, with the marker for the hidden lines on top. A
	// log shows its newest lines this way. Without Tail the first lines
	// stay and the marker follows them.
	Tail bool

	// Fullscreen shows the region on the alternate screen of the terminal,
	// which it has to itself. While it is open, the other regions are not
	// drawn, and normal output and the final content of other regions wait
	// until it closes. Then the main screen comes back as it was, and what
	// waited is printed on it in order. Content and final content of the
	// region itself stay on the alternate screen. Static regions ignore it.
	Fullscreen bool

	// OnInterrupt is called when the process receives a signal that ends
	// programs, such as SIGINT or SIGTERM, while the region is open, or
	// when [Interrupt] is called. It runs on another goroutine than the
	// caller's, before the screen closes the region with its last content
	// and passes the signal on. Typically it
	// finishes the region with a line that says what was interrupted and
	// tells its owner to stop. It should return quickly: after one second
	// the signal is passed on without waiting for it. Static regions never
	// get the call.
	OnInterrupt func()
}

// Content is what a region shows and what an entry prints: text on lines of
// its own, with an optional mark in front of the first line.
type Content struct {
	// Mark goes in front of the first line of Text. A status line passes
	// its glyph here: the glyph then moves into the rail of a [Decorator]
	// with a Mark function, while without decorators it simply precedes the
	// text and the lines after the first are indented by its width. A style
	// that the mark opens ends with the mark.
	Mark string

	// Text may hold any number of lines. One newline at its end is ignored.
	Text string

	// Cursor asks for the cursor of the terminal at a cell of Text, where
	// it is then shown. A prompt marks the place where the user types this
	// way, which screen readers and input methods follow. With nil the
	// cursor stays hidden while the region is open.
	//
	// Only one region has the cursor: of those that ask for it, the one
	// that was opened last. A region whose line with the cell is cut away
	// does not count, and neither does a static region. Entries and final
	// content ignore the field.
	Cursor *Cell
}

// Cell is a place in the text of a [Content].
type Cell struct {
	// Line counts the lines of the text from zero.
	Line int

	// Col counts the cells of that line from zero. The cell behind the last
	// character is a place for the cursor as well.
	//
	// The place is exact while the line fits the width that a view is told.
	// In a longer line the cursor goes where the wrapping of the terminal
	// or, under a decorator, of the screen takes the cell, as far as cells
	// can tell: a wide character or a space that a line break swallows
	// shifts it.
	Col int
}

// Text returns the Content that shows s and has no mark.
func Text(s string) Content {
	return Content{Text: s}
}

// empty reports whether c takes no line.
func (c Content) empty() bool {
	return c.Mark == "" && c.Text == ""
}

// Size is the room that a view has for its content.
type Size struct {
	// Cols is the width in cells that a line may take: the width of the
	// terminal less the prefixes of the decorators. It is zero if the width
	// is unknown.
	Cols int

	// Rows is the number of rows that the region gets at most: the height
	// of the terminal less one row for each of the other open regions. The
	// screen cuts content that is taller, see [Options.Tail]. It is zero if
	// the height is unknown, and for a static region.
	Rows int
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
// The screen closes a region itself when the process is interrupted, when
// [Restore] runs and when a view panics. [Region.Done] tells the owner.
//
// All methods are safe for concurrent use. Methods of a closed region do
// nothing, and the zero Region is closed.
type Region struct {
	w *Writer
	s *screen

	live        bool
	announce    bool
	tail        bool
	fullscreen  bool
	onInterrupt func()

	// done is closed when the region is.
	done chan struct{}

	// The fields below are guarded by the lock of the screen.

	closed    bool
	announced bool

	// progress is the sequence of SetProgress, "" for none.
	progress string

	// content is the current content. lines is its laid out form for
	// laidCols columns and the decorators of generation laidGen, valid if
	// laid is set, and counts the rows each line takes. cursor is where
	// the content wants the cursor in lines, nil for nowhere.
	content  Content
	lines    []string
	counts   []int
	cursor   *spot
	laid     bool
	laidCols int
	laidGen  uint64

	// view produces the content when it is set. viewGen changes with every
	// Set and SetFunc, version also with every Refresh. seen and seenSize
	// say for which version and size the view ran last.
	view     func(size Size) Content
	viewGen  uint64
	version  uint64
	seen     uint64
	seenSize Size
}

// Set replaces the content of the region with c. With the zero Content the
// region takes no rows.
func (r *Region) Set(c Content) {
	s := r.s
	if s == nil {
		return
	}

	s.lock()
	defer s.unlock()

	if r.closed {
		return
	}

	r.view = nil
	r.viewGen++
	r.version++
	r.setContent(c)

	if r.live {
		s.request()

		return
	}

	s.announce(r)
}

// SetFunc makes view the source of the content. The screen calls view when
// it draws the frame after SetFunc or [Region.Refresh], and again when the
// size it gets changes: the terminal was resized, a decorator came or went,
// or another region opened or closed. Any number of refreshes between two
// frames cost one call.
//
// view gets the room it has and returns the content to show.
//
// view runs on the goroutine that draws the frame, never at the same time
// as itself or as another view of the terminal, and may print through the
// screen. A frame that is drawn at once, as the first one after a pause is,
// runs on the goroutine that asked for it: the caller of Set, SetFunc or
// Refresh on any region of the terminal, or of [Writer.Push] and the pop it
// returns. A frame that had to wait runs on a goroutine of the screen.
//
// If view panics, the screen first closes every live region with its last
// content and shows the cursor, and then lets the panic go on. A caller of
// one of the methods above can recover it. On a goroutine of the screen
// nobody can, so there the panic ends the program, with the terminal
// restored. A view that can fail recovers by itself and returns what it
// wants to show for the failure.
func (r *Region) SetFunc(view func(size Size) Content) {
	if view == nil {
		r.Set(Content{})

		return
	}

	s := r.s
	if s == nil {
		return
	}

	s.lock()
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
	size := Size{Cols: s.usable(r.w.cols())}

	var c Content

	s.unlocked(func() { c = view(size) })

	if !r.closed {
		r.announced = false
		r.setContent(c)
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

	s.lock()
	defer s.unlock()

	if r.closed || !r.live || r.view == nil {
		return
	}

	r.version++

	s.request()
}

// SetProgress shows percent, from 0 to 100, as the progress of the work of
// the region on the tab or the taskbar of the terminal, with the sequence
// OSC 9;4 of Windows Terminal, ConEmu and Ghostty. A negative percent shows
// work of unknown length. Call it only for a terminal that understands the
// sequence: others take OSC 9 for a desktop notification.
//
// Of the regions that set a progress, the one opened last shows. The
// screen takes the progress away when the last of them closes, also for a
// signal and for [Restore], and while the process is stopped. Static
// regions ignore the call.
func (r *Region) SetProgress(percent int) {
	s := r.s
	if s == nil {
		return
	}

	s.lock()
	defer s.unlock()

	seq := progressSeq(percent)
	if r.closed || !r.live || r.progress == seq {
		return
	}

	r.progress = seq

	s.request()
}

// Done returns a channel that is closed when the region is closed, by
// [Region.Finish], by [Region.Erase] or by the screen. A goroutine that
// updates the region on a timer ends on it.
func (r *Region) Done() <-chan struct{} {
	if r.done == nil {
		return closedRegion
	}

	return r.done
}

// closedRegion is the Done channel of the zero Region.
var closedRegion = func() chan struct{} {
	c := make(chan struct{})
	close(c)

	return c
}()

// Finish closes the region and prints c in its place as normal output, where
// it scrolls away with the rest. With the zero Content there is nothing to
// print, and Finish is [Region.Erase]. Finish does not wait for the frame
// interval.
func (r *Region) Finish(c Content) {
	r.end(c, true)
}

// Erase closes the region and leaves nothing of it behind.
func (r *Region) Erase() {
	r.end(Content{}, false)
}

func (r *Region) end(c Content, keep bool) {
	s := r.s
	if s == nil {
		return
	}

	s.lock()
	defer s.unlock()

	if r.closed {
		return
	}

	s.close(r, c, keep)
}

// setContent stores c as the content of the region.
func (r *Region) setContent(c Content) {
	r.content = c
	r.laid = false
}

// stale reports whether the view of r has to run before the next frame,
// which gives it size.
func (r *Region) stale(size Size) bool {
	return r.live && r.view != nil && (r.seen != r.version || r.seenSize != size)
}

// announce prints the first line of a static region once.
func (s *screen) announce(r *Region) {
	if !r.announce || r.announced || r.content.empty() {
		return
	}

	r.announced = true

	first, _, _ := strings.Cut(r.content.Text, "\n")

	// Announcing has no error path, so the next Write reports a failure.
	s.report(s.entry(r.w, Content{Mark: r.content.Mark, Text: first}))
	s.pump(false)
}
