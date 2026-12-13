package screen

import (
	"os"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"time"
)

// watch is the signal handling of the package. A handler for the signals
// that end programs, see endSignals, is installed exactly while live
// regions are open or decorators with an OnInterrupt callback are pushed,
// on any screen: a program that draws nothing keeps the signal behavior it
// chose itself.
// A signal that the program ignores gets no handler.
var watch struct {
	sync.Mutex

	live  int // open live regions and decorators with OnInterrupt
	quiet int // those of them whose writer sets Config.NoReraise
	w     *watcher

	// passing is set from the end of a cleanup until the signal is passed
	// on. No handler is installed meanwhile, so that none takes the signal
	// that the process sends itself.
	passing bool
}

// watcher is one installed handler. Its goroutine ends after it handled a
// signal that ends programs, or when stop is closed; done is closed when it
// has returned.
type watcher struct {
	// ch receives the signals of the operating system, forced those that
	// Interrupt makes up. The two stay apart, because the program has seen
	// the first kind and nobody has seen the second.
	ch     chan os.Signal
	forced chan os.Signal

	// suspend receives the signal that asks the process to stop, resume the
	// one that tells it that it runs again.
	suspend chan os.Signal
	resume  chan os.Signal

	stop chan struct{}
	done chan struct{}

	// handling is set while the goroutine closes the regions for a signal.
	// Closing the last region then leaves the watcher alone.
	handling bool

	// quiet says that a received signal is not sent again: a region of a
	// writer with Config.NoReraise was open when the signal arrived, or
	// when the handler was removed.
	quiet bool
}

// raise sends a signal to the own process. Tests replace it.
var raise = raiseSignal

// Interrupt handles sig as if the process had received it. Callers that put
// the terminal into raw mode use it, because Ctrl+C then arrives as a key
// and not as a signal.
//
// Like for a received signal, the screen runs the [Options.OnInterrupt]
// callbacks of the live regions, closes the regions that are still open
// with their last content, shows the cursor and removes its signal handler.
// Then it sends sig to the process, also for writers with
// [Config.NoReraise], because nobody else has seen this signal yet.
// Whatever the program does about sig without this package happens next:
// the default action ends the process, a handler of the program runs. On
// Windows, where a process cannot signal itself, the screen ends the
// process as described for [Config.NoReraise].
//
// The cleanup has one second. A terminal that takes no output and a
// callback that does not return cannot keep the signal from being sent.
//
// Interrupt returns if the process survives, after a short grace in which
// the operating system delivers the signal. The caller should stop what it
// is doing and return.
//
// Interrupt must not be called from an OnInterrupt callback or a view.
func Interrupt(sig os.Signal) {
	for {
		watch.Lock()
		w := watch.w
		watch.Unlock()

		if w == nil {
			// No live region is open, so there is nothing to clean up.
			raise(sig)

			return
		}

		select {
		case w.forced <- sig:
			<-w.done

			return

		case <-w.done:
			// The handler went away before it took the signal. A region
			// that opened since has a handler of its own.
		}
	}
}

// Interrupting returns a channel that is closed when the screen has
// handled the signal whose [Options.OnInterrupt] callbacks run now: the
// regions are closed, the terminals restored, and the signal was passed on
// with the grace in which it ends a process that has no handler for it.
// The owner of a region learns this way when it may go on: returning to
// the program earlier would let the program end with status 0 before the
// signal ended it.
//
// Call it from an OnInterrupt callback. Elsewhere, and in a callback that
// runs after the screen gave up waiting for it, it returns a closed
// channel.
func Interrupting() <-chan struct{} {
	watch.Lock()
	defer watch.Unlock()

	if w := watch.w; w != nil && w.handling {
		return w.done
	}

	return closedRegion
}

// watchRegion counts one more open live region and installs the handler
// for the first. quiet is the Config.NoReraise of the region's writer.
func watchRegion(quiet bool) {
	watch.Lock()
	defer watch.Unlock()

	watch.live++

	if quiet {
		watch.quiet++
	}

	if watch.w == nil && !watch.passing {
		startWatcher()
	}
}

// unwatchRegion counts one live region less and removes the handler with
// the last. It returns when the goroutine of the handler has ended. quiet
// is the Config.NoReraise of the region's writer.
func unwatchRegion(quiet bool) {
	watch.Lock()

	watch.live--

	var w *watcher
	if watch.live == 0 && watch.w != nil && !watch.w.handling {
		w = watch.w
		w.quiet = watch.quiet > 0
		watch.w = nil
	}

	if quiet {
		watch.quiet--
	}

	watch.Unlock()

	if w == nil {
		return
	}

	w.uninstall()
	close(w.stop)
	<-w.done
}

// startWatcher installs the handler. The caller holds the lock of watch.
func startWatcher() {
	w := &watcher{
		ch:      make(chan os.Signal, 1),
		forced:  make(chan os.Signal),
		suspend: make(chan os.Signal, 1),
		resume:  make(chan os.Signal, 1),
		stop:    make(chan struct{}),
		done:    make(chan struct{}),
	}
	watch.w = w

	// A signal that the program ignores stays ignored: a handler would
	// replace the ignoring, and the program would lose its regions to a
	// signal it asked not to get. Notify without signals means all of them.
	notify := func(c chan os.Signal, sigs ...os.Signal) {
		if sigs = notIgnored(sigs...); len(sigs) > 0 {
			signal.Notify(c, sigs...)
		}
	}

	notify(w.ch, endSignals...)
	notify(w.suspend, suspendSignals...)
	notify(w.resume, resumeSignals...)

	// The goroutine ends after a signal that ends programs, or when
	// unwatchRegion closes stop.
	go w.run()
}

// uninstall removes the handler from all signals.
func (w *watcher) uninstall() {
	signal.Stop(w.ch)
	signal.Stop(w.suspend)
	signal.Stop(w.resume)
}

func (w *watcher) run() {
	defer close(w.done)

	interrupted := false

	for handled := false; !handled; {
		select {
		case sig := <-w.ch:
			interrupted = w.interrupt()
			w.pass(sig)

			handled = true

		case sig := <-w.forced:
			interrupted = w.interrupt()

			raise(sig)

			handled = true

		case <-w.suspend:
			w.suspendProcess()

		case <-w.resume:
			onScreens((*screen).resume)

		case <-w.stop:
			handled = true
		}
	}

	// A signal that arrived while another one was handled, or while the
	// handler was being removed, must not get lost. The handler is gone by
	// now, so raising it reaches the program's own handling.
	select {
	case sig := <-w.ch:
		w.pass(sig)
	default:
	}

	if interrupted {
		replaceWatcher()
	}
}

// replaceWatcher installs a handler for the regions that are open after a
// signal was passed on: regions that opened during the cleanup, and
// regions whose callback has not returned in time. Installed earlier, the
// handler would take the signal that the process sent itself, and a
// callback that never returns would keep every signal from ending the
// program.
func replaceWatcher() {
	watch.Lock()
	defer watch.Unlock()

	watch.passing = false

	if watch.w == nil && watch.live > 0 {
		startWatcher()
	}
}

// resumeGrace is how long the screen waits for the signal that says that the
// process runs again, when stopping the process came back at once.
const resumeGrace = 100 * time.Millisecond

// stopSelf stops the own process. Tests replace it.
var stopSelf = stopProcess

// suspendProcess does what Ctrl+Z asks for: it gives the terminals back to
// the shell, stops the process, and draws the regions again once the
// process runs on.
//
// The stop is not the one the signal stands for. Once a Go program has
// called signal.Notify for SIGTSTP, the runtime keeps its own handler for
// the signal, also after signal.Stop and signal.Reset, and that handler
// drops a SIGTSTP that no channel wants. The default action, which stops
// the process, cannot be reached any more. The screen sends itself SIGSTOP,
// which no handler sees. The shell shows the job as stopped by that signal
// and continues it like any other. A program that handles SIGTSTP itself
// gets the signal too, since Go delivers it to every handler, and is
// stopped all the same.
func (w *watcher) suspendProcess() {
	onScreens((*screen).suspend)

	// The call returns when the process runs again, or at once where the
	// process cannot be stopped, as the first process of a container.
	stopSelf()

	// The signal that tells of the continuing is on its way. Waiting for
	// it here keeps it from starting a second redraw.
	timer := time.NewTimer(resumeGrace)
	defer timer.Stop()

	select {
	case <-w.resume:
	case <-timer.C:
	case <-w.stop:
	}

	onScreens((*screen).resume)
}

// suspend takes the regions off the terminal, shows the cursor and turns
// the echo back on if the screen turned it off. Other modes of the
// terminal, such as the raw mode of a prompt, stay for the shell to reset.
// The regions stay open, and resume draws them again.
func (s *screen) suspend() {
	s.lock()
	defer s.unlock()

	if s.lw == nil {
		return
	}

	s.paused = true
	s.frame()
	s.restoreEcho()
}

// resume draws the regions again after the process was stopped. Whoever had
// the terminal in between left the cursor anywhere, so the regions start
// over on the row it is on, which a shell leaves empty.
func (s *screen) resume() {
	s.lock()
	defer s.unlock()

	s.paused = false

	if s.lw == nil {
		return
	}

	s.lead = append(s.lead, seqReturn...)
	s.lead = append(s.lead, seqEraseDown...)
	s.lines, s.counts, s.placed = nil, nil, nil

	// The frame states that the cursor is hidden once more.
	s.hidden = false

	s.muteEcho(s.lw)

	// The regions are back at once. Their views run again if the terminal
	// has another size by now.
	s.frame()
	s.resize()
}

// notIgnored returns those of sigs that the program does not ignore, in a
// new slice: sigs is a list of the package that must stay as it is.
func notIgnored(sigs ...os.Signal) []os.Signal {
	return slices.DeleteFunc(slices.Clone(sigs), signal.Ignored)
}

// pass sends a received signal to the process again, unless a writer said
// that the program handles signals itself.
func (w *watcher) pass(sig os.Signal) {
	watch.Lock()
	quiet := w.quiet
	watch.Unlock()

	if !quiet {
		raise(sig)
	}
}

// interrupt cleans up all screens and removes the handler. It reports
// whether w was the installed handler, which [replaceWatcher] then
// replaces once the signal is passed on.
func (w *watcher) interrupt() (installed bool) {
	// The handler may be on its way out, with the regions gone that would
	// have spoken for the signal. What they said stands.
	watch.Lock()
	w.handling = true
	w.quiet = w.quiet || watch.quiet > 0
	watch.Unlock()

	onScreens((*screen).interrupt)

	watch.Lock()

	if watch.w == w {
		watch.w, watch.passing = nil, true
		installed = true
	}

	watch.Unlock()

	// The handler stays installed until here, so a second signal during the
	// cleanup cannot end the process with a hidden cursor.
	w.uninstall()

	return installed
}

// onScreens runs clean for every screen with open regions or decorators,
// and returns when all calls have returned or interruptGrace has passed.
//
// A terminal that takes no output keeps its screen locked, and a callback
// of the program may not return. Neither may stop a signal from ending the
// program, so the cleanup does not wait for them forever. A call that is
// late runs on and restores its terminal once it gets the chance.
func onScreens(clean func(*screen)) {
	registry.Lock()
	screens := slices.Clone(registry.held)
	registry.Unlock()

	done := make(chan struct{})

	// The goroutines end with the calls of clean.
	go func() {
		defer close(done)

		var wg sync.WaitGroup

		for _, s := range screens {
			wg.Go(func() { clean(s) })
		}

		wg.Wait()
	}()

	timer := time.NewTimer(interruptGrace)
	defer timer.Stop()

	select {
	case <-done:
	case <-timer.C:
		// What needs no write to the terminal can still be put back.
		for _, s := range screens {
			s.restoreEcho()
		}
	}
}

// interrupt runs the interrupt callbacks of the live regions, then those
// of the decorators, and closes the regions that the callbacks left open
// with their last content.
func (s *screen) interrupt() {
	for _, r := range s.openRegions() {
		// The callback runs without the lock: it closes its own region.
		if r.live && r.onInterrupt != nil && !s.closed(r) {
			r.onInterrupt()
		}
	}

	s.interruptDecorators()
	s.restore()
}

// Restore puts every terminal back into the state in which a program
// should leave it: it closes the live regions with the content they showed
// last, shows the cursor, prints the output that was held back and ends the
// style that the normal output left open. Unlike a signal it calls no
// [Options.OnInterrupt] and sends nothing to the process.
//
// Call it before the process ends in a way this package cannot see, such as
// a call of os.Exit. A terminal that takes no output keeps Restore for at
// most one second.
func Restore() {
	onScreens((*screen).restore)
}

// restore is [Restore] for one screen.
func (s *screen) restore() {
	s.lock()
	defer s.unlock()

	s.abandon()

	var out []byte

	// An unfinished line that is still waiting would be lost with the
	// process.
	if len(s.pending) > 0 {
		w := s.holder

		out = append(out, s.style.close()...)

		if s.mid {
			out = append(out, '\n')
		}

		lines, _ := s.layout(w, Text(string(s.pending)), w.cols(), &s.style)
		out = append(out, strings.Join(lines, "\n")...)
		s.pending, s.mid = nil, true
	} else {
		out = append(out, s.style.close()...)
	}

	s.style, s.carry = style{}, ""

	if len(out) > 0 || s.broken {
		// Restoring has no error path, so the next Write reports a failure.
		_, err := s.direct(s.out, out)
		s.report(err)
	}
}

// openRegions returns the regions that are open on the screen.
func (s *screen) openRegions() []*Region {
	s.lock()
	defer s.unlock()

	return slices.Clone(s.regions)
}

// closed reports whether r is closed.
func (s *screen) closed(r *Region) bool {
	s.lock()
	defer s.unlock()

	return r.closed
}

// interruptGrace is how long the cleanup for a signal may take before the
// signal is passed on without it.
const interruptGrace = time.Second
