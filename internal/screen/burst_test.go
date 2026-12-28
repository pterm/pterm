package screen

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// Normal output that arrives faster than frames are drawn is collected: one
// frame prints what came in during a frame interval.
func TestOutputBurst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(80, 40)
		w := NewWriter(v, v.config())

		regions := make([]*Region, 10)
		for i := range regions {
			regions[i] = w.Open(Options{})
			regions[i].Set(Text(fmt.Sprintf("progress bar %d", i)))
		}

		synctest.Sleep(DefaultFrameInterval)

		before := v.writeCount()

		var want []string

		for i := range 1000 {
			line := fmt.Sprintf("log line %d", i)
			want = append(want, line)

			fmt.Fprintln(w, line)
			synctest.Sleep(time.Millisecond)
		}

		// One second of output at 60 frames per second.
		if got := v.writeCount() - before; got < 59 || got > 61 {
			t.Errorf("writes to the terminal for 1000 lines in one second = %d; want 60", got)
		}

		// The first line after a pause is drawn at once, the next ones wait
		// for the frame.
		synctest.Sleep(DefaultFrameInterval)

		before = v.writeCount()

		fmt.Fprintln(w, "first")

		if got := v.writeCount() - before; got != 1 {
			t.Errorf("writes for the first line after a pause = %d; want 1", got)
		}

		fmt.Fprintln(w, "second")
		fmt.Fprintln(w, "third")

		if got := v.writeCount() - before; got != 1 {
			t.Errorf("writes right after two more lines = %d; want 1", got)
		}

		// A region that closes does not wait, and takes the lines with it.
		regions[0].Finish(Text("bar 0 done"))

		if got := v.writeCount() - before; got != 2 {
			t.Errorf("writes after Finish = %d; want 2", got)
		}

		want = append(want, "first", "second", "third", "bar 0 done")
		for i := 1; i < len(regions); i++ {
			want = append(want, fmt.Sprintf("progress bar %d", i))
		}

		if got := v.text(); got != strings.Join(want, "\n") {
			t.Errorf("text after a burst of output = %q; want %q", got, strings.Join(want, "\n"))
		}

		for _, r := range regions {
			r.Erase()
		}
	})
}

// faulty is a terminal whose next write goes wrong the way fail says.
type faulty struct {
	*vt

	fail func(p []byte) (int, error)
}

func (f *faulty) Write(p []byte) (int, error) {
	if fail := f.fail; fail != nil {
		f.fail = nil

		return fail(p)
	}

	return f.vt.Write(p)
}

// failWith makes the next write fail with err and write nothing.
func (f *faulty) failWith(err error) {
	f.fail = func([]byte) (int, error) { return 0, err }
}

// A frame that is drawn later has no caller to report its error to. The
// next write reports it.
func TestDeferredWriteError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		dest := &faulty{vt: v}
		w := NewWriter(dest, v.config())

		r := w.Open(Options{})
		r.Set(Text("spin"))

		if _, err := fmt.Fprintln(w, "one"); err != nil {
			t.Fatal(err)
		}

		wantErr := errors.New("terminal went away")
		dest.failWith(wantErr)

		// This line waits for the next frame, which fails.
		if _, err := fmt.Fprintln(w, "two"); err != nil {
			t.Errorf("Write of a line that waits for its frame: error = %v; want <nil>", err)
		}

		synctest.Sleep(DefaultFrameInterval)

		if _, err := fmt.Fprintln(w, "three"); !errors.Is(err, wantErr) {
			t.Errorf("Write after a frame failed: error = %v; want %v", err, wantErr)
		}

		if _, err := fmt.Fprintln(w, "four"); err != nil {
			t.Errorf("second Write after a frame failed: error = %v; want <nil>", err)
		}

		r.Erase()
	})
}
