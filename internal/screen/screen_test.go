package screen

import (
	"bytes"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
)

func TestRegionUpdates(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		w := NewWriter(v, v.config())

		fmt.Fprintln(w, "before")

		r := w.Open(Options{})

		if !v.cursorHidden() {
			t.Error("cursor is visible after Open; want hidden")
		}

		r.Set(Text("loading 1"))

		if got, want := v.text(), "before\nloading 1"; got != want {
			t.Errorf("text after first Set = %q; want %q", got, want)
		}

		// The second update falls into the same frame slot and waits.
		r.Set(Text("loading 2"))

		if got, want := v.text(), "before\nloading 1"; got != want {
			t.Errorf("text right after second Set = %q; want %q", got, want)
		}

		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "before\nloading 2"; got != want {
			t.Errorf("text one interval after second Set = %q; want %q", got, want)
		}

		r.Set(Text("line a\nline b\nline c"))
		synctest.Sleep(DefaultFrameInterval)
		r.Set(Text("short"))
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "before\nshort"; got != want {
			t.Errorf("text after shrinking the region = %q; want %q", got, want)
		}

		r.Finish(Text("done"))

		if got, want := v.text(), "before\ndone"; got != want {
			t.Errorf("text after Finish = %q; want %q", got, want)
		}

		if v.cursorHidden() {
			t.Error("cursor is hidden after Finish; want visible")
		}

		if x, y := v.cursor(); x != 0 || y != 2 {
			t.Errorf("cursor after Finish = (%d,%d); want (0,2)", x, y)
		}

		fmt.Fprintln(w, "after")

		if got, want := v.text(), "before\ndone\nafter"; got != want {
			t.Errorf("text after a later write = %q; want %q", got, want)
		}

		if got := openScreens(); got != 0 {
			t.Errorf("screens with regions or decorators after Finish = %d; want 0", got)
		}
	})
}

func TestFrames(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		w := NewWriter(v, v.config())

		r := w.Open(Options{})
		opened := v.writeCount()

		for i := range 100 {
			r.Set(Text(fmt.Sprintf("step %d", i)))
		}

		if got := v.writeCount() - opened; got != 1 {
			t.Errorf("writes during a burst of 100 updates = %d; want 1", got)
		}

		synctest.Sleep(DefaultFrameInterval)

		if got := v.writeCount() - opened; got != 2 {
			t.Errorf("writes one interval after the burst = %d; want 2", got)
		}

		if got, want := v.text(), "step 99"; got != want {
			t.Errorf("text after the burst = %q; want %q", got, want)
		}

		synctest.Sleep(10 * DefaultFrameInterval)
		r.Set(Text("step 99"))
		synctest.Sleep(DefaultFrameInterval)

		if got := v.writeCount() - opened; got != 2 {
			t.Errorf("writes after an unchanged update = %d; want 2", got)
		}

		// Closing does not wait for the frame slot.
		r.Set(Text("step 100"))
		r.Finish(Text("finished"))

		if got, want := v.text(), "finished"; got != want {
			t.Errorf("text right after Finish = %q; want %q", got, want)
		}

		for i, p := range v.writes {
			if !bytes.HasPrefix(p, []byte(seqSyncBegin)) || !bytes.HasSuffix(p, []byte(seqSyncEnd)) {
				t.Errorf("write %d = %q; want it wrapped in synchronized output", i, p)
			}
		}
	})
}

func TestFrameInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		cfg := v.config()
		cfg.FrameInterval = DefaultFrameInterval * 6
		w := NewWriter(v, cfg)

		r := w.Open(Options{})
		r.Set(Text("one"))
		r.Set(Text("two"))
		synctest.Sleep(DefaultFrameInterval * 5)

		if got, want := v.text(), "one"; got != want {
			t.Errorf("text before the interval passed = %q; want %q", got, want)
		}

		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "two"; got != want {
			t.Errorf("text after the interval passed = %q; want %q", got, want)
		}

		r.Erase()
	})
}

func TestStackedRegions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		w := NewWriter(v, v.config())

		a := w.Open(Options{})
		b := w.Open(Options{})
		c := w.Open(Options{})

		// Content arrives out of order; the regions keep their creation order.
		c.Set(Text("c1\nc2"))
		a.Set(Text("a1"))
		b.Set(Text("b1\nb2\nb3"))
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "a1\nb1\nb2\nb3\nc1\nc2"; got != want {
			t.Errorf("text of three stacked regions = %q; want %q", got, want)
		}

		fmt.Fprintln(w, "log 1")

		if got, want := v.text(), "log 1\na1\nb1\nb2\nb3\nc1\nc2"; got != want {
			t.Errorf("text after a write above the regions = %q; want %q", got, want)
		}

		b.Set(Text("b only"))
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "log 1\na1\nb only\nc1\nc2"; got != want {
			t.Errorf("text after the middle region shrank = %q; want %q", got, want)
		}

		a.Set(Text(""))
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "log 1\nb only\nc1\nc2"; got != want {
			t.Errorf("text after the top region emptied = %q; want %q", got, want)
		}

		a.Erase()
		b.Erase()
		c.Erase()

		if got, want := v.text(), "log 1"; got != want {
			t.Errorf("text after erasing all regions = %q; want %q", got, want)
		}
	})
}

func TestCloseOrder(t *testing.T) {
	names := []string{"a", "b", "c"}

	var orders [][]int

	for i := range 3 {
		for j := range 3 {
			for k := range 3 {
				if i != j && j != k && i != k {
					orders = append(orders, []int{i, j, k})
				}
			}
		}
	}

	for _, order := range orders {
		for erased := -1; erased < 3; erased++ {
			name := fmt.Sprintf("order=%v/erased=%d", order, erased)
			t.Run(name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					v := newVT(40, 10)
					w := NewWriter(v, v.config())

					regions := make([]*Region, 3)
					for i := range regions {
						regions[i] = w.Open(Options{})
						regions[i].Set(Text("live " + names[i]))
					}

					synctest.Sleep(DefaultFrameInterval)

					var done []string

					for step, i := range order {
						if i == erased {
							regions[i].Erase()
						} else {
							regions[i].Finish(Text("done " + names[i]))
							done = append(done, "done "+names[i])
						}

						want := slices.Clone(done)

						for j := range regions {
							if !slices.Contains(order[:step+1], j) {
								want = append(want, "live "+names[j])
							}
						}

						if got, want := v.text(), strings.Join(want, "\n"); got != want {
							t.Errorf("text after closing %v = %q; want %q", order[:step+1], got, want)
						}
					}

					if v.cursorHidden() {
						t.Error("cursor is hidden after the last region closed; want visible")
					}

					// Closing again changes nothing.
					before := v.writeCount()

					for _, r := range regions {
						r.Finish(Text("again"))
						r.Erase()
						r.Set(Text("again"))
					}

					if got := v.writeCount(); got != before {
						t.Errorf("writes caused by closed regions = %d; want 0", got-before)
					}

					if got := openScreens(); got != 0 {
						t.Errorf("screens with regions or decorators = %d; want 0", got)
					}
				})
			})
		}
	}
}

func TestWrappedLines(t *testing.T) {
	long := "The quick brown fox jumps over the lazy dog and keeps running until the line is over."

	for _, cols := range []int{5, 8, 13, 21, 40, 85, 86} {
		t.Run(fmt.Sprintf("cols=%d", cols), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				v := newVT(cols, 60)
				w := NewWriter(v, v.config())

				fmt.Fprintln(w, "head")

				r := w.Open(Options{})
				other := w.Open(Options{})
				other.Set(Text("tail"))

				// Every length from one row to several, including lines that
				// end exactly in the last column.
				for n := len(long); n >= 0; n -= 3 {
					r.Set(Text(long[:n] + "\nsecond line"))
					synctest.Sleep(DefaultFrameInterval)

					want := strings.Join(wrapRows(cols, "head", long[:n], "second line", "tail"), "\n")
					if got := v.text(); got != want {
						t.Errorf("text with a line of %d cells = %q; want %q", n, got, want)

						break
					}
				}

				r.Set(Text(long))
				synctest.Sleep(DefaultFrameInterval)
				fmt.Fprintln(w, long[:min(cols, len(long))])
				fmt.Fprintln(w, long)
				synctest.Sleep(DefaultFrameInterval)

				want := strings.Join(wrapRows(cols, "head", long[:min(cols, len(long))], long, long, "tail"), "\n")
				if got := v.text(); got != want {
					t.Errorf("text after long writes above the region = %q; want %q", got, want)
				}

				r.Finish(Text(long))
				other.Erase()

				want = strings.Join(wrapRows(cols, "head", long[:min(cols, len(long))], long, long), "\n")
				if got := v.text(); got != want {
					t.Errorf("text after Finish = %q; want %q", got, want)
				}
			})
		})
	}
}

func TestResize(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(20, 12)
		w := NewWriter(v, v.config())

		var (
			mu     sync.Mutex
			widths []int
		)

		seen := func() []int {
			mu.Lock()
			defer mu.Unlock()

			return slices.Clone(widths)
		}

		fmt.Fprintln(w, "sb one")
		fmt.Fprintln(w, "sb two")

		r := w.Open(Options{})
		r.SetFunc(func(size Size) Content {
			mu.Lock()
			defer mu.Unlock()

			widths = append(widths, size.Cols)

			return Text(strings.Repeat("=", size.Cols-2) + "\nrow two")
		})

		if got, want := v.text(), "sb one\nsb two\n==================\nrow two"; got != want {
			t.Errorf("text at 20 columns = %q; want %q", got, want)
		}

		// The next frame is due by now, so only the resize holds it back.
		synctest.Sleep(2 * DefaultFrameInterval)

		v.resize(10, 12)
		synctest.Wait()

		// The size has to settle before the region is drawn again.
		if got, want := seen(), []int{20}; !slices.Equal(got, want) {
			t.Errorf("widths seen by the view right after the resize = %v; want %v", got, want)
		}

		synctest.Sleep(resizeSettle)

		if got, want := seen(), []int{20, 10}; !slices.Equal(got, want) {
			t.Errorf("widths seen by the view after the resize settled = %v; want %v", got, want)
		}

		// The emulator cuts rows to the new width and does not rewrap them.
		// The screen cannot know that, so the old frame stays and the region
		// starts over below it, with the scrollback untouched.
		if got, want := v.text(), "sb one\nsb two\n==========\nrow two\n========\nrow two"; got != want {
			t.Errorf("text after the resize = %q; want %q", got, want)
		}

		fmt.Fprintln(w, "sb three")
		r.Finish(Text("finished"))

		if got, want := v.text(), "sb one\nsb two\n==========\nrow two\nsb three\nfinished"; got != want {
			t.Errorf("text after Finish = %q; want %q", got, want)
		}

		// A new height alone keeps the frame in place.
		r = w.Open(Options{})
		r.Set(Text("steady"))
		v.resize(10, 8)
		synctest.Sleep(resizeSettle)
		r.Set(Text("steady 2"))
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "sb one\nsb two\n==========\nrow two\nsb three\nfinished\nsteady 2"; got != want {
			t.Errorf("text after a change of the height = %q; want %q", got, want)
		}

		r.Erase()
	})
}

func TestResizeWithoutWatcher(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(20, 12)
		cfg := v.config()
		cfg.WatchSize = nil
		w := NewWriter(v, cfg)

		fmt.Fprintln(w, "sb")

		r := w.Open(Options{})
		r.Set(Text("0123456789abcdef"))
		v.resize(8, 12)
		r.Set(Text("0123456789abcdefgh"))
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "sb\n01234567\n01234567\n89abcdef\ngh"; got != want {
			t.Errorf("text after the resize = %q; want %q", got, want)
		}

		r.Erase()

		if got, want := v.text(), "sb\n01234567"; got != want {
			t.Errorf("text after Erase = %q; want %q", got, want)
		}
	})
}

// A new width at which no drawn line wraps leaves the rows of the regions as
// they were, so the next frame erases them exactly.
func TestResizeWithoutRewrap(t *testing.T) {
	for _, cols := range []int{30, 12, 4} {
		t.Run(fmt.Sprintf("cols=%d", cols), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				v := newVT(20, 10)
				w := NewWriter(v, v.config())

				fmt.Fprintln(w, "head")

				r := w.Open(Options{})
				r.Set(Text("spin\nbar"))

				v.resize(cols, 10)
				synctest.Sleep(resizeSettle)

				r.Set(Text("spon\nbar"))
				synctest.Sleep(DefaultFrameInterval)

				if got, want := v.text(), "head\nspon\nbar"; got != want {
					t.Errorf("text after a resize from 20 to %d columns = %q; want %q", cols, got, want)
				}

				r.Erase()

				if got, want := v.text(), "head"; got != want {
					t.Errorf("text after Erase = %q; want %q", got, want)
				}
			})
		})
	}
}

// A line that took two rows may take one at a wider terminal, or still two:
// terminals differ in whether they join the rows again. The screen does not
// guess and starts over below what is drawn.
func TestResizeThatUnwraps(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(10, 10)
		w := NewWriter(v, v.config())

		r := w.Open(Options{})
		r.Set(Text("0123456789abcdef"))

		v.resize(20, 10)
		synctest.Sleep(resizeSettle)

		r.Set(Text("0123456789abcdefgh"))
		synctest.Sleep(DefaultFrameInterval)

		// The virtual terminal keeps the rows apart.
		if got, want := v.text(), "0123456789\nabcdef\n0123456789abcdefgh"; got != want {
			t.Errorf("text after the terminal got wider = %q; want %q", got, want)
		}

		r.Erase()

		if got, want := v.text(), "0123456789\nabcdef"; got != want {
			t.Errorf("text after Erase = %q; want %q", got, want)
		}
	})
}

// Without a watcher, a write is the first to see the new width. The views
// still have to run for it.
func TestWriteAtNewWidthRunsViews(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(20, 12)
		cfg := v.config()
		cfg.WatchSize = nil
		w := NewWriter(v, cfg)

		r := w.Open(Options{})
		r.SetFunc(func(size Size) Content { return Text(fmt.Sprintf("width %d", size.Cols)) })
		v.resize(12, 12)
		fmt.Fprintln(w, "log")
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "log\nwidth 12"; got != want {
			t.Errorf("text after a write at a new width = %q; want %q", got, want)
		}

		r.Erase()
	})
}

func TestTallContent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(20, 6)
		w := NewWriter(v, v.config())

		all := make([]string, 12)
		for i := range all {
			all[i] = fmt.Sprintf("item %d", i)
		}

		r := w.Open(Options{})
		r.Set(Text(strings.Join(all, "\n")))

		if got, want := v.text(), "item 0\nitem 1\nitem 2\nitem 3\nitem 4\n... 7 more lines"; got != want {
			t.Errorf("text of a region taller than the terminal = %q; want %q", got, want)
		}

		fmt.Fprintln(w, "above")

		if got, want := v.text(), "above\nitem 0\nitem 1\nitem 2\nitem 3\nitem 4\n... 7 more lines"; got != want {
			t.Errorf("text after a write above the clipped region = %q; want %q", got, want)
		}

		// A second region gets its row from the tall one.
		below := w.Open(Options{})
		below.Set(Text("below"))
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "above\nitem 0\nitem 1\nitem 2\nitem 3\n... 8 more lines\nbelow"; got != want {
			t.Errorf("text with a second region below = %q; want %q", got, want)
		}

		r.Set(Text(strings.Join(all[:5], "\n")))
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "above\nitem 0\nitem 1\nitem 2\nitem 3\nitem 4\nbelow"; got != want {
			t.Errorf("text after the region shrank to the limit = %q; want %q", got, want)
		}

		r.Set(Text(strings.Join(all, "\n")))
		synctest.Sleep(DefaultFrameInterval)
		r.Finish(Text(strings.Join(all, "\n")))

		if got, want := v.text(), "above\n"+strings.Join(all, "\n")+"\nbelow"; got != want {
			t.Errorf("text after Finish = %q; want %q", got, want)
		}

		below.Erase()
	})
}

func TestTallContentMarker(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(12, 4)
		cfg := v.config()
		cfg.More = func(hidden int) string { return fmt.Sprintf("(+%d)", hidden) }
		w := NewWriter(v, cfg)

		r := w.Open(Options{})

		// The second line takes two rows and just fits next to the marker.
		r.Set(Text("one\n0123456789abcdef\nthree\nfour"))

		if got, want := v.text(), "one\n0123456789ab\ncdef\n(+2)"; got != want {
			t.Errorf("text with a custom marker = %q; want %q", got, want)
		}

		r.Erase()

		if got, want := v.text(), ""; got != want {
			t.Errorf("text after Erase = %q; want %q", got, want)
		}
	})
}

func TestSharedScreen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		stdout := NewWriter(v, v.config())
		stderr := NewWriter(alias{v}, v.config())

		elsewhere := newVT(40, 10)
		other := NewWriter(elsewhere, elsewhere.config())

		r := stdout.Open(Options{})
		r.Set(Text("working"))

		fmt.Fprintln(stderr, "warning")
		fmt.Fprintln(other, "unrelated")

		if got, want := v.text(), "warning\nworking"; got != want {
			t.Errorf("text after a write through the second stream = %q; want %q", got, want)
		}

		if got, want := elsewhere.text(), "unrelated"; got != want {
			t.Errorf("text of the other terminal = %q; want %q", got, want)
		}

		// A region of the second stream joins the same stack.
		r2 := stderr.Open(Options{})
		r2.Set(Text("also working"))
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "warning\nworking\nalso working"; got != want {
			t.Errorf("text with regions of both streams = %q; want %q", got, want)
		}

		if got := openScreens(); got != 1 {
			t.Errorf("screens with regions or decorators while both streams have regions = %d; want 1", got)
		}

		r.Finish(Text("done"))
		fmt.Fprintln(stdout, "note")
		r2.Finish(Text("also done"))

		if got, want := v.text(), "warning\ndone\nnote\nalso done"; got != want {
			t.Errorf("text after both regions finished = %q; want %q", got, want)
		}

		if got := openScreens(); got != 0 {
			t.Errorf("screens with regions or decorators = %d; want 0", got)
		}
	})
}

// A write that is on its way when a region opens must reach the terminal
// before the region is drawn. Drawn after it, the write would land behind the
// region and be erased with it.
func TestRegionWaitsForRunningWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)

		second := &gated{vt: v, entered: make(chan struct{}), gate: make(chan struct{})}
		stdout := NewWriter(v, v.config())
		stderr := NewWriter(second, v.config())

		go fmt.Fprintln(stderr, "late line")

		<-second.entered

		opened := make(chan *Region, 1)

		go func() {
			r := stdout.Open(Options{})
			r.Set(Text("region"))

			opened <- r
		}()

		// Open has gone as far as it gets while the write is running.
		synctest.Wait()

		select {
		case <-opened:
			t.Error("Open returned while a write on its terminal was running")
		default:
		}

		close(second.gate)

		r := <-opened

		if got, want := v.text(), "late line\nregion"; got != want {
			t.Errorf("text after a region opened during a write = %q; want %q", got, want)
		}

		fmt.Fprintln(stderr, "next line")

		if got, want := v.text(), "late line\nnext line\nregion"; got != want {
			t.Errorf("text after a later write of the second stream = %q; want %q", got, want)
		}

		r.Erase()

		if got := openScreens(); got != 0 {
			t.Errorf("screens with regions or decorators = %d; want 0", got)
		}
	})
}

func TestPartialLines(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		w := NewWriter(v, v.config())

		// The region must not start in the middle of a line.
		fmt.Fprint(w, "Installing ")

		r := w.Open(Options{})
		r.Set(Text("spinner"))

		if got, want := v.text(), "Installing\nspinner"; got != want {
			t.Errorf("text of a region opened inside a line = %q; want %q", got, want)
		}

		// An unfinished line waits above the region for its end.
		n, err := fmt.Fprint(w, "half")
		if n != 4 || err != nil {
			t.Errorf("Write of an unfinished line = %d, %v; want 4, <nil>", n, err)
		}

		if got, want := v.text(), "Installing\nspinner"; got != want {
			t.Errorf("text while a line is unfinished = %q; want %q", got, want)
		}

		fmt.Fprint(w, " and half\nnext")

		if got, want := v.text(), "Installing\nhalf and half\nspinner"; got != want {
			t.Errorf("text after the line ended = %q; want %q", got, want)
		}

		// The held text comes out when the last region closes.
		r.Erase()

		if got, want := v.text(), "Installing\nhalf and half\nnext"; got != want {
			t.Errorf("text after Erase = %q; want %q", got, want)
		}

		// Final content does not continue an unfinished line.
		r = w.Open(Options{})
		r.Set(Text("again"))
		fmt.Fprint(w, "tail")
		r.Finish(Text("final"))

		if got, want := v.text(), "Installing\nhalf and half\nnext\ntail\nfinal"; got != want {
			t.Errorf("text after Finish with a held line = %q; want %q", got, want)
		}
	})
}

// An unfinished line cannot wait forever: past a limit it leaves as a line
// of its own, so the memory it holds stays bounded.
func TestLongUnfinishedLine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(80, 40)
		w := NewWriter(v, v.config())

		r := w.Open(Options{})
		r.Set(Text("spin"))

		// A line leaves when it is one byte over the limit.
		const dots = 2*(maxPending+1) + 100

		for range dots {
			fmt.Fprint(w, ".")
		}

		s := w.screen()

		s.lock()
		held := len(s.pending)
		s.unlock()

		if held != 100 {
			t.Errorf("bytes held back after %d bytes without a newline = %d; want 100", dots, held)
		}

		r.Erase()

		rows := strings.Split(v.text(), "\n")
		if got := strings.Count(v.text(), "."); got != dots {
			t.Errorf("dots on the terminal = %d; want %d", got, dots)
		}

		// Two full lines and the rest, each starting on a row of its own.
		if got, want := len(rows), 2*((maxPending+1+79)/80)+2; got != want {
			t.Errorf("rows on the terminal = %d; want %d", got, want)
		}
	})
}

// Standard output and standard error of a program in a terminal share its
// screen: a region of one must not start inside a line that the other left
// unfinished.
func TestWritersOfOneTerminal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		stdout := NewWriter(v, v.config())
		stderr := NewWriter(alias{v}, v.config())

		fmt.Fprint(stdout, "Installing ")

		r := stderr.Open(Options{})

		if x, y := v.cursor(); x != 0 || y != 1 {
			t.Errorf("cursor after the other writer opened a region inside a line = (%d,%d); want (0,1)", x, y)
		}

		r.Erase()

		// The line is finished now, for both of them.
		fmt.Fprint(stdout, "Compiling ")
		fmt.Fprintln(stderr, "done")

		r = stdout.Open(Options{})

		if x, y := v.cursor(); x != 0 || y != 2 {
			t.Errorf("cursor after a region opened behind a finished line = (%d,%d); want (0,2)", x, y)
		}

		r.Erase()

		if got, want := v.text(), "Installing\nCompiling done"; got != want {
			t.Errorf("text written by two writers of one terminal = %q; want %q", got, want)
		}

		// A writer of another destination stays on its own.
		elsewhere := newVT(40, 10)
		other := NewWriter(elsewhere, elsewhere.config())

		fmt.Fprint(stdout, "partial")

		r = other.Open(Options{})

		if x, y := elsewhere.cursor(); x != 0 || y != 0 {
			t.Errorf("cursor of an unrelated terminal after Open = (%d,%d); want (0,0)", x, y)
		}

		r.Erase()

		// A partial line under a region of the other writer waits with it.
		r = stderr.Open(Options{})
		r.Set(Text("spin"))
		synctest.Sleep(DefaultFrameInterval)
		r.Set(Text("spin again"))
		synctest.Sleep(DefaultFrameInterval)
		r.Erase()

		if got, want := v.text(), "Installing\nCompiling done\npartial"; got != want {
			t.Errorf("text after a region next to the unfinished line of another writer = %q; want %q", got, want)
		}
	})
}

func TestRawMode(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		v.raw = true
		w := NewWriter(v, v.config())

		r := w.Open(Options{})
		r.Set(Text("one\ntwo"))
		fmt.Fprint(w, "first\nsecond\n")
		r.Finish(Text("three\nfour"))

		if got, want := v.text(), "first\nsecond\nthree\nfour"; got != want {
			t.Errorf("text on a terminal in raw mode = %q; want %q", got, want)
		}
	})
}

func TestViews(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 10)
		w := NewWriter(v, v.config())

		var (
			mu    sync.Mutex
			calls int
			state = "idle"
		)

		r := w.Open(Options{})
		r.SetFunc(func(size Size) Content {
			mu.Lock()
			defer mu.Unlock()

			calls++

			return Text(fmt.Sprintf("%s at %d", state, size.Cols))
		})

		if got, want := v.text(), "idle at 30"; got != want {
			t.Errorf("text after SetFunc = %q; want %q", got, want)
		}

		// Many refreshes between two frames run the view once.
		for i := range 1000 {
			mu.Lock()
			state = fmt.Sprintf("step %d", i)
			mu.Unlock()

			r.Refresh()
		}

		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "step 999 at 30"; got != want {
			t.Errorf("text after 1000 refreshes = %q; want %q", got, want)
		}

		mu.Lock()
		got := calls
		mu.Unlock()

		if got != 2 {
			t.Errorf("view calls for SetFunc and 1000 refreshes = %d; want 2", got)
		}

		// A write does not run the view.
		fmt.Fprintln(w, "log")

		mu.Lock()
		got = calls
		mu.Unlock()

		if got != 2 {
			t.Errorf("view calls after a write = %d; want 2", got)
		}

		r.Set(Text("fixed"))
		synctest.Sleep(DefaultFrameInterval)
		r.Refresh()
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "log\nfixed"; got != want {
			t.Errorf("text after Set replaced the view = %q; want %q", got, want)
		}

		r.Erase()
	})
}

func TestViewPrintsThroughScreen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 10)
		w := NewWriter(v, v.config())

		r := w.Open(Options{})
		r.SetFunc(func(Size) Content {
			fmt.Fprintln(w, "printed by the view")

			return Text("content")
		})

		if got, want := v.text(), "printed by the view\ncontent"; got != want {
			t.Errorf("text after a view printed through its writer = %q; want %q", got, want)
		}

		r.Erase()
	})
}

func TestViewPanic(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 10)
		w := NewWriter(v, v.config())

		steady := w.Open(Options{})
		steady.Set(Text("steady"))

		broken := w.Open(Options{})
		fail := false

		broken.SetFunc(func(Size) Content {
			if fail {
				panic("view failed")
			}

			return Text("fine")
		})

		synctest.Sleep(2 * DefaultFrameInterval)

		fail = true

		var recovered any

		func() {
			defer func() { recovered = recover() }()

			broken.Refresh()
		}()

		if recovered != "view failed" {
			t.Errorf("panic that reached the caller of Refresh = %v; want %q", recovered, "view failed")
		}

		if v.cursorHidden() {
			t.Error("cursor is hidden after a view panicked; want visible")
		}

		if got, want := v.text(), "steady\nfine"; got != want {
			t.Errorf("text after a view panicked = %q; want %q", got, want)
		}

		if x, _ := v.cursor(); x != 0 {
			t.Errorf("cursor column after a view panicked = %d; want 0", x)
		}

		if got := openScreens(); got != 0 {
			t.Errorf("screens with regions or decorators after a view panicked = %d; want 0", got)
		}

		// The screen still works.
		fmt.Fprintln(w, "after")

		r := w.Open(Options{})
		r.Set(Text("new region"))
		r.Finish(Text("new final"))

		if got, want := v.text(), "steady\nfine\nafter\nnew final"; got != want {
			t.Errorf("text after using the writer again = %q; want %q", got, want)
		}
	})
}

func TestConcurrentOutput(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const (
			writers = 8
			lines   = 50
			regions = 4
			updates = 40
		)

		v := newVT(60, 20)
		stdout := NewWriter(v, v.config())
		stderr := NewWriter(alias{v}, v.config())

		var wg sync.WaitGroup

		for g := range writers {
			w := stdout
			if g%2 == 1 {
				w = stderr
			}

			wg.Go(func() {
				for i := range lines {
					fmt.Fprintf(w, "writer %d line %d\n", g, i)
				}
			})
		}

		for g := range regions {
			wg.Go(func() {
				r := stdout.Open(Options{})

				for i := range updates {
					if i%2 == 0 {
						r.Set(Text(fmt.Sprintf("region %d update %d\nsecond row", g, i)))
					} else {
						r.SetFunc(func(Size) Content { return Text(fmt.Sprintf("region %d view %d", g, i)) })
						r.Refresh()
					}
				}

				if g%2 == 0 {
					r.Finish(Text(fmt.Sprintf("region %d done", g)))
				} else {
					r.Erase()
				}
			})
		}

		wg.Wait()

		next := make([]int, writers)
		finished := 0

		for row := range strings.SplitSeq(v.text(), "\n") {
			var g, i int

			if _, err := fmt.Sscanf(row, "writer %d line %d", &g, &i); err == nil && row == fmt.Sprintf("writer %d line %d", g, i) {
				if i != next[g] {
					t.Fatalf("row %q arrived as line %d of writer %d; want line %d", row, i, g, next[g])
				}

				next[g]++

				continue
			}

			if _, err := fmt.Sscanf(row, "region %d done", &g); err == nil && row == fmt.Sprintf("region %d done", g) {
				finished++

				continue
			}

			t.Errorf("row %q is neither a written line nor final content", row)
		}

		for g, n := range next {
			if n != lines {
				t.Errorf("lines of writer %d on the terminal = %d; want %d", g, n, lines)
			}
		}

		if finished != regions/2 {
			t.Errorf("final contents on the terminal = %d; want %d", finished, regions/2)
		}

		if v.cursorHidden() {
			t.Error("cursor is hidden after all regions closed; want visible")
		}

		if got := openScreens(); got != 0 {
			t.Errorf("screens with regions or decorators = %d; want 0", got)
		}
	})
}

func TestNoScreenRetained(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		w := NewWriter(v, v.config())

		fmt.Fprintln(w, "plain write")

		if got := openScreens(); got != 0 {
			t.Errorf("screens with regions or decorators after a write = %d; want 0", got)
		}

		a := w.Open(Options{})
		b := w.Open(Options{})

		if got := openScreens(); got != 1 {
			t.Errorf("screens with regions or decorators with two open regions = %d; want 1", got)
		}

		a.Erase()

		if got := openScreens(); got != 1 {
			t.Errorf("screens with regions or decorators with one open region = %d; want 1", got)
		}

		b.Finish(Text("done"))

		if got := openScreens(); got != 0 {
			t.Errorf("screens with regions or decorators after the last region closed = %d; want 0", got)
		}
	})
}

// A screen lives as long as a writer holds it.
func TestScreenLeavesWithItsWriters(t *testing.T) {
	known := func() int {
		// Creating a writer drops the screens that nobody holds any more.
		NewWriter(nil, Config{})

		registry.Lock()
		defer registry.Unlock()

		return len(registry.known)
	}

	runtime.GC()

	before := known()

	for range 100 {
		NewWriter(&bytes.Buffer{}, Config{})
	}

	runtime.GC()

	if got := known(); got > before+1 {
		t.Errorf("screens known after 100 writers were dropped = %d; want at most %d", got, before+1)
	}

	var buf bytes.Buffer

	a := NewWriter(&buf, Config{})
	b := NewWriter(&buf, Config{})

	if a.screen() != b.screen() {
		t.Error("two writers of one io.Writer have different screens; want one")
	}

	if c := NewWriter(&bytes.Buffer{}, Config{}); c.screen() == a.screen() {
		t.Error("writers of different io.Writers share a screen; want two")
	}
}

// failing is a destination that stopped accepting output.
type failing struct{ err error }

func (f failing) Write([]byte) (int, error) { return 0, f.err }

func TestWriteErrors(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		wantErr := errors.New("closed pipe")

		static := NewWriter(failing{wantErr}, Config{})
		if _, err := static.Write([]byte("x\n")); !errors.Is(err, wantErr) {
			t.Errorf("Write on a failing static destination: error = %v; want %v", err, wantErr)
		}

		live := NewWriter(failing{wantErr}, Config{Live: true})
		r := live.Open(Options{})
		r.Set(Text("content"))

		if _, err := live.Write([]byte("x\n")); !errors.Is(err, wantErr) {
			t.Errorf("Write on a failing live destination: error = %v; want %v", err, wantErr)
		}

		r.Finish(Text("final"))

		if got := openScreens(); got != 0 {
			t.Errorf("screens with regions or decorators = %d; want 0", got)
		}
	})
}

func TestNilAndUncomparableWriters(t *testing.T) {
	discard := NewWriter(nil, Config{})
	if n, err := discard.Write([]byte("dropped")); n != 7 || err != nil {
		t.Errorf("Write on a Writer without destination = %d, %v; want 7, <nil>", n, err)
	}

	var buf bytes.Buffer

	w := NewWriter(funcWriter{buf.Write}, Config{})
	r := w.Open(Options{})
	fmt.Fprintln(w, "line")
	r.Finish(Text("final"))

	if got, want := buf.String(), "line\nfinal\n"; got != want {
		t.Errorf("output through a writer that is no map key = %q; want %q", got, want)
	}

	if got := openScreens(); got != 0 {
		t.Errorf("screens with regions or decorators = %d; want 0", got)
	}
}

// funcWriter is an io.Writer that cannot be compared.
type funcWriter struct {
	write func(p []byte) (int, error)
}

func (f funcWriter) Write(p []byte) (int, error) { return f.write(p) }

func TestZeroValues(t *testing.T) {
	var w Writer

	if n, err := w.Write([]byte("dropped\n")); n != 8 || err != nil {
		t.Errorf("Write on the zero Writer = %d, %v; want 8, <nil>", n, err)
	}

	if err := w.WriteEntry(Content{Mark: "* ", Text: "dropped"}); err != nil {
		t.Errorf("WriteEntry on the zero Writer: error = %v; want <nil>", err)
	}

	if got := w.Width(); got != 0 {
		t.Errorf("Width of the zero Writer = %d; want 0", got)
	}

	pop := w.Push(Decorator{Prefix: "| "})
	r := w.Open(Options{Announce: true})
	r.Set(Text("content"))
	r.Finish(Text("final"))
	pop()

	var zero Region

	zero.Set(Text("content"))
	zero.SetFunc(func(Size) Content { return Text("content") })
	zero.Refresh()
	zero.Finish(Text("final"))
	zero.Erase()

	if got := openScreens(); got != 0 {
		t.Errorf("screens with regions or decorators = %d; want 0", got)
	}
}

func TestWriterValue(t *testing.T) {
	v := newVT(40, 10)
	stdout := NewWriter(v, v.config())
	stderr := NewWriter(alias{v}, v.config())
	other := NewWriter(newVT(40, 10), v.config())

	type key struct{}

	made := 0
	mk := func() any {
		made++

		return new(int)
	}

	a, b, c := stdout.Value(key{}, mk), stderr.Value(key{}, mk), other.Value(key{}, mk)

	if a != b {
		t.Error("Value of two writers of one terminal differ; want the value of their screen")
	}

	if a == c {
		t.Error("Value of writers of two terminals is the same; want one value each")
	}

	if made != 2 {
		t.Errorf("mk ran %d times; want 2, once for each screen", made)
	}
}
