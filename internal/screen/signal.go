package screen

import (
	"os"
	"os/signal"
	"slices"
	"sync"
	"syscall"
)

// watch is the signal handling of the package. A handler for SIGINT and
// SIGTERM is installed exactly while live regions are open, on any screen:
// a program that draws nothing keeps the signal behavior it chose itself.
// A signal that the program ignores gets no handler.
var watch struct {
	sync.Mutex

	live  int // open live regions of all screens
	quiet int // those of them whose writer sets Config.NoReraise
	w     *watcher
}

// watcher is one installed handler. Its goroutine handles one signal or
// ends when stop is closed; done is closed when it has returned.
type watcher struct {
	// ch receives the signals of the operating system, forced those that
	// Interrupt makes up. The two stay apart, because the program has seen
	// the first kind and nobody has seen the second.
	ch     chan os.Signal
	forced chan os.Signal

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
// the default action ends the process, a handler of the program runs.
//
// Interrupt returns if the process survives, and it may return before the
// default action has ended the process. The caller should stop what it is
// doing and return.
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

// watchRegion counts one more open live region and installs the handler
// for the first. quiet is the Config.NoReraise of the region's writer.
func watchRegion(quiet bool) {
	watch.Lock()
	defer watch.Unlock()

	watch.live++

	if quiet {
		watch.quiet++
	}

	if watch.w == nil {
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

	signal.Stop(w.ch)
	close(w.stop)
	<-w.done
}

// startWatcher installs the handler. The caller holds the lock of watch.
func startWatcher() {
	w := &watcher{
		ch:     make(chan os.Signal, 1),
		forced: make(chan os.Signal),
		stop:   make(chan struct{}),
		done:   make(chan struct{}),
	}
	watch.w = w

	// A signal that the program ignores stays ignored: a handler would
	// replace the ignoring, and the program would lose its regions to a
	// signal it asked not to get. Notify without signals means all of them.
	if sigs := notIgnored(os.Interrupt, syscall.SIGTERM); len(sigs) > 0 {
		signal.Notify(w.ch, sigs...)
	}

	// The goroutine ends after one signal, or when unwatchRegion closes stop.
	go w.run()
}

func (w *watcher) run() {
	defer close(w.done)

	select {
	case sig := <-w.ch:
		w.interrupt()
		w.pass(sig)

	case sig := <-w.forced:
		w.interrupt()
		raise(sig)

	case <-w.stop:
	}

	// A signal that arrived while another one was handled, or while the
	// handler was being removed, must not get lost. The handler is gone by
	// now, so raising it reaches the program's own handling.
	select {
	case sig := <-w.ch:
		w.pass(sig)
	default:
	}
}

// notIgnored returns those of sigs that the program does not ignore.
func notIgnored(sigs ...os.Signal) []os.Signal {
	return slices.DeleteFunc(sigs, signal.Ignored)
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

// interrupt cleans up all screens and removes the handler.
func (w *watcher) interrupt() {
	watch.Lock()
	w.handling = true
	w.quiet = watch.quiet > 0
	watch.Unlock()

	registry.Lock()
	screens := slices.Clone(registry.held)
	registry.Unlock()

	for _, s := range screens {
		s.interrupt()
	}

	watch.Lock()

	if watch.w == w {
		watch.w = nil

		// Regions opened during the cleanup need a handler of their own.
		if watch.live > 0 {
			startWatcher()
		}
	}

	watch.Unlock()

	// The handler stays installed until here, so a second signal during the
	// cleanup cannot end the process with a hidden cursor.
	signal.Stop(w.ch)
}

// interrupt runs the interrupt callbacks of the live regions and closes
// the regions that the callbacks left open with their last content.
func (s *screen) interrupt() {
	s.mu.Lock()
	regions := slices.Clone(s.regions)
	s.mu.Unlock()

	for _, r := range regions {
		if !r.live || r.onInterrupt == nil {
			continue
		}

		s.mu.Lock()
		closed := r.closed
		s.mu.Unlock()

		// The callback runs without the lock: it closes its own region.
		if !closed {
			r.onInterrupt()
		}
	}

	s.mu.Lock()
	defer s.unlock()

	s.abandon()
}
