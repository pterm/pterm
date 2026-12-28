package screen

import (
	"fmt"
	"os"
	"testing"
	"testing/synctest"
)

// echo stands in for the echo of a terminal: it counts how often the screen
// turned it off and on again.
type echo struct {
	off, on int
}

// disable is the Config.DisableEcho of the terminal.
func (e *echo) disable() func() {
	e.off++

	return func() { e.on++ }
}

func (e *echo) want(t *testing.T, when string, off, on int) {
	t.Helper()

	if e.off != off || e.on != on {
		t.Errorf("echo %s: turned off %d times and on %d times; want %d and %d", when, e.off, e.on, off, on)
	}
}

// The echo of the terminal is off for as long as live regions are open: an
// echoed Enter would move the cursor away from where the frames expect it.
func TestEcho(t *testing.T) {
	recordRaise(t)

	synctest.Test(t, func(t *testing.T) {
		var e echo

		v := newVT(40, 10)
		cfg := v.config()
		cfg.DisableEcho = e.disable
		w := NewWriter(v, cfg)

		fmt.Fprintln(w, "plain output")
		e.want(t, "after a write", 0, 0)

		pop := w.Push(Decorator{Prefix: "| "})

		e.want(t, "under a decorator", 0, 0)

		a := w.Open(Options{})

		e.want(t, "with the first region open", 1, 0)

		b := w.Open(Options{})

		a.Set(Text("one"))
		a.Erase()
		e.want(t, "with one of two regions closed", 1, 0)

		b.Finish(Text("done"))
		e.want(t, "after the last region closed", 1, 1)

		pop()

		// Every live phase turns it off anew, and whatever ends the phase
		// turns it on again.
		w.Open(Options{})
		e.want(t, "in the second live phase", 2, 1)

		Interrupt(os.Interrupt)
		e.want(t, "after a signal", 2, 2)

		w.Open(Options{})
		Restore()
		e.want(t, "after Restore", 3, 3)

		func() {
			defer func() { _ = recover() }()

			w.Open(Options{}).SetFunc(func(Size) Content { panic("view failed") })
		}()

		e.want(t, "after a view panicked", 4, 4)

		// A seam that has nothing to restore may return nil.
		cfg.DisableEcho = func() func() { return nil }
		w = NewWriter(newVT(40, 10), cfg)
		w.Open(Options{}).Erase()

		// Static regions leave the echo alone.
		cfg = Config{DisableEcho: e.disable}
		static := NewWriter(&safeBuffer{}, cfg)
		static.Open(Options{}).Finish(Text("static"))
		e.want(t, "after a static region", 4, 4)
	})
}

// When a signal cannot wait for a terminal that takes no output, the echo
// still comes back: it needs no write to the terminal.
func TestEchoWithStalledTerminal(t *testing.T) {
	recordRaise(t)

	synctest.Test(t, func(t *testing.T) {
		var e echo

		v := newVT(40, 10)
		gate := make(chan struct{})
		close(gate)

		dest := &stalled{vt: v, gate: gate}
		cfg := v.config()
		cfg.DisableEcho = e.disable
		w := NewWriter(dest, cfg)

		r := w.Open(Options{})
		r.Set(Text("spin"))

		dest.gate = make(chan struct{})

		go fmt.Fprintln(w, "log")

		synctest.Wait()

		Interrupt(os.Interrupt)
		e.want(t, "after a signal that did not get to the terminal", 1, 1)

		close(dest.gate)
		synctest.Wait()

		e.want(t, "after the terminal took output again", 1, 1)
	})
}
