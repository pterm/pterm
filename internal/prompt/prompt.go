// Package prompt runs the loop that every prompt of pterm shares: draw the
// open prompt, read a key, hand it to the prompt, draw again, and leave
// the line of the ending in place of the prompt.
//
// The loop knows nothing about questions and answers. A [Model] holds the
// state of one prompt and decides what a key does; [Run] owns the region
// of the screen, the input, the context and the signals, and always gives
// the terminal back as it found it.
package prompt

import (
	"context"
	"errors"
	"io"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/pterm/pterm/internal/input"
	"github.com/pterm/pterm/internal/screen"
)

// A Model is the state of one open prompt.
//
// Run calls Key and View with a lock held that only they take, so a model
// needs no lock of its own. Key runs on a goroutine of Run while the
// listener goes on reading keys, so that Ctrl+C, a signal and the end of
// the context end the prompt even while Key waits for something slow. View
// runs on whichever goroutine draws the frame; a frame that comes while Key
// runs shows what View returned last.
type Model interface {
	// Key handles one key press and says how the prompt goes on. Ctrl+C
	// never reaches it.
	Key(k input.Key) Step

	// View returns the open prompt for the room it has. A list keeps its
	// scroll position in the model and fits it to size.Rows here.
	View(size screen.Size) screen.Content
}

// A Step says how a prompt goes on after a key.
type Step int

const (
	// Stay keeps the prompt open and draws it again.
	Stay Step = iota

	// Submit ends the prompt with its answer.
	Submit

	// Cancel ends the prompt because the user dismissed it.
	Cancel
)

// An Ending says how a prompt ended.
type Ending int

const (
	// Answered means the model submitted an answer.
	Answered Ending = iota

	// Canceled means the user dismissed the prompt with a key.
	Canceled

	// Interrupted means Ctrl+C, or a signal that ends programs: SIGINT,
	// SIGTERM or SIGHUP.
	Interrupted

	// Done means the context was canceled.
	Done

	// TimedOut means the deadline of the context passed.
	TimedOut

	// Closed means the input ended before an answer.
	Closed
)

// Config is where a prompt runs.
type Config struct {
	// Writer draws the prompt on the screen of its terminal.
	Writer *screen.Writer

	// Terminal is the destination of Writer itself. The loop turns
	// bracketed paste on there while the prompt is open, so that a paste
	// arrives as one key.
	Terminal io.Writer

	// Input is where the keys come from.
	Input *input.Source

	// Reraise sends Ctrl+C and SIGHUP on to the process once the terminal
	// is restored, so that a program without signal handling ends as it
	// would without the prompt. SIGINT and SIGTERM from outside are passed
	// on by the screen, see [screen.Config.NoReraise].
	Reraise bool

	// Final returns what stays on the screen after the ending e. The zero
	// Content leaves nothing.
	Final func(e Ending) screen.Content
}

// Bracketed paste mode makes a terminal mark pasted text, which then
// arrives as one key.
const (
	pasteOn  = "\x1b[?2004h"
	pasteOff = "\x1b[?2004l"
)

// reraiseGrace is how long Run waits for a signal it passed on to end the
// process before it returns to a program that survives it.
const reraiseGrace = 250 * time.Millisecond

// interrupt passes a signal on to the process. Tests replace it.
var interrupt = screen.Interrupt

// run is one prompt while it is open.
type run struct {
	cfg    Config
	model  Model
	turn   *input.Turn
	region *screen.Region

	// modelMu is held for every call of Key and View, and for nothing else.
	modelMu sync.Mutex

	// mu guards the fields below. It is held only to read and set them,
	// never while code of the model or of the caller runs.
	mu sync.Mutex

	// ending is how the prompt ended, once decided is set. The first
	// ending decides; later ones change nothing.
	ending  Ending
	decided bool

	// ended is closed when the ending is decided.
	ended chan struct{}

	// ctrlC says that Ctrl+C ended the prompt.
	ctrlC bool

	// hangup is set when SIGHUP arrived, and outside when the screen
	// reported SIGINT or SIGTERM, which it passes on by itself. Both are
	// set whatever decided the ending.
	hangup, outside bool

	// queue holds the keys that the listener read and the model has not
	// handled, oldest first.
	queue []input.Key

	// working is set while a goroutine hands the queue to the model, and
	// worked is closed when it has returned. inKey is set while it is
	// inside Key, and abandoned once Run has returned without it.
	working, inKey, abandoned bool
	worked                    chan struct{}

	// panicked is what Key or View panicked with on the goroutine of the
	// model, or nil.
	panicked any

	// shown is what View returned last, for size. stale says that a key
	// changed the model since.
	shown screen.Content
	size  screen.Size
	stale bool

	// stop ends the listener, and listened is closed when it has returned,
	// the terminal is out of raw mode and bracketed paste is off.
	stop      context.CancelFunc
	listened  chan struct{}
	listening sync.Once

	// finishing is set by the first call of finish, which closes finished
	// when the region is closed.
	finishing bool
	finished  chan struct{}

	unwatch func()
	closing sync.Once
}

// Run shows the prompt m and reads keys until it ends, and returns how it
// ended.
//
// The prompt opens only when it has its turn on cfg.Input: a second prompt
// on the same input shows nothing until the first one has ended. A context
// that is done while the prompt waits ends it with the line of its ending.
//
// Before Run returns, the region of the prompt is closed with the content
// cfg.Final gives for the ending, the terminal is out of raw mode,
// bracketed paste is off again, and the keys that the prompt read but did
// not use are back on cfg.Input for the next prompt.
//
// Keys go on being read while m handles one. Ctrl+C, a signal and the end
// of ctx end the prompt at once, also while Key waits for a check over the
// network. On an input whose keys go in order (see [input.Turn.InOrder]),
// Ctrl+C waits for the keys before it instead. A Key call that still runs
// then is left to return on its own goroutine, and what it returns is
// dropped; every other goroutine of Run has ended when Run returns. A panic in Key or View closes the prompt with
// what it showed last and goes on on the goroutine that called Run.
//
// Ctrl+C ends the prompt as [Interrupted]. With cfg.Reraise, Run then
// hands the interrupt to the screen, which ends the process the way the
// signal would have.
//
// SIGINT and SIGTERM from outside reach the region through the screen,
// and SIGHUP through a handler of Run; the prompt ends as [Interrupted]
// with its terminal restored, and the signal is passed on as for Ctrl+C,
// also when a key ended the prompt in the same moment. Run returns only if
// the process survives the signal, after a grace of a quarter of a second
// in which the signal ends a process that has no handler for it. A signal
// that cannot be caught, such as SIGKILL, leaves the terminal as it is.
func Run(ctx context.Context, cfg Config, m Model) Ending {
	return newRun(cfg, m).loop(ctx)
}

// newRun returns the prompt m before it opens.
func newRun(cfg Config, m Model) *run {
	return &run{cfg: cfg, model: m, ended: make(chan struct{}), listened: make(chan struct{}), finished: make(chan struct{}), unwatch: func() {}}
}

// loop is [Run] for r.
//
// One rule keeps every ending prompt: no lock that the path of an ending
// takes is held while code of the model or of the caller runs. The model
// runs under modelMu, which only Key and View take, and View does not wait
// for it. The listener, the handlers of the signals, the context and the
// goroutine of the model meet only under mu, which nobody holds for longer
// than a few assignments. So a validator that blocks cannot keep Ctrl+C, a
// signal or the context from ending the prompt and giving the terminal
// back.
//
// The first of them decides the ending; a signal that comes after a key
// decided it is still passed on. The final line is written once, after the
// listener has given the terminal back, and every path that ends the
// prompt returns only after that line is out.
func (r *run) loop(ctx context.Context) Ending {
	cfg := r.cfg

	turn, err := cfg.Input.Take(ctx)
	if err != nil {
		// Only a done context keeps the turn away. The prompt never
		// showed, and leaves the line of its ending all the same.
		e := endingOf(ctx)
		cfg.Writer.Open(screen.Options{}).Finish(cfg.Final(e))

		return e
	}

	r.turn = turn

	var listenCtx context.Context
	listenCtx, r.stop = context.WithCancel(ctx)

	// The handler is in place before anything is drawn, so a hangup
	// cannot end the process with the terminal in raw mode.
	r.unwatch = r.watchHangup()
	r.region = cfg.Writer.Open(screen.Options{OnInterrupt: r.interrupted})

	// close runs however loop leaves, also for a panic of the first view.
	defer r.close()

	r.terminal(pasteOn)
	r.region.SetFunc(r.view)

	// The fields of r say why the listener ended; an error of its own
	// means only that no key will come.
	_ = turn.Listen(listenCtx, r.key)

	r.listenerDone()

	// Keys that were read before the input ended still count. The model
	// gets them unless something else ends the prompt first.
	r.mu.Lock()
	worked, working := r.worked, r.working
	r.mu.Unlock()

	if working {
		select {
		case <-worked:
		case <-r.ended:
		case <-ctx.Done():
		}
	}

	// The handler has seen every SIGHUP that arrived up to here.
	r.unwatch()

	r.mu.Lock()

	switch {
	case r.decided:
	case r.hangup, r.outside:
		r.decide(Interrupted)
	case ctx.Err() != nil:
		r.decide(endingOf(ctx))
	default:
		r.decide(Closed)
	}

	r.mu.Unlock()

	r.close()
	r.waitModel()

	r.mu.Lock()
	ending, panicked := r.ending, r.panicked
	r.mu.Unlock()

	if panicked != nil {
		panic(panicked) //nolint:forbidigo // the panic of the caller's model goes on on the caller's goroutine
	}

	r.passOn()

	return ending
}

// passOn passes the signals on that reached the prompt, with cfg.Reraise.
// Nobody has seen a signal for Ctrl+C, which arrived as a key, or for
// SIGHUP, which only Run handled. The screen passes SIGINT and SIGTERM
// from outside on by itself.
func (r *run) passOn() {
	if !r.cfg.Reraise {
		return
	}

	r.mu.Lock()
	ctrlC, hangup, outside := r.ctrlC, r.hangup, r.outside
	r.mu.Unlock()

	if hangup {
		interrupt(syscall.SIGHUP)
	}

	if ctrlC {
		interrupt(os.Interrupt)
	}

	if hangup || ctrlC || outside {
		// The signal ends the process on another thread. Returning at once
		// would let the program run on and exit with status 0 first.
		timer := time.NewTimer(reraiseGrace)
		<-timer.C
	}
}

// decide sets the ending e, unless the prompt has one already. The caller
// holds mu.
func (r *run) decide(e Ending) {
	if !r.decided {
		r.ending, r.decided = e, true
		close(r.ended)
	}
}

// endingOf returns the ending of a prompt whose context is done.
func endingOf(ctx context.Context) Ending {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return TimedOut
	}

	return Done
}

// key takes one key press from the listener. It never waits for the
// model: the goroutine of the model handles the key.
func (r *run) key(k input.Key) (stop bool, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	switch {
	case r.decided:
		// The listener read on after the ending; the key belongs to the
		// next prompt.
		r.queue = append(r.queue, k)

		return true, nil

	case k.Name == input.Interrupt && (!r.working || !r.turn.InOrder()):
		// The keys before Ctrl+C were typed for this prompt.
		r.queue = nil
		r.decide(Interrupted)
		r.ctrlC = true

		return true, nil
	}

	r.queue = append(r.queue, k)

	if !r.working {
		r.working, r.worked = true, make(chan struct{})

		// The goroutine ends when the queue is empty or the prompt ended.
		go r.work(r.worked)
	}

	return false, nil
}

// work hands the keys of the queue to the model, one after another, until
// the queue is empty or the prompt ended.
func (r *run) work(worked chan struct{}) {
	defer close(worked)
	defer r.recoverModel()

	for {
		r.mu.Lock()

		if r.decided || len(r.queue) == 0 {
			r.working = false
			r.mu.Unlock()

			return
		}

		k := r.queue[0]
		r.queue = r.queue[1:]

		if k.Name == input.Interrupt {
			// Ctrl+C of a source whose keys go in order, behind the keys
			// that came before it.
			r.decide(Interrupted)
			r.ctrlC = true
			r.working = false
			r.stop()
			r.mu.Unlock()

			return
		}

		r.inKey = true

		r.mu.Unlock()

		step := r.modelKey(k)

		r.mu.Lock()

		r.inKey = false

		if !r.decided {
			switch step {
			case Submit:
				r.decide(Answered)
			case Cancel:
				r.decide(Canceled)
			}

			if r.decided {
				// The keys behind this one belong to the next prompt.
				r.stop()
			}
		}

		ended := r.decided
		r.working = !ended

		r.mu.Unlock()

		if ended {
			return
		}

		r.region.Refresh()
	}
}

// modelKey calls Key of the model under modelMu.
//
// A frame that comes while Key runs shows the last view, so a key that may
// make Key wait first brings that view up to date: one that types no text,
// such as the enter that runs a validator. A key that types text never
// waits, and skipping the view for it keeps a long run of typed characters
// from drawing the field once per character.
func (r *run) modelKey(k input.Key) Step {
	r.modelMu.Lock()
	defer r.modelMu.Unlock()

	r.mu.Lock()
	stale, size := r.stale, r.size
	r.mu.Unlock()

	if stale && k.Text == "" {
		c := r.model.View(size)

		r.mu.Lock()
		r.shown, r.stale = c, false
		r.mu.Unlock()
	}

	step := r.model.Key(k)

	r.mu.Lock()
	r.stale = true
	r.mu.Unlock()

	return step
}

// recoverModel ends the prompt for a panic on the goroutine of the model,
// and passes the panic to Run. When Run has returned already, nobody takes
// it, and it ends the program like the panic of any goroutine.
func (r *run) recoverModel() {
	p := recover()
	if p == nil {
		return
	}

	r.mu.Lock()
	r.panicked = p
	r.inKey, r.working = false, false
	r.decide(Closed)
	abandoned := r.abandoned
	r.mu.Unlock()

	if abandoned {
		panic(p) //nolint:forbidigo // the panic of the caller's model, which nobody waits for any more
	}

	r.stop()
}

// waitModel waits for the goroutine of the model, unless it is inside a
// Key call that the ending left behind.
func (r *run) waitModel() {
	r.mu.Lock()

	worked, inKey := r.worked, r.inKey
	if worked != nil && inKey {
		r.abandoned = true
		worked = nil
	}

	r.mu.Unlock()

	if worked != nil {
		<-worked
	}
}

// view draws the model for the screen. While Key runs, the frame shows
// what View returned last: a frame never waits for the model.
func (r *run) view(size screen.Size) screen.Content {
	if !r.modelMu.TryLock() {
		r.mu.Lock()
		defer r.mu.Unlock()

		return r.shown
	}

	c := func() screen.Content {
		defer r.modelMu.Unlock()

		return r.model.View(size)
	}()

	r.mu.Lock()
	r.shown, r.size, r.stale = c, size, false
	r.mu.Unlock()

	return c
}

// listenerDone stops the listener, which has returned or is about to, and
// turns bracketed paste off. Only the first call does anything; it closes
// listened at its end.
func (r *run) listenerDone() {
	r.listening.Do(func() {
		r.stop()
		r.terminal(pasteOff)
		close(r.listened)
	})
}

// finish closes the region with the content of the ending. After a panic,
// which leaves no ending or one of the model's own, the region keeps what
// it showed last. The first call does it, and every other call returns
// only once it is done.
func (r *run) finish() {
	r.mu.Lock()

	if r.finishing {
		finished := r.finished
		r.mu.Unlock()

		<-finished

		return
	}

	r.finishing = true
	e, ended, shown := r.ending, r.decided && r.panicked == nil, r.shown

	r.mu.Unlock()

	if ended {
		r.region.Finish(r.cfg.Final(e))
	} else {
		r.region.Finish(screen.Content{Mark: shown.Mark, Text: shown.Text})
	}

	close(r.finished)
}

// close gives everything of the open prompt back: the listener, the
// terminal, the handler of SIGHUP, the region, the unused keys and the
// turn. Only the first call does anything.
func (r *run) close() {
	r.closing.Do(func() {
		r.listenerDone()
		r.unwatch()
		r.finish()

		r.mu.Lock()
		unused := r.queue
		r.queue = nil
		r.mu.Unlock()

		r.turn.Unread(unused...)
		r.turn.Release()
	})
}

// interrupted is the OnInterrupt of the region: SIGINT or SIGTERM arrived.
// It stops the listener, waits until it has given the terminal back and
// returns once the final line is out. The keyboard puts back the terminal
// mode it found, and closing the region before would let it switch the
// echo off again after the screen switched it on.
func (r *run) interrupted() {
	r.mu.Lock()
	r.outside = true
	r.decide(Interrupted)
	r.mu.Unlock()

	r.stop()
	<-r.listened
	r.finish()
}

// watchHangup ends the prompt when the process receives SIGHUP, which the
// screen does not handle, and returns the function that stops watching. Calls of
// that function after the first do nothing.
// A program that ignores SIGHUP keeps ignoring it.
func (r *run) watchHangup() (unwatch func()) {
	if signal.Ignored(syscall.SIGHUP) {
		return func() {}
	}

	ch := make(chan os.Signal, 1)
	quit, done := make(chan struct{}), make(chan struct{})

	signal.Notify(ch, syscall.SIGHUP)

	// The goroutine ends with the first SIGHUP or when unwatch closes quit.
	go func() {
		defer close(done)

		select {
		case <-ch:
			r.hungUp()

		case <-quit:
		}
	}()

	var once sync.Once

	return func() {
		once.Do(func() {
			signal.Stop(ch)
			close(quit)
			<-done
		})
	}
}

// hungUp ends the prompt for SIGHUP. The signal is passed on whatever
// ending came first.
func (r *run) hungUp() {
	r.mu.Lock()
	r.hangup = true
	r.decide(Interrupted)
	r.mu.Unlock()

	r.stop()
}

// terminal writes a mode sequence straight to the terminal. It moves no
// cursor, so the screen does not need to know about it.
func (r *run) terminal(seq string) {
	if r.cfg.Terminal == nil {
		return
	}

	// A terminal that takes no output loses only the paste marks.
	_, _ = io.WriteString(r.cfg.Terminal, seq)
}
