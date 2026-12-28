package term

import (
	"bytes"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// fakeSize is a terminal size that tests change by hand.
type fakeSize struct {
	mu   sync.Mutex
	size Size
}

func (f *fakeSize) get() Size {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.size
}

func (f *fakeSize) set(s Size) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.size = s
}

// received returns the size waiting in c, if any.
func received(c <-chan Size) (Size, bool) {
	select {
	case s := <-c:
		return s, true
	default:
		return Size{}, false
	}
}

func TestPollSize(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const interval = time.Second

		size := &fakeSize{size: Size{80, 24}}

		w := pollSize(size.get, interval)
		defer w.Stop()

		// step lets one poll happen and waits until the watcher is idle again.
		step := func(s Size) {
			size.set(s)
			synctest.Sleep(interval)
		}

		step(Size{80, 24})

		if s, ok := received(w.C); ok {
			t.Errorf("C after a poll without change = %+v; want nothing", s)
		}

		step(Size{100, 30})

		if s, ok := received(w.C); !ok || s != (Size{100, 30}) {
			t.Errorf("C after resize to 100x30 = %+v, %v; want %+v, true", s, ok, Size{100, 30})
		}

		step(Size{120, 40})
		step(Size{90, 20})

		if s, ok := received(w.C); !ok || s != (Size{90, 20}) {
			t.Errorf("C after two resizes = %+v, %v; want the latest, %+v", s, ok, Size{90, 20})
		}

		if s, ok := received(w.C); ok {
			t.Errorf("C after the latest size was received = %+v; want nothing", s)
		}

		step(Size{100, 20})
		step(Size{90, 20})

		if s, ok := received(w.C); !ok || s != (Size{90, 20}) {
			t.Errorf("C after a resize and back = %+v, %v; want %+v, true", s, ok, Size{90, 20})
		}
	})
}

func TestWatcherStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		wake := make(chan struct{})
		released := false

		w := newWatcher(wake, func() { released = true }, func() Size { return Size{80, 24} })

		var wg sync.WaitGroup
		for range 3 {
			wg.Go(w.Stop)
		}

		wg.Wait()
		w.Stop()

		if !released {
			t.Errorf("release after Stop was not called")
		}

		if s, ok := received(w.C); ok {
			t.Errorf("C after Stop = %+v; want nothing", s)
		}
	})
}

func TestWatchSizeNonTerminal(t *testing.T) {
	w := WatchSize(&bytes.Buffer{}, mapEnv(nil))
	w.Stop()
	w.Stop()

	if s, ok := received(w.C); ok {
		t.Errorf("WatchSize(buffer).C = %+v; want nothing", s)
	}
}
