package pterm

import (
	"io"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/pterm/pterm/internal/term"
)

// railWidth is the width of the rail of a flow in cells: the rail and one
// space.
const railWidth = 2

// A piece is one print, as the rhythm of an open flow tells prints apart.
type piece int

const (
	// pieceText is plain text: Print, Write, log records.
	pieceText piece = iota

	// pieceMark is a line that leads with a mark, which sits on the rail.
	pieceMark

	// pieceHeading is a section heading without content.
	pieceHeading

	// pieceSection is a section with content: a heading in front, a block
	// behind.
	pieceSection

	// pieceBlock is everything else that stands behind the rail: a
	// rendered printer, an error block, a callout.
	pieceBlock

	// pieceHeader is a [Header] printed alone, a block behind which the
	// top level of an output puts a blank line.
	pieceHeader

	// pieceBlank is a bare piece of rail. Nothing prints it; it is what a
	// rail last showed after its start line or an empty line.
	pieceBlank
)

// openRails are the rails of the flows that are open in the process. Like
// a screen, a rail belongs to a destination and not to an output: every
// output that prints to the terminal, file or pipe of an open flow follows
// its rhythm and gets its width taken off.
var openRails rails

// rails are the open rails, innermost last.
//
// Lock order: print, then the lock of a screen. print is never held while
// a view or other code of the caller runs, and never across a call into
// the screen that runs views: it is held across Write, WriteEntry, Open,
// Finish, Push and pop, which run none. The list of open rails is read
// without a lock, so a view may ask for its width, on any goroutine, while
// a print waits for the screen.
type rails struct {
	// print orders what is printed onto the open rails, so that the rhythm
	// of a rail follows the order of the writes. It guards the fields of
	// every rail.
	print sync.Mutex

	// open is the list of open rails. It is replaced as a whole while print
	// is held.
	open atomic.Pointer[[]*rail]
}

// A rail is one open flow, as the outputs see it.
type rail struct {
	dest io.Writer

	// last is the kind of the piece that the rail showed last, and pieces
	// counts the pieces it showed.
	last   piece
	pieces int

	// mid says that the text printed last ended inside a line, and blanks
	// counts the empty lines of text that wait for what comes next.
	mid    bool
	blanks int

	// live are the live printers and prompts that opened on the rail and
	// on the rails of flows inside it that closed before them.
	live []*liveEnd

	// end closes the flow of the rail, and first the flows that are open
	// inside it. The caller holds print. For a flow that is closed it does
	// nothing.
	end func(how railEnd)
}

// A liveEnd ends a live printer or prompt that runs on a rail, and returns
// once its final line is out. done says that the printer has ended. end may
// run for a printer that has ended anyway, which then does nothing.
type liveEnd struct {
	end  func()
	done bool
}

// A railEnd says why a flow closes that its own code did not close.
type railEnd int

const (
	// railStopped closes a flow because the flow around it closes.
	railStopped railEnd = iota

	// railFailed closes a flow because [Fatal] ends the program.
	railFailed

	// railInterrupted closes a flow because a signal ends the program.
	railInterrupted
)

// A railPlace is where a live region opened in the rhythm of a rail: the
// rail, the number of pieces it had shown and the end of the live printer
// or prompt that the region belongs to.
type railPlace struct {
	r      *rail
	pieces int
	live   *liveEnd
}

// list returns the open rails, innermost last.
func (rs *rails) list() []*rail {
	if open := rs.open.Load(); open != nil {
		return *open
	}

	return nil
}

// top returns the innermost rail that is open on dest, or nil.
func (rs *rails) top(dest io.Writer) *rail {
	for _, r := range slices.Backward(rs.list()) {
		if sameDest(r.dest, dest) {
			return r
		}
	}

	return nil
}

// depth returns the number of rails that are open on dest.
func (rs *rails) depth(dest io.Writer) int {
	n := 0

	for _, r := range rs.list() {
		if sameDest(r.dest, dest) {
			n++
		}
	}

	return n
}

// add puts r on top of the open rails. The caller holds print.
func (rs *rails) add(r *rail) {
	open := append(slices.Clone(rs.list()), r)
	rs.open.Store(&open)
}

// remove takes r off the open rails. The caller holds print.
func (rs *rails) remove(r *rail) {
	open := slices.DeleteFunc(slices.Clone(rs.list()), func(o *rail) bool { return o == r })
	rs.open.Store(&open)
}

// endAll closes every open flow, the innermost first, see [rail.end].
func (rs *rails) endAll(how railEnd) {
	rs.print.Lock()
	defer rs.print.Unlock()

	for open := rs.list(); len(open) > 0; open = rs.list() {
		r := open[len(open)-1]

		if r.end != nil {
			r.end(how)
		}

		// A rail that no flow owns, or that its flow left open, would stop
		// the loop.
		rs.remove(r)
	}
}

// endLive ends the live printers and prompts that run on from and on the
// rails inside it on the same destination, or on every rail for a nil
// from, and returns once their final lines are out. The caller holds no
// lock: a live printer that ends prints.
func (rs *rails) endLive(from *rail) {
	rs.print.Lock()

	var ends []func()

	open := rs.list()

	start := 0
	if from != nil {
		start = slices.Index(open, from)
	}

	if start >= 0 {
		for _, r := range open[start:] {
			if from != nil && !sameDest(r.dest, from.dest) {
				continue
			}

			for _, l := range r.live {
				if l.end != nil && !l.done {
					ends = append(ends, l.end)
					l.done = true
				}
			}

			r.live = nil
		}
	}

	rs.print.Unlock()

	for _, end := range slices.Backward(ends) {
		end()
	}
}

// lead reports whether the rhythm puts a bare piece of rail in front of a
// piece of kind p: before a heading and a section, before and after every
// block, never two in a row and never between a heading and the block
// under it.
func (r *rail) lead(p piece) bool {
	switch {
	case r.last == pieceBlank:
		return false
	case r.last == pieceBlock, p == pieceHeading, p == pieceSection:
		return true
	case p == pieceBlock:
		return r.last != pieceHeading
	}

	return false
}

// bare reports whether a bare piece of rail goes in front of a piece of
// kind p: where the rhythm asks for one, and for the empty lines of text
// that wait in front of it, which make one at most.
func (r *rail) bare(p piece) bool {
	return r.lead(p) || r.blanks > 0 && r.last != pieceBlank
}

// shown records that the rail showed a piece of kind p. A section trails
// like a block.
func (r *rail) shown(p piece) {
	if p == pieceSection {
		p = pieceBlock
	}

	r.last = p
	r.pieces++
	r.blanks = 0
}

// railed calls write for text, a piece of kind p, which is an entry or
// else normal output. Under the rail of an open flow it first prints the
// bare piece of rail that the rhythm of the flow asks for, and hands write
// the text without the empty lines around it: inside a flow the flow sets
// the blank lines. Plain text is handled as one stream, see
// [target.railText]. With no flow open, the blank lines of the top level
// go in front, see [spacing].
func (t *target) railed(p piece, entry bool, text string, write func(text string) error) error {
	openRails.print.Lock()
	defer openRails.print.Unlock()

	r := openRails.top(t.dest)
	if r == nil {
		return t.spaced(p, entry, text, write)
	}

	// On the rail a header is a block like any other.
	if p == pieceHeader {
		p = pieceBlock
	}

	if p == pieceText {
		return t.railText(r, entry, text, write)
	}

	var lead string

	if r.mid {
		// What comes now starts a line of its own.
		lead = "\n"
		r.mid = false
	}

	body := strings.Trim(text, "\n")
	if body == "" {
		// A piece that shows nothing stands for one bare piece of rail.
		if r.last != pieceBlank {
			lead += "\n"
		}

		r.last, r.blanks = pieceBlank, 0

		return t.raw(lead)
	}

	if r.bare(p) {
		lead += "\n"
	}

	if err := t.raw(lead); err != nil {
		return err
	}

	r.shown(p)

	if !entry {
		if strings.HasSuffix(text, "\n") {
			body += "\n"
		} else {
			r.mid = true
		}
	}

	return write(body)
}

// railText calls write for text, plain text on the rail r: it is
// normal output, or the text of an entry if entry is set. The caller holds
// print.
//
// The text of consecutive prints is one stream, wherever its writes are
// cut, as with [io.Copy]: an unfinished line goes on with the next write,
// and the empty lines between two lines of text stay. Empty lines at the
// border of another piece make one bare piece of rail at most, and none
// where the rhythm sets one anyway.
func (t *target) railText(r *rail, entry bool, text string, write func(text string) error) error {
	var out strings.Builder

	if r.mid {
		r.mid = false

		// An entry starts on a line of its own, which the screen begins.
		if !entry {
			line, rest, found := strings.Cut(text, "\n")
			if !found {
				r.mid = true

				return write(text)
			}

			out.WriteString(line + "\n")

			text = rest
		}
	}

	if entry && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}

	shown := false

	for text != "" {
		line, rest, found := strings.Cut(text, "\n")
		text = rest

		if found && line == "" {
			r.blanks++

			continue
		}

		switch {
		case r.last == pieceText:
			out.WriteString(strings.Repeat("\n", r.blanks))
		case r.bare(pieceText):
			out.WriteString("\n")
		}

		r.last, r.blanks, shown = pieceText, 0, true

		out.WriteString(line)

		if !found {
			r.mid = true

			break
		}

		out.WriteString("\n")
	}

	if shown {
		r.pieces++
	}

	if out.Len() == 0 {
		return nil
	}

	return write(out.String())
}

// A spacing is what an output printed last on a destination with no flow
// open: what the rule of "Blank lines" in the package documentation needs
// to know at the top level. The writers of one screen share it, so
// standard output and standard error of one terminal are one destination.
// The print lock of the rails guards it.
type spacing struct {
	// started says that something was printed, last is the kind of the
	// last piece that showed a line, and blank says that the last line
	// printed was empty.
	started bool
	last    piece
	blank   bool

	// mid says that the text printed last ended inside a line.
	mid bool
}

// spacingKey is the key of the spacing on a screen.
type spacingKey struct{}

// spacing returns the spacing of the destination of t.
func (t *target) spacing() *spacing {
	sp, _ := t.sw.Value(spacingKey{}, func() any { return new(spacing) }).(*spacing)

	return sp
}

// lead returns the blank line that goes in front of a piece of kind p
// whose text is text, and a line break first where the last text ended
// inside a line. Nothing goes in front of the first piece, and none where
// the last line was empty or the text starts with an empty line: a blank
// line the caller printed counts.
func (sp *spacing) lead(p piece, text string) string {
	if !sp.started || sp.blank || !blankBetween(sp.last, p) {
		return ""
	}

	if sp.mid {
		return "\n\n"
	}

	if strings.HasPrefix(text, "\n") {
		return ""
	}

	return "\n"
}

// shown records that out, a piece of kind p, was printed; for an entry,
// out stands on lines of its own.
func (sp *spacing) shown(p piece, entry bool, out string) {
	if entry && !strings.HasSuffix(out, "\n") {
		out += "\n"
	}

	if out == "" {
		return
	}

	sp.started = true

	if strings.Trim(out, "\n") != "" {
		sp.last = p
	}

	body, ended := strings.CutSuffix(out, "\n")
	if !ended {
		sp.mid, sp.blank = true, false

		return
	}

	if i := strings.LastIndexByte(body, '\n'); i >= 0 {
		sp.blank = i == len(body)-1
	} else {
		sp.blank = body == "" && !sp.mid
	}

	sp.mid = false
}

// spaced calls write for text, a piece of kind p, which is an entry or
// else normal output, after the blank line that the top level puts in
// front of it. The caller holds the print lock of the rails.
func (t *target) spaced(p piece, entry bool, text string, write func(text string) error) error {
	sp := t.spacing()

	lead := sp.lead(p, text)
	if err := t.raw(lead); err != nil {
		return err
	}

	sp.shown(p, false, lead)

	err := write(text)
	sp.shown(p, entry, text)

	return err
}

// spaceRegion prints the blank line that the top level puts in front of a
// live region that shows a piece of kind p. Normal output stands above the
// regions, so it lands right above the region. The caller holds the print
// lock of the rails.
func (t *target) spaceRegion(p piece) {
	sp := t.spacing()

	lead := sp.lead(p, "")
	t.shared.fail(t.raw(lead))
	sp.shown(p, false, lead)
}

// line records that a line with a piece of kind p was printed, whose text
// is not known: what a live region leaves.
func (sp *spacing) line(p piece) {
	sp.started, sp.last, sp.blank, sp.mid = true, p, false, false
}

// raw writes text to the screen of t as it is.
func (t *target) raw(text string) error {
	if text == "" {
		return nil
	}

	_, err := io.WriteString(t.sw, text)

	return err
}

// settle runs act, which opens a live region that shows a piece of kind
// p, after the bare piece of rail that the rhythm of an open flow asks for.
// Normal output stands above the regions, so the piece of rail lands right
// above the region; the region itself is no piece until it closes. The
// result marks the place of the region in the rhythm, for
// [target.settled] and [target.track]. With no flow open, the blank line
// of the top level goes above the region.
func (t *target) settle(p piece, act func()) railPlace {
	openRails.print.Lock()
	defer openRails.print.Unlock()

	r := openRails.top(t.dest)
	if r == nil {
		t.spaceRegion(p)
		act()

		return railPlace{}
	}

	var lead string

	if r.mid {
		lead = "\n"
		r.mid = false
	}

	if r.bare(p) {
		lead += "\n"
		r.last = pieceBlank
	}

	r.blanks = 0

	t.shared.fail(t.raw(lead))

	act()

	live := &liveEnd{}
	r.live = append(r.live, live)

	return railPlace{r: r, pieces: r.pieces, live: live}
}

// track gives end, which ends the live printer or prompt whose region
// opened at the place at, to the rail it opened on. A flow that closes for
// a panic or for [Fatal] calls it first, see [rails.endLive].
func (t *target) track(at railPlace, end func()) {
	if at.live == nil {
		return
	}

	openRails.print.Lock()
	defer openRails.print.Unlock()

	at.live.end = end
}

// settled runs act, which closes a live region that shows a piece of kind
// p and opened at the place at. Output printed since, on this rail or
// another one, may ask for a bare piece of rail above what the region
// leaves.
func (t *target) settled(p piece, at railPlace, act func()) {
	openRails.print.Lock()
	defer openRails.print.Unlock()

	if at.live != nil {
		at.live.done = true
	}

	r := openRails.top(t.dest)
	if r == nil {
		// Output printed since the region opened may ask for a blank line
		// above what the region leaves.
		t.spaceRegion(p)
		act()
		t.spacing().line(p)

		return
	}

	var lead string

	if r.mid {
		lead = "\n"
		r.mid = false
	}

	if (r != at.r || r.pieces != at.pieces) && r.bare(p) {
		lead += "\n"
	}

	t.shared.fail(t.raw(lead))

	act()

	r.shown(p)
}

// sameDest reports whether a and b are the same writer or end up in the
// same place: the same terminal, or the same file or pipe, as standard
// output and standard error of a program whose output goes to one log.
func sameDest(a, b io.Writer) bool {
	if sameScreen(a, b) {
		return true
	}

	fa, okA := a.(*os.File)
	fb, okB := b.(*os.File)

	if !okA || !okB || fa == nil || fb == nil {
		return false
	}

	return sameFile(fa, fb)
}

// sameScreen reports whether a and b share a screen: they are the same
// writer or the same terminal. It applies the rule by which screenFor in
// internal/screen shares a screen to the writers that rails are kept for,
// without a screen at hand.
func sameScreen(a, b io.Writer) bool {
	if a == nil || b == nil {
		return a == b
	}

	if reflect.TypeOf(a) == reflect.TypeOf(b) && reflect.ValueOf(a).Comparable() && a == b {
		return true
	}

	return term.SameTerminal(a, b)
}
