package screen

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
)

// A view that is replaced while it runs has nothing to say any more: what it
// returns must not take the place of the content that replaced it.
func TestViewReplacedWhileItRuns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 8)
		w := NewWriter(v, v.config())

		r := w.Open(Options{})
		defer r.Erase()

		r.SetFunc(func(Size) Content {
			r.Set(Text("set by the view"))

			return Text("returned by the view")
		})
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "set by the view"; got != want {
			t.Errorf("text after a view replaced itself with content = %q; want %q", got, want)
		}

		r.SetFunc(func(Size) Content {
			r.SetFunc(func(Size) Content { return Text("second view") })

			return Text("stale")
		})

		// The first view runs in the next frame, the second in the one after.
		synctest.Sleep(3 * DefaultFrameInterval)

		if got, want := v.text(), "second view"; got != want {
			t.Errorf("text after a view replaced itself with a view = %q; want %q", got, want)
		}

		for _, p := range v.writes {
			if bytes.Contains(p, []byte("stale")) || bytes.Contains(p, []byte("returned")) {
				t.Errorf("a frame showed what a replaced view returned: %q", p)
			}
		}
	})
}

// A view may close its own region, also when that is the last one.
func TestViewClosesItsRegion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 8)
		w := NewWriter(v, v.config())

		r := w.Open(Options{})
		r.SetFunc(func(Size) Content {
			r.Finish(Text("done"))

			return Text("too late")
		})
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "done"; got != want {
			t.Errorf("text after a view finished its region = %q; want %q", got, want)
		}

		if v.cursorHidden() || openScreens() != 0 {
			t.Errorf("after a view finished its region: cursor hidden = %v, screens with regions = %d; want false, 0",
				v.cursorHidden(), openScreens())
		}
	})
}

// Views never run at the same time: an update that arrives while a view
// runs waits for the next frame.
func TestViewsRunOneAtATime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 8)
		w := NewWriter(v, v.config())

		var (
			running atomic.Bool
			overlap atomic.Bool
			calls   atomic.Int32
		)

		entered, release := make(chan struct{}), make(chan struct{})

		a := w.Open(Options{})
		defer a.Erase()

		b := w.Open(Options{})
		defer b.Erase()

		view := func(Size) Content {
			if !running.CompareAndSwap(false, true) {
				overlap.Store(true)

				return Text("overlap")
			}

			defer running.Store(false)

			if calls.Add(1) == 1 {
				close(entered)
				<-release
			}

			return Text("view")
		}

		// The first call of the view stays inside until it is released.
		go a.SetFunc(view)

		<-entered

		// Both of these ask for a frame while the view is running.
		b.Set(Text("other region"))
		a.Refresh()

		close(release)
		synctest.Sleep(DefaultFrameInterval)

		if overlap.Load() {
			t.Error("the view was called while it was running")
		}

		if got, want := v.text(), "view\nother region"; got != want {
			t.Errorf("text after updates during a running view = %q; want %q", got, want)
		}

		if got := calls.Load(); got != 2 {
			t.Errorf("calls of the view for SetFunc and one Refresh = %d; want 2", got)
		}
	})
}

// Without a size watcher a frame is what notices a new width. The views run
// again for it, without anybody asking.
func TestViewSeesWidthFoundByFrame(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(20, 8)
		cfg := v.config()
		cfg.WatchSize = nil
		w := NewWriter(v, cfg)

		var (
			mu     sync.Mutex
			widths []int
		)

		r := w.Open(Options{})
		defer r.Erase()

		r.SetFunc(func(size Size) Content {
			mu.Lock()
			defer mu.Unlock()

			widths = append(widths, size.Cols)

			// The terminal changes its width while the first call runs.
			if len(widths) == 1 {
				v.resize(10, 8)
			}

			return Text(strings.Repeat("=", size.Cols))
		})
		synctest.Sleep(DefaultFrameInterval)

		mu.Lock()
		defer mu.Unlock()

		if want := []int{20, 10}; !slices.Equal(widths, want) {
			t.Errorf("widths seen by the view = %v; want %v", widths, want)
		}
	})
}

// Refresh is for regions with a view. On any other region it does nothing,
// and in particular takes no frame away from an update that follows.
func TestRefreshWithoutView(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 8)
		live := NewWriter(v, v.config())

		cfg := v.config()
		cfg.Live = false
		static := NewWriter(alias{v}, cfg)

		r := live.Open(Options{})
		defer r.Erase()

		r.Set(Text("one"))
		synctest.Sleep(DefaultFrameInterval)

		r.Refresh()
		r.Set(Text("two"))

		if got, want := v.text(), "two"; got != want {
			t.Errorf("text right after Refresh without a view and Set = %q; want %q", got, want)
		}

		// A static region has a view only for its announcement.
		quiet := static.Open(Options{})
		defer quiet.Erase()

		quiet.SetFunc(func(Size) Content { return Text("never shown") })
		synctest.Sleep(DefaultFrameInterval)

		quiet.Refresh()
		r.Set(Text("three"))

		if got, want := v.text(), "three"; got != want {
			t.Errorf("text right after Refresh of a static region and Set = %q; want %q", got, want)
		}
	})
}

// The view of a static region runs once, for the announcement. If it closes
// the region, nothing is announced.
func TestStaticViewClosesItsRegion(t *testing.T) {
	var out safeBuffer

	w := NewWriter(&out, Config{})

	r := w.Open(Options{Announce: true})
	r.SetFunc(func(Size) Content {
		r.Finish(Text("final"))

		return Text("announcement")
	})

	if got, want := out.String(), "final\n"; got != want {
		t.Errorf("output of a static region whose view finished it = %q; want %q", got, want)
	}

	fmt.Fprintln(w, "after")

	if got, want := out.String(), "final\nafter\n"; got != want {
		t.Errorf("output after that = %q; want %q", got, want)
	}
}
