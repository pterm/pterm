package screen

import (
	"fmt"
	"testing"
	"testing/synctest"
	"time"
)

// Restore leaves every terminal as a program should leave it, and raises
// nothing.
func TestRestore(t *testing.T) {
	raised := recordRaise(t)

	synctest.Test(t, func(t *testing.T) {
		a, b, c := newVT(40, 10), newVT(40, 10), newVT(40, 10)

		// One terminal with a style left open and a line held back.
		w := NewWriter(a, withLayout(a.config()))

		fmt.Fprint(w, "\x1b[41mred\n")

		called := false
		spinner := w.Open(Options{OnInterrupt: func() { called = true }})
		spinner.Set(Text("spin"))
		fmt.Fprint(w, "held")

		// One with a region under a decorator.
		w2 := NewWriter(b, withLayout(b.config()))

		pop := w2.Push(Decorator{Prefix: "| "})
		bar := w2.Open(Options{})
		bar.Set(Text("bar"))
		fmt.Fprint(w2, "partial")

		// One with a decorator only, under which a line waits as well.
		w3 := NewWriter(c, withLayout(c.config()))

		fmt.Fprint(w3, "\x1b[4mstart ")

		pop3 := w3.Push(Decorator{Prefix: "> "})
		fmt.Fprint(w3, "waiting")

		Restore()

		// The line that was held back ends before the last content of the
		// region, as it does when the region is finished.
		if got, want := a.styled(t), "‹bg=red›red‹›\n‹bg=red›held‹›\nspin"; got != want {
			t.Errorf("first terminal after Restore = %q; want %q", got, want)
		}

		if got, want := b.text(), "| partial\n| bar"; got != want {
			t.Errorf("second terminal after Restore = %q; want %q", got, want)
		}

		if got, want := c.styled(t), "‹underline›start ‹›\n> ‹underline›waiting‹›"; got != want {
			t.Errorf("third terminal after Restore = %q; want %q", got, want)
		}

		if a.cursorHidden() || b.cursorHidden() {
			t.Errorf("cursors hidden after Restore = %v, %v; want false, false", a.cursorHidden(), b.cursorHidden())
		}

		if !isDone(spinner) || !isDone(bar) {
			t.Errorf("regions closed by Restore = %v, %v; want true, true", isDone(spinner), isDone(bar))
		}

		if called {
			t.Error("Restore called OnInterrupt")
		}

		if got := raised(); len(got) != 0 {
			t.Errorf("signals sent by Restore = %v; want none", got)
		}

		if watching() {
			t.Error("a signal handler is installed after Restore")
		}

		// The style that was open is closed for whatever comes next.
		fmt.Fprint(w, "plain\n")
		fmt.Fprint(w3, " plain\n")

		if got, want := a.styled(t), "‹bg=red›red‹›\n‹bg=red›held‹›\nspin\nplain"; got != want {
			t.Errorf("first terminal after a write behind Restore = %q; want %q", got, want)
		}

		pop()
		pop3()

		// The line that Restore left unfinished goes on.
		if got, want := c.styled(t), "‹underline›start ‹›\n> ‹underline›waiting‹› plain"; got != want {
			t.Errorf("third terminal after a write behind Restore = %q; want %q", got, want)
		}

		if got := openScreens(); got != 0 {
			t.Errorf("screens with regions or decorators = %d; want 0", got)
		}

		// Without anything open there is nothing to do.
		before := a.writeCount()

		Restore()

		if got := a.writeCount(); got != before {
			t.Errorf("writes by a second Restore = %d; want 0", got-before)
		}
	})
}

// A terminal that takes no output does not keep Restore from returning.
func TestRestoreWithStalledTerminal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		gate := make(chan struct{})
		close(gate)

		dest := &stalled{vt: v, gate: gate}
		w := NewWriter(dest, v.config())

		r := w.Open(Options{})
		r.Set(Text("spin"))

		dest.gate = make(chan struct{})

		go fmt.Fprintln(w, "log")

		synctest.Wait()

		start := time.Now()

		Restore()

		if got := time.Since(start); got != interruptGrace {
			t.Errorf("Restore with a stalled terminal returned after %v; want %v", got, interruptGrace)
		}

		close(dest.gate)
		synctest.Wait()

		if got, want := v.text(), "log\nspin"; got != want {
			t.Errorf("text after the terminal took output again = %q; want %q", got, want)
		}

		if v.cursorHidden() {
			t.Error("cursor is hidden after the terminal took output again; want visible")
		}
	})
}

// Exit restores the terminals before it ends the process.
func TestExit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		w := NewWriter(v, v.config())

		r := w.Open(Options{})
		r.Set(Text("spin"))

		var (
			codes  []int
			hidden bool
		)

		old := exit
		exit = func(code int) {
			codes = append(codes, code)
			hidden = v.cursorHidden()
		}

		defer func() { exit = old }()

		Exit(3)

		if len(codes) != 1 || codes[0] != 3 {
			t.Errorf("exits after Exit(3) = %v; want [3]", codes)
		}

		if hidden {
			t.Error("cursor was hidden when the process ended; want visible")
		}

		if got, want := v.text(), "spin"; got != want {
			t.Errorf("text when the process ended = %q; want %q", got, want)
		}
	})
}
