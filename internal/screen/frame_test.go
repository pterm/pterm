package screen

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
)

// held is a terminal whose writes wait for the gates that the test set up
// for them: the first write for the first gate, and so on. A nil gate and a
// write without a gate do not wait.
type held struct {
	*vt

	mu    sync.Mutex
	gates []chan struct{}
}

func (h *held) Write(p []byte) (int, error) {
	h.mu.Lock()

	var gate chan struct{}
	if len(h.gates) > 0 {
		gate, h.gates = h.gates[0], h.gates[1:]
	}

	h.mu.Unlock()

	if gate != nil {
		<-gate
	}

	return h.vt.Write(p)
}

// hold sets the gates for the next writes.
func (h *held) hold(gates ...chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.gates = gates
}

// When the last region is closed, no goroutine of the screen is left. That
// includes the goroutine of a frame timer that has fired and is waiting for
// its turn: Finish returns after it.
func TestFinishWaitsForFrameTimer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 8)
		dest := &held{vt: v}
		w := NewWriter(dest, v.config())

		r := w.Open(Options{})
		r.Set(Text("one"))

		// The second update waits for its frame, so the timer is set.
		r.Set(Text("two"))

		first, last := make(chan struct{}), make(chan struct{})
		dest.hold(first, nil, last)

		var wg sync.WaitGroup

		// The frame of this line keeps the screen locked until the terminal
		// takes it.
		wg.Go(func() { fmt.Fprintln(w, "log") })
		synctest.Wait()

		// Next in line for the screen: Finish, then a write that the
		// terminal holds up as well, and then the timer.
		finished := make(chan struct{})

		wg.Go(func() {
			r.Finish(Text("done"))
			close(finished)
		})
		synctest.Wait()

		wg.Go(func() { fmt.Fprintln(w, "last") })
		synctest.Wait()

		synctest.Sleep(DefaultFrameInterval)

		close(first)
		synctest.Wait()

		select {
		case <-finished:
			t.Error("Finish returned while the goroutine of the frame timer was still waiting for the screen")
		default:
		}

		close(last)
		wg.Wait()

		if got, want := v.text(), "log\ndone\nlast"; got != want {
			t.Errorf("text = %q; want %q", got, want)
		}
	})
}

// A timer that the screen has dropped may still fire. It must not take the
// place of the timer that is set now.
func TestTickOfDroppedTimer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 8)
		w := NewWriter(v, v.config())

		r := w.Open(Options{})
		defer r.Erase()

		r.Set(Text("one"))
		r.Set(Text("two"))

		s := w.screen()

		timer := func() *frameTimer {
			s.lock()
			defer s.unlock()

			return s.timer
		}

		current := timer()
		if current == nil {
			t.Fatal("no timer is set for an update that waits for its frame")
		}

		s.tick(&frameTimer{})

		if got := timer(); got != current {
			t.Errorf("timer after the tick of a dropped one = %p; want the timer that was set, %p", got, current)
		}

		if got, want := v.text(), "one"; got != want {
			t.Errorf("text after the tick of a dropped timer = %q; want %q", got, want)
		}
	})
}

// A resize that is reported after the last region closed belongs to nobody.
// The regions that open next do not wait for it to settle.
func TestResizeAfterLastRegion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 8)
		w := NewWriter(v, v.config())

		r := w.Open(Options{})
		r.Erase()

		w.screen().resized()

		r = w.Open(Options{})
		defer r.Erase()

		r.Set(Text("at once"))

		if got, want := v.text(), "at once"; got != want {
			t.Errorf("text right after Set = %q; want %q", got, want)
		}
	})
}

// Normal output does not wait for a resize to settle, although the content
// of the regions does: of the two frames that are due, the earlier one sets
// the timer.
func TestOutputDuringResize(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 8)
		w := NewWriter(v, v.config())

		r := w.Open(Options{})
		defer r.Erase()

		r.SetFunc(func(size Size) Content { return Text(strings.Repeat("=", size.Cols/2)) })
		synctest.Sleep(2 * DefaultFrameInterval)

		v.resize(20, 8)
		synctest.Wait()

		fmt.Fprintln(w, "one")
		fmt.Fprintln(w, "two")

		if got, want := v.text(), "one\n"+strings.Repeat("=", 15); got != want {
			t.Errorf("text right after two lines during a resize = %q; want %q", got, want)
		}

		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "one\ntwo\n"+strings.Repeat("=", 15); got != want {
			t.Errorf("text one frame interval later = %q; want %q", got, want)
		}

		synctest.Sleep(resizeSettle)

		if got, want := v.text(), "one\ntwo\n"+strings.Repeat("=", 10); got != want {
			t.Errorf("text after the resize settled = %q; want %q", got, want)
		}
	})
}
