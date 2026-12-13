package screen

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
)

// visible returns the rows the screen of the terminal shows, without the
// scrollback, trimmed like text.
func (v *vt) visible() string {
	v.mu.Lock()
	defer v.mu.Unlock()

	return trimRows(strings.Split(v.emu.String(), "\n"))
}

func TestClear(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(20, 6)
		w := NewWriter(v, v.config())

		fmt.Fprint(w, "first\nsecond\nunfinished")

		if err := w.Clear(); err != nil {
			t.Fatalf("Clear() = %v; want nil", err)
		}

		if got := v.visible(); got != "" {
			t.Errorf("screen after Clear = %q; want empty", got)
		}

		if x, y := v.cursor(); x != 0 || y != 0 {
			t.Errorf("cursor after Clear at %d,%d; want 0,0", x, y)
		}

		// The line that was unfinished is gone with the rest, so the next
		// output starts the top row.
		fmt.Fprintln(w, "top")

		if got, want := v.visible(), "top"; got != want {
			t.Errorf("screen after Clear and a line = %q; want %q", got, want)
		}
	})
}

func TestClearKeepsStyle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(20, 6)
		w := NewWriter(v, v.config())

		fmt.Fprint(w, "\x1b[31mred ")

		if err := w.Clear(); err != nil {
			t.Fatalf("Clear() = %v; want nil", err)
		}

		fmt.Fprint(w, "still red\x1b[0m\n")

		// The erase runs in no style, and the output goes on in red.
		last := v.writes[len(v.writes)-1]
		if !bytes.HasPrefix(last, []byte("still red")) {
			t.Errorf("write after Clear = %q; want it to start with the text", last)
		}

		clearWrite := v.writes[len(v.writes)-2]
		if want := "\x1b[0m" + seqClear + "\x1b[31m"; string(clearWrite) != want {
			t.Errorf("write of Clear = %q; want %q", clearWrite, want)
		}
	})
}

func TestClearStatic(t *testing.T) {
	var buf bytes.Buffer

	w := NewWriter(&buf, Config{Size: func() (int, int) { return 20, 6 }})

	fmt.Fprintln(&buf, "kept")

	if err := w.Clear(); err != nil {
		t.Fatalf("Clear() on a static writer = %v; want nil", err)
	}

	if got, want := buf.String(), "kept\n"; got != want {
		t.Errorf("output of a static writer after Clear = %q; want %q", got, want)
	}
}

func TestClearWithRegion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(20, 6)
		w := NewWriter(v, v.config())

		for i := range 4 {
			fmt.Fprintf(w, "line %d\n", i)
		}

		r := w.Open(Options{})
		r.Set(Content{Mark: "⠋ ", Text: "spinner", Cursor: &Cell{Col: 3}})
		synctest.Sleep(DefaultFrameInterval)

		// Output that waits for the next frame is printed before the
		// clear, so the order stays.
		fmt.Fprintln(w, "waiting")
		fmt.Fprintln(w, "waiting too")

		if err := w.Clear(); err != nil {
			t.Fatalf("Clear() = %v; want nil", err)
		}

		if got, want := v.visible(), "⠋ spinner"; got != want {
			t.Errorf("screen after Clear with an open region = %q; want %q", got, want)
		}

		if x, y := v.cursor(); x != 5 || y != 0 {
			t.Errorf("cursor after Clear at %d,%d; want 5,0, the cell the region asked for", x, y)
		}

		fmt.Fprintln(w, "after")
		r.Set(Content{Mark: "⠙ ", Text: "spinner"})
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.visible(), "after\n⠙ spinner"; got != want {
			t.Errorf("screen after more output = %q; want %q", got, want)
		}

		r.Finish(Content{Mark: "✔ ", Text: "done"})

		if got, want := v.visible(), "after\n✔ done"; got != want {
			t.Errorf("screen after the region finished = %q; want %q", got, want)
		}

		if v.cursorHidden() {
			t.Error("cursor is hidden after the last region closed; want visible")
		}
	})
}

func TestClearUnderFullscreen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(20, 6)
		w := NewWriter(v, v.config())

		fmt.Fprintln(w, "before")

		full := w.Open(Options{Fullscreen: true})
		full.Set(Text("dashboard"))
		synctest.Sleep(DefaultFrameInterval)

		fmt.Fprintln(w, "dropped")

		if err := w.Clear(); err != nil {
			t.Fatalf("Clear() = %v; want nil", err)
		}

		fmt.Fprintln(w, "kept")
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.visible(), "dashboard"; got != want {
			t.Errorf("alternate screen after Clear = %q; want %q", got, want)
		}

		full.Erase()

		if got, want := v.visible(), "kept"; got != want {
			t.Errorf("main screen after the fullscreen region = %q; want %q", got, want)
		}
	})
}

func TestClearUnderDecorator(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(20, 6)
		w := NewWriter(v, v.config())

		pop := w.Push(rail)
		defer pop()

		fmt.Fprint(w, "one\ntwo\nunfinished")

		if err := w.Clear(); err != nil {
			t.Fatalf("Clear() = %v; want nil", err)
		}

		fmt.Fprintln(w, "top")

		if got, want := v.visible(), "│  top"; got != want {
			t.Errorf("screen after Clear under a decorator = %q; want %q", got, want)
		}
	})
}
