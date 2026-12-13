package screen

import (
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
)

// TestFullscreen opens a fullscreen region next to a region on the main
// screen and checks that the two screens never mix: what happens on the
// main screen meanwhile waits, and nothing of it is lost.
func TestFullscreen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 8)
		w := NewWriter(v, v.config())

		fmt.Fprintln(w, "before")

		spinner := w.Open(Options{})
		spinner.Set(Text("spinner frame"))

		full := w.Open(Options{Fullscreen: true})
		full.Set(Text("dashboard"))
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "dashboard"; got != want {
			t.Errorf("terminal with the fullscreen region open = %q; want %q", got, want)
		}

		if x, y := v.cursor(); y != 0 || x != len("dashboard") {
			t.Errorf("cursor with the fullscreen region open at %d,%d; want %d,0", x, y, len("dashboard"))
		}

		// Normal output and the final line of the other region wait for
		// the main screen.
		fmt.Fprintln(w, "during")
		spinner.Finish(Text("spinner done"))
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "dashboard"; got != want {
			t.Errorf("terminal after output and a finished region = %q; want %q", got, want)
		}

		full.Set(Text("dashboard 2"))
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "dashboard 2"; got != want {
			t.Errorf("terminal after an update of the fullscreen region = %q; want %q", got, want)
		}

		full.Finish(Text("dashboard 2"))

		if got, want := v.text(), "before\nduring\nspinner done"; got != want {
			t.Errorf("terminal after the fullscreen region closed = %q; want %q", got, want)
		}

		if v.cursorHidden() {
			t.Error("cursor is hidden after the last region closed; want visible")
		}

		if x, y := v.cursor(); x != 0 || y != 3 {
			t.Errorf("cursor after the last region closed at %d,%d; want 0,3", x, y)
		}
	})
}

// TestFullscreenKeepsRegions closes the fullscreen region while another
// region is still open: the other comes back where it was.
func TestFullscreenKeepsRegions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 8)
		w := NewWriter(v, v.config())

		fmt.Fprintln(w, "before")

		spinner := w.Open(Options{})
		spinner.Set(Text("spinner 1"))

		full := w.Open(Options{Fullscreen: true})
		full.Set(Text("dashboard"))
		synctest.Sleep(DefaultFrameInterval)

		spinner.Set(Text("spinner 2"))
		fmt.Fprintln(w, "during")
		synctest.Sleep(DefaultFrameInterval)

		full.Erase()

		if got, want := v.text(), "before\nduring\nspinner 2"; got != want {
			t.Errorf("terminal after the fullscreen region closed = %q; want %q", got, want)
		}

		if !v.cursorHidden() {
			t.Error("cursor is visible while a region is open; want hidden")
		}

		spinner.Finish(Text("spinner done"))

		if got, want := v.text(), "before\nduring\nspinner done"; got != want {
			t.Errorf("terminal after the last region closed = %q; want %q", got, want)
		}
	})
}

// TestFullscreenRows gives the fullscreen region every row of the
// terminal: the regions of the main screen take none of them.
func TestFullscreenRows(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 6)
		w := NewWriter(v, v.config())

		spinner := w.Open(Options{})
		spinner.Set(Text("spinner"))

		var got Size

		full := w.Open(Options{Fullscreen: true})
		full.SetFunc(func(size Size) Content {
			got = size

			return Text(strings.TrimSuffix(strings.Repeat("row\n", size.Rows), "\n"))
		})
		synctest.Sleep(DefaultFrameInterval)

		if got.Rows != 6 {
			t.Errorf("rows of the fullscreen view = %d; want 6", got.Rows)
		}

		if want := strings.TrimSuffix(strings.Repeat("row\n", 6), "\n"); v.text() != want {
			t.Errorf("terminal = %q; want %q", v.text(), want)
		}

		full.Erase()
		spinner.Erase()
	})
}

// TestFullscreenRestore leaves the alternate screen when the program
// restores the terminal, prints what waited, and leaves nothing of the
// fullscreen region behind.
func TestFullscreenRestore(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 8)
		w := NewWriter(v, v.config())

		fmt.Fprintln(w, "before")

		spinner := w.Open(Options{})
		spinner.Set(Text("spinner frame"))

		full := w.Open(Options{Fullscreen: true})
		full.Set(Text("dashboard"))
		synctest.Sleep(DefaultFrameInterval)

		fmt.Fprintln(w, "during")

		Restore()

		if got, want := v.text(), "before\nduring\nspinner frame"; got != want {
			t.Errorf("terminal after Restore = %q; want %q", got, want)
		}

		if v.cursorHidden() {
			t.Error("cursor is hidden after Restore; want visible")
		}
	})
}

// TestFullscreenStatic draws nothing where nothing can be drawn: the
// region is static like any other, and output is not held back.
func TestFullscreenStatic(t *testing.T) {
	var b safeBuffer

	w := NewWriter(&b, Config{})

	full := w.Open(Options{Fullscreen: true})
	full.Set(Text("dashboard"))
	fmt.Fprintln(w, "during")
	full.Finish(Text("dashboard"))

	if got, want := b.String(), "during\ndashboard\n"; got != want {
		t.Errorf("static output = %q; want %q", got, want)
	}
}
