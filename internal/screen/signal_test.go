package screen

import (
	"fmt"
	"os"
	"slices"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"
)

// recordRaise replaces the function that sends a signal to the process and
// returns the signals it was asked to send.
func recordRaise(t *testing.T) func() []os.Signal {
	t.Helper()

	var (
		mu     sync.Mutex
		raised []os.Signal
	)

	old := raise
	raise = func(sig os.Signal) {
		mu.Lock()
		defer mu.Unlock()

		raised = append(raised, sig)
	}

	t.Cleanup(func() { raise = old })

	return func() []os.Signal {
		mu.Lock()
		defer mu.Unlock()

		return slices.Clone(raised)
	}
}

func watching() bool {
	watch.Lock()
	defer watch.Unlock()

	return watch.w != nil
}

func TestInterrupt(t *testing.T) {
	for _, sig := range []os.Signal{os.Interrupt, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			raised := recordRaise(t)

			synctest.Test(t, func(t *testing.T) {
				v := newVT(40, 10)
				w := NewWriter(v, v.config())

				fmt.Fprintln(w, "log")

				if watching() {
					t.Error("a signal handler is installed before any region is open")
				}

				spinner := w.Open(Options{})
				spinner.Set(Text("spinner frame"))

				calls := 0

				var prompt *Region

				prompt = w.Open(Options{OnInterrupt: func() {
					calls++

					prompt.Finish(Text("prompt interrupted"))
				}})
				prompt.Set(Text("prompt?\n> answer"))

				closed := w.Open(Options{OnInterrupt: func() { t.Error("OnInterrupt ran for a region that was closed before the signal") }})
				closed.Erase()

				silent := w.Open(Options{OnInterrupt: func() { calls++ }})
				silent.Set(Text("kept as it is"))
				synctest.Sleep(DefaultFrameInterval)

				if !watching() {
					t.Error("no signal handler is installed while regions are open")
				}

				Interrupt(sig)

				if got, want := raised(), []os.Signal{sig}; !slices.Equal(got, want) {
					t.Errorf("signals passed on after Interrupt(%v) = %v; want %v", sig, got, want)
				}

				if calls != 2 {
					t.Errorf("OnInterrupt calls = %d; want 2", calls)
				}

				if got, want := v.text(), "log\nprompt interrupted\nspinner frame\nkept as it is"; got != want {
					t.Errorf("text after Interrupt(%v) = %q; want %q", sig, got, want)
				}

				if v.cursorHidden() {
					t.Errorf("cursor is hidden after Interrupt(%v); want visible", sig)
				}

				if x, _ := v.cursor(); x != 0 {
					t.Errorf("cursor column after Interrupt(%v) = %d; want 0", sig, x)
				}

				if watching() {
					t.Errorf("a signal handler is still installed after Interrupt(%v)", sig)
				}

				if got := openScreens(); got != 0 {
					t.Errorf("screens with regions or decorators after Interrupt(%v) = %d; want 0", sig, got)
				}

				// The regions are closed; their owners may still call them.
				before := v.writeCount()

				spinner.Set(Text("late"))
				spinner.Finish(Text("late"))
				silent.Erase()

				if got := v.writeCount(); got != before {
					t.Errorf("writes by regions closed by Interrupt(%v) = %d; want 0", sig, got-before)
				}

				// The program survived, so the screen keeps working.
				r := w.Open(Options{})
				r.Set(Text("next"))
				r.Finish(Text("next done"))

				if got, want := v.text(), "log\nprompt interrupted\nspinner frame\nkept as it is\nnext done"; got != want {
					t.Errorf("text after a region opened after Interrupt(%v) = %q; want %q", sig, got, want)
				}
			})
		})
	}
}

// A signal made up by Interrupt has reached nobody else, so it is passed on
// even for a program that handles signals itself.
func TestInterruptWithNoReraise(t *testing.T) {
	raised := recordRaise(t)

	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		cfg := v.config()
		cfg.NoReraise = true
		w := NewWriter(v, cfg)

		r := w.Open(Options{})
		r.Set(Text("working"))

		Interrupt(os.Interrupt)

		if got, want := raised(), []os.Signal{os.Interrupt}; !slices.Equal(got, want) {
			t.Errorf("signals passed on by Interrupt with NoReraise = %v; want %v", got, want)
		}

		if got, want := v.text(), "working"; got != want {
			t.Errorf("text after Interrupt = %q; want %q", got, want)
		}

		if v.cursorHidden() {
			t.Error("cursor is hidden after Interrupt; want visible")
		}
	})
}

func TestInterruptWithoutRegions(t *testing.T) {
	raised := recordRaise(t)

	synctest.Test(t, func(t *testing.T) {
		var out safeBuffer

		// A static region does not count: nothing on the terminal needs
		// to be restored for it.
		w := NewWriter(&out, Config{})
		interrupted := false
		r := w.Open(Options{Announce: true, OnInterrupt: func() { interrupted = true }})
		r.Set(Text("static"))

		if watching() {
			t.Error("a signal handler is installed for a static region")
		}

		Interrupt(os.Interrupt)

		if got, want := raised(), []os.Signal{os.Interrupt}; !slices.Equal(got, want) {
			t.Errorf("signals passed on = %v; want %v", got, want)
		}

		if interrupted {
			t.Error("OnInterrupt ran for a static region")
		}

		r.Finish(Text("static done"))

		if got, want := out.String(), "static\nstatic done\n"; got != want {
			t.Errorf("static output around Interrupt = %q; want %q", got, want)
		}
	})
}

// The handler is installed with the first live region and removed with the
// last, and nothing of the engine keeps running afterwards: the bubble of
// the test fails if a goroutine that started in it is left when it ends.
func TestNoGoroutineLeft(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		w := NewWriter(v, v.config())

		a := w.Open(Options{})
		b := w.Open(Options{})

		if !watching() {
			t.Error("no signal handler is installed while regions are open")
		}

		// Leave a frame timer and a view behind.
		a.Set(Text("one"))
		a.Set(Text("two"))
		b.SetFunc(func(Size) Content { return Text("view") })
		b.Refresh()
		v.resize(30, 10)

		a.Erase()

		if !watching() {
			t.Error("the signal handler went away with a region still open")
		}

		b.Finish(Text("done"))

		if watching() {
			t.Error("a signal handler is still installed after the last region closed")
		}

		if got := openScreens(); got != 0 {
			t.Errorf("screens with regions or decorators = %d; want 0", got)
		}
	})
}

// A signal from the operating system that arrives together with a call of
// Interrupt stays what it is: the program has seen it, so NoReraise holds
// for it, while the signal of Interrupt is passed on.
func TestInterruptNextToSignal(t *testing.T) {
	// Whichever of the two the handler takes first, the result is the same.
	for range 50 {
		raised := recordRaise(t)

		synctest.Test(t, func(t *testing.T) {
			v := newVT(40, 10)
			cfg := v.config()
			cfg.NoReraise = true
			w := NewWriter(v, cfg)

			r := w.Open(Options{})
			r.Set(Text("working"))

			// What the os/signal package does when the signal arrives.
			watch.Lock()
			watch.w.ch <- syscall.SIGTERM
			watch.Unlock()

			Interrupt(os.Interrupt)

			if got, want := raised(), []os.Signal{os.Interrupt}; !slices.Equal(got, want) {
				t.Errorf("signals passed on = %v; want %v", got, want)
			}

			if v.cursorHidden() {
				t.Error("cursor is hidden after Interrupt; want visible")
			}
		})
	}
}

// A signal that arrives while the handler is being removed is passed on,
// whether the handler notices the signal first or its own end.
func TestSignalDuringHandlerRemoval(t *testing.T) {
	raised := recordRaise(t)

	const rounds = 100

	for range rounds {
		w := &watcher{
			ch:     make(chan os.Signal, 1),
			forced: make(chan os.Signal),
			stop:   make(chan struct{}),
			done:   make(chan struct{}),
		}

		w.ch <- syscall.SIGTERM

		close(w.stop)
		w.run()
	}

	if got := len(raised()); got != rounds {
		t.Errorf("signals passed on by %d handlers that were removed with a signal waiting = %d; want %d", rounds, got, rounds)
	}
}

// deliver hands sig to the handler the way the os/signal package does and
// waits until the handler is done with it.
func deliver(t *testing.T, sig os.Signal) {
	t.Helper()

	watch.Lock()
	w := watch.w
	watch.Unlock()

	if w == nil {
		t.Fatal("no signal handler is installed")
	}

	w.ch <- sig

	<-w.done
}

// The handler belongs to the process. The writers that hold live regions
// when a signal arrives decide together what happens to it: one with
// NoReraise among them keeps it from being sent again.
func TestNoReraiseWithSeveralWriters(t *testing.T) {
	tests := []struct {
		name string

		// loud and quiet say whether a region of the writer without and of
		// the writer with NoReraise is open when the signal arrives.
		loud, quiet bool
		wantRaised  bool
	}{
		{name: "only a writer that passes signals on", loud: true, wantRaised: true},
		{name: "only a writer with NoReraise", quiet: true},
		{name: "both", loud: true, quiet: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raised := recordRaise(t)

			synctest.Test(t, func(t *testing.T) {
				a, b := newVT(40, 10), newVT(40, 10)

				loud := NewWriter(a, a.config())

				cfg := b.config()
				cfg.NoReraise = true
				quiet := NewWriter(b, cfg)

				// A region with NoReraise that is closed again has no say.
				keep := loud.Open(Options{})
				quiet.Open(Options{}).Erase()

				var regions []*Region

				if tt.loud {
					regions = append(regions, loud.Open(Options{}))
				}

				if tt.quiet {
					regions = append(regions, quiet.Open(Options{}))
				}

				keep.Erase()

				deliver(t, syscall.SIGTERM)

				want := []os.Signal(nil)
				if tt.wantRaised {
					want = []os.Signal{syscall.SIGTERM}
				}

				if got := raised(); !slices.Equal(got, want) {
					t.Errorf("signals passed on = %v; want %v", got, want)
				}

				if a.cursorHidden() || b.cursorHidden() {
					t.Error("a cursor is hidden after the signal; want both visible")
				}

				for _, r := range regions {
					r.Erase()
				}
			})
		})
	}
}

// stalled is a terminal that stops taking output while its gate is shut,
// like one behind a dead connection.
type stalled struct {
	*vt

	gate chan struct{}
}

func (s *stalled) Write(p []byte) (int, error) {
	<-s.gate

	return s.vt.Write(p)
}

// A terminal that takes no output must not keep a signal from ending the
// program. The cleanup gets a limited time and finishes later, when the
// terminal takes output again.
func TestInterruptWithStalledTerminal(t *testing.T) {
	raised := recordRaise(t)

	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		gate := make(chan struct{})
		close(gate)

		dest := &stalled{vt: v, gate: gate}
		w := NewWriter(dest, v.config())

		r := w.Open(Options{})
		r.Set(Text("spin"))

		// The write stays inside the terminal and keeps the screen busy.
		dest.gate = make(chan struct{})

		go fmt.Fprintln(w, "log")

		synctest.Wait()

		start := time.Now()

		Interrupt(os.Interrupt)

		if got := time.Since(start); got != interruptGrace {
			t.Errorf("Interrupt with a stalled terminal returned after %v; want %v", got, interruptGrace)
		}

		if got, want := raised(), []os.Signal{os.Interrupt}; !slices.Equal(got, want) {
			t.Errorf("signals passed on = %v; want %v", got, want)
		}

		close(dest.gate)
		synctest.Wait()

		if got, want := v.text(), "log\nspin"; got != want {
			t.Errorf("text after the terminal took output again = %q; want %q", got, want)
		}

		if v.cursorHidden() {
			t.Error("cursor is hidden after the terminal took output again; want visible")
		}

		if watching() || openScreens() != 0 {
			t.Errorf("after the late cleanup: handler installed = %v, screens with regions = %d; want false, 0", watching(), openScreens())
		}
	})
}

// A callback that does not return must not keep a signal from ending the
// program either.
func TestInterruptWithBlockingCallback(t *testing.T) {
	raised := recordRaise(t)

	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		w := NewWriter(v, v.config())

		release := make(chan struct{})

		r := w.Open(Options{OnInterrupt: func() { <-release }})
		r.Set(Text("prompt"))

		start := time.Now()

		Interrupt(syscall.SIGTERM)

		if got := time.Since(start); got != interruptGrace {
			t.Errorf("Interrupt with a blocking callback returned after %v; want %v", got, interruptGrace)
		}

		if got, want := raised(), []os.Signal{syscall.SIGTERM}; !slices.Equal(got, want) {
			t.Errorf("signals passed on = %v; want %v", got, want)
		}

		// The region is still open, so a handler is still needed.
		if !watching() {
			t.Error("no signal handler is installed while the region of the blocking callback is open")
		}

		close(release)
		synctest.Wait()

		if got, want := v.text(), "prompt"; got != want {
			t.Errorf("text after the callback returned = %q; want %q", got, want)
		}

		if v.cursorHidden() || watching() || openScreens() != 0 {
			t.Errorf("after the callback returned: cursor hidden = %v, handler installed = %v, screens with regions = %d; want false, false, 0",
				v.cursorHidden(), watching(), openScreens())
		}
	})
}

// The signal that the screen passes on while a callback still runs must
// reach the program: no handler of the screen may be installed to take it.
// Only afterwards does the open region get a handler again.
func TestPassedSignalFindsNoHandler(t *testing.T) {
	for _, forced := range []bool{false, true} {
		t.Run(fmt.Sprintf("forced %t", forced), func(t *testing.T) {
			var handlerAtRaise []bool

			old := raise
			raise = func(os.Signal) { handlerAtRaise = append(handlerAtRaise, watching()) }

			t.Cleanup(func() { raise = old })

			synctest.Test(t, func(t *testing.T) {
				v := newVT(40, 10)
				w := NewWriter(v, v.config())

				release := make(chan struct{})

				r := w.Open(Options{OnInterrupt: func() { <-release }})
				r.Set(Text("prompt"))

				if forced {
					Interrupt(syscall.SIGTERM)
				} else {
					deliver(t, syscall.SIGTERM)
				}

				if len(handlerAtRaise) != 1 || handlerAtRaise[0] {
					t.Errorf("handler installed when the signal was passed on: %v; want one signal and no handler", handlerAtRaise)
				}

				if !watching() {
					t.Error("no signal handler is installed for the region that is still open")
				}

				close(release)
				synctest.Wait()
			})
		})
	}
}

// isDone reports whether the channel of r.Done is closed.
func isDone(r *Region) bool {
	select {
	case <-r.Done():
		return true
	default:
		return false
	}
}

// The owner of a region learns from Done that the region is closed, whoever
// closed it.
func TestRegionDone(t *testing.T) {
	recordRaise(t)

	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		w := NewWriter(v, v.config())

		finished, erased, interrupted, panicked := w.Open(Options{}), w.Open(Options{}), w.Open(Options{}), w.Open(Options{})

		// A ticker that drives a region ends with it.
		ticks := make(chan int)

		go func() {
			n := 0

			for {
				select {
				case <-interrupted.Done():
					ticks <- n

					return

				case <-time.After(time.Second):
					n++
				}
			}
		}()

		for _, r := range []*Region{finished, erased, interrupted, panicked} {
			if isDone(r) {
				t.Fatal("Done is closed for an open region")
			}
		}

		finished.Finish(Text("done"))
		erased.Erase()

		if !isDone(finished) || !isDone(erased) {
			t.Errorf("Done after Finish and Erase: closed = %v, %v; want true, true", isDone(finished), isDone(erased))
		}

		synctest.Sleep(3 * time.Second)
		Interrupt(os.Interrupt)

		if got := <-ticks; got != 3 {
			t.Errorf("ticks before the region was closed by a signal = %d; want 3", got)
		}

		if !isDone(panicked) {
			t.Error("Done is open for a region that a signal closed")
		}

		// A view that panics closes all live regions.
		a, b := w.Open(Options{}), w.Open(Options{})

		func() {
			defer func() { _ = recover() }()

			a.SetFunc(func(Size) Content { panic("view failed") })
		}()

		if !isDone(a) || !isDone(b) {
			t.Errorf("Done after a view panicked: closed = %v, %v; want true, true", isDone(a), isDone(b))
		}

		// Static regions have a Done too, and the zero Region is closed.
		static := NewWriter(&safeBuffer{}, Config{}).Open(Options{})
		if isDone(static) {
			t.Error("Done is closed for an open static region")
		}

		static.Erase()

		if !isDone(static) || !isDone(&Region{}) {
			t.Errorf("Done of a closed static region and of the zero Region: closed = %v, %v; want true, true", isDone(static), isDone(&Region{}))
		}
	})
}

// A callback may close other regions. A region that is closed when its turn
// comes is not asked any more.
func TestOnInterruptClosesOtherRegion(t *testing.T) {
	raised := recordRaise(t)

	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		w := NewWriter(v, v.config())

		var second *Region

		first := w.Open(Options{OnInterrupt: func() { second.Finish(Text("closed by the first")) }})
		first.Set(Text("first"))

		second = w.Open(Options{OnInterrupt: func() { t.Error("OnInterrupt ran for a region that an earlier callback closed") }})
		second.Set(Text("second"))

		deliver(t, os.Interrupt)

		if got, want := v.text(), "closed by the first\nfirst"; got != want {
			t.Errorf("text after the signal = %q; want %q", got, want)
		}

		if got := len(raised()); got != 1 {
			t.Errorf("signals passed on = %d; want 1", got)
		}
	})
}

// The owner of a region learns when the signal was passed on.
func TestInterrupting(t *testing.T) {
	var (
		handled      <-chan struct{}
		closedAtCall bool
		closedRaised bool
	)

	isClosed := func(ch <-chan struct{}) bool {
		select {
		case <-ch:
			return true
		default:
			return false
		}
	}

	old := raise
	raise = func(os.Signal) { closedRaised = isClosed(handled) }

	t.Cleanup(func() { raise = old })

	synctest.Test(t, func(t *testing.T) {
		if !isClosed(Interrupting()) {
			t.Error("Interrupting outside a callback is open; want closed")
		}

		v := newVT(40, 10)
		w := NewWriter(v, v.config())

		var r *Region

		r = w.Open(Options{OnInterrupt: func() {
			handled = Interrupting()
			closedAtCall = isClosed(handled)

			r.Finish(Text("interrupted"))
		}})
		r.Set(Text("prompt"))

		deliver(t, syscall.SIGTERM)

		if closedAtCall || closedRaised {
			t.Errorf("Interrupting closed in the callback %t, when the signal was passed on %t; want neither", closedAtCall, closedRaised)
		}

		if !isClosed(handled) {
			t.Error("Interrupting still open after the signal was handled")
		}
	})
}
