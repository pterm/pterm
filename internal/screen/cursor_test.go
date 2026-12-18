package screen

import (
	"fmt"
	"testing"
	"testing/synctest"
)

// wantCursor checks where the cursor of the terminal is and that it shows.
func wantCursor(t *testing.T, v *vt, what string, x, y int) {
	t.Helper()

	if gx, gy := v.cursor(); gx != x || gy != y || v.cursorHidden() {
		t.Errorf("cursor %s = (%d,%d), hidden %v; want (%d,%d), hidden false", what, gx, gy, v.cursorHidden(), x, y)
	}
}

// A prompt puts the real cursor of the terminal where the user types.
func TestCursorPlacement(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 10)
		w := NewWriter(v, withLayout(v.config()))

		fmt.Fprintln(w, "head")

		r := w.Open(Options{})
		r.Set(Content{Text: "? Name\n> Ada\n  hint", Cursor: &Cell{Line: 1, Col: 5}})

		wantCursor(t, v, "behind the typed text", 5, 2)

		// Typing moves it, with the text and without.
		synctest.Sleep(DefaultFrameInterval)
		r.Set(Content{Text: "? Name\n> Adam\n  hint", Cursor: &Cell{Line: 1, Col: 6}})
		wantCursor(t, v, "after another character", 6, 2)

		synctest.Sleep(DefaultFrameInterval)

		before := v.writeCount()

		r.Set(Content{Text: "? Name\n> Adam\n  hint", Cursor: &Cell{Line: 1, Col: 2}})
		wantCursor(t, v, "at the start of the input", 2, 2)

		// The same content again writes nothing.
		synctest.Sleep(DefaultFrameInterval)
		r.Set(Content{Text: "? Name\n> Adam\n  hint", Cursor: &Cell{Line: 1, Col: 2}})

		if got := v.writeCount() - before; got != 1 {
			t.Errorf("writes for a cursor movement and an unchanged update = %d; want 1", got)
		}

		// Output above the region takes the cursor down with the region.
		synctest.Sleep(DefaultFrameInterval)
		fmt.Fprintln(w, "log")
		wantCursor(t, v, "after output above the region", 2, 3)

		if got, want := v.text(), "head\nlog\n? Name\n> Adam\n  hint"; got != want {
			t.Errorf("text with a placed cursor = %q; want %q", got, want)
		}

		// The rows are still erased exactly.
		synctest.Sleep(DefaultFrameInterval)
		r.Set(Content{Text: "? Name", Cursor: &Cell{Col: 6}})
		wantCursor(t, v, "on the only line that is left", 6, 2)

		if got, want := v.text(), "head\nlog\n? Name"; got != want {
			t.Errorf("text after the region shrank = %q; want %q", got, want)
		}

		// Content without a cursor hides it again.
		synctest.Sleep(DefaultFrameInterval)
		r.Set(Text("? Name\n  thinking"))

		if !v.cursorHidden() {
			t.Error("cursor is visible for content that asks for none; want hidden")
		}

		synctest.Sleep(DefaultFrameInterval)
		r.Set(Content{Text: "? Name\n> ", Cursor: &Cell{Line: 1, Col: 2}})
		wantCursor(t, v, "after it was asked for again", 2, 3)

		r.Finish(Text("? Name: Adam"))
		wantCursor(t, v, "after Finish", 0, 3)

		if got, want := v.text(), "head\nlog\n? Name: Adam"; got != want {
			t.Errorf("text after Finish = %q; want %q", got, want)
		}
	})
}

// The cell counts from the start of the text: the mark and the prefixes of
// decorators come on top.
func TestCursorBehindGutter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 10)
		w := NewWriter(v, withLayout(v.config()))

		r := w.Open(Options{})
		r.Set(Content{Mark: "? ", Text: "Name\nAda", Cursor: &Cell{Line: 1, Col: 3}})
		wantCursor(t, v, "behind a mark", 5, 1)

		pop := w.Push(rail)

		synctest.Sleep(DefaultFrameInterval)
		wantCursor(t, v, "behind a rail", 6, 1)

		if got, want := v.text(), "?  Name\n│  Ada"; got != want {
			t.Errorf("text under the rail = %q; want %q", got, want)
		}

		r.Set(Content{Mark: "? ", Text: "Name\nAda", Cursor: &Cell{}})
		synctest.Sleep(DefaultFrameInterval)
		wantCursor(t, v, "at the first cell", 3, 0)

		r.Erase()
		pop()
	})
}

// A line that the terminal wraps takes the cursor to the row and column
// where its cell ends up.
func TestCursorInWrappedLine(t *testing.T) {
	tests := []struct {
		col        int
		wantX      int
		wantY      int
		decorated  bool
		wantXUnder int
		wantYUnder int
	}{
		{col: 0, wantX: 0, wantY: 1, wantXUnder: 2, wantYUnder: 1},
		{col: 9, wantX: 9, wantY: 1, wantXUnder: 3, wantYUnder: 2},
		{col: 12, wantX: 2, wantY: 2, wantXUnder: 6, wantYUnder: 2},
		// The cell behind a line that fills its last row is not on that
		// row any more. The cursor stays in the last column.
		{col: 20, wantX: 9, wantY: 2, wantXUnder: 6, wantYUnder: 3},
		// A cell past the end counts as the end.
		{col: 99, wantX: 9, wantY: 2, wantXUnder: 6, wantYUnder: 3},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("col=%d", tt.col), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				v := newVT(10, 8)
				w := NewWriter(v, withLayout(v.config()))

				r := w.Open(Options{})
				r.Set(Content{Text: "first\n0123456789abcdefghij\nlast", Cursor: &Cell{Line: 1, Col: tt.col}})
				wantCursor(t, v, "in a line that the terminal wraps", tt.wantX, tt.wantY)

				pop := w.Push(Decorator{Prefix: "| "})

				synctest.Sleep(DefaultFrameInterval)
				wantCursor(t, v, "in a line that the screen wraps", tt.wantXUnder, tt.wantYUnder)

				r.Set(Text("x"))
				synctest.Sleep(DefaultFrameInterval)

				if got, want := v.text(), "| x"; got != want {
					t.Errorf("text after the region shrank = %q; want %q", got, want)
				}

				r.Erase()
				pop()
			})
		})
	}
}

// Only one region can have the cursor: the one that opened last among those
// that ask for it and show the line it is on.
func TestCursorOwner(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(20, 4)
		w := NewWriter(v, withLayout(v.config()))

		first := w.Open(Options{})
		second := w.Open(Options{})
		third := w.Open(Options{})

		first.Set(Content{Text: "first", Cursor: &Cell{Col: 1}})
		synctest.Sleep(DefaultFrameInterval)
		second.Set(Content{Text: "second", Cursor: &Cell{Col: 2}})
		synctest.Sleep(DefaultFrameInterval)
		third.Set(Text("third"))
		synctest.Sleep(DefaultFrameInterval)

		wantCursor(t, v, "with two regions that ask for it", 2, 1)

		second.Set(Text("second"))
		synctest.Sleep(DefaultFrameInterval)
		wantCursor(t, v, "after the younger region gave it up", 1, 0)

		// A line that is cut away cannot hold the cursor.
		second.Set(Content{Text: "s1\ns2\ns3\ns4", Cursor: &Cell{Line: 3}})
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "first\ns1\n... 3 more lines\nthird"; got != want {
			t.Errorf("text of the clipped region = %q; want %q", got, want)
		}

		wantCursor(t, v, "with the line of the younger region cut away", 1, 0)

		second.Set(Content{Text: "s1\ns2\ns3\ns4", Cursor: &Cell{Line: 0, Col: 2}})
		synctest.Sleep(DefaultFrameInterval)
		wantCursor(t, v, "on a line that the clipping keeps", 2, 1)

		first.Erase()
		second.Erase()
		third.Erase()

		// With Tail the lines that stay sit below the marker.
		tail := w.Open(Options{Tail: true})
		tail.Set(Content{Text: "t1\nt2\nt3\nt4\nt5\nt6", Cursor: &Cell{Line: 5, Col: 1}})

		if got, want := v.text(), "... 3 more lines\nt4\nt5\nt6"; got != want {
			t.Errorf("text of the region with Tail = %q; want %q", got, want)
		}

		wantCursor(t, v, "in the last line of a region with Tail", 1, 3)

		tail.Set(Content{Text: "t1\nt2\nt3\nt4\nt5\nt6", Cursor: &Cell{Line: 1}})
		synctest.Sleep(DefaultFrameInterval)

		if !v.cursorHidden() {
			t.Error("cursor is visible on a line that the Tail clipping hides; want hidden")
		}

		tail.Erase()
	})
}

// A static region shows nothing, so it places no cursor either.
func TestCursorInStaticRegion(t *testing.T) {
	var buf safeBuffer

	w := NewWriter(&buf, Config{})
	r := w.Open(Options{Announce: true})
	r.Set(Content{Text: "? Name", Cursor: &Cell{Col: 3}})
	r.Finish(Content{Text: "done", Cursor: &Cell{Col: 1}})

	if got, want := buf.String(), "? Name\ndone\n"; got != want {
		t.Errorf("static output of content with a cursor = %q; want %q", got, want)
	}
}

// On an empty line the gutter shows without the spaces at its end. The
// cursor is behind those spaces all the same, where the text will start.
func TestCursorOnEmptyLine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 10)
		w := NewWriter(v, v.config())

		r := w.Open(Options{})
		defer r.Erase()

		r.Set(Content{Mark: "> ", Cursor: &Cell{}})
		wantCursor(t, v, "behind a mark without text", 2, 0)

		synctest.Sleep(DefaultFrameInterval)
		r.Set(Content{Mark: "? ", Text: "Name\n\nhint", Cursor: &Cell{Line: 1}})
		wantCursor(t, v, "on an empty line below a mark", 2, 1)

		if got, want := string(v.writes[len(v.writes)-1]), "\x1b[?2026h\x1b[?25l\r\x1b[J? Name\r\n\r\n  hint\r\x1b[1A\x1b[2C\x1b[?25h\x1b[?2026l"; got != want {
			t.Errorf("frame with the cursor on an empty line = %q; want %q", got, want)
		}
	})
}

// A line break of the screen may swallow a space, and the cells behind it
// then count one less than the text says. The cursor stays in its line: at
// the end of the text it is behind the last character.
func TestCursorBehindSwallowedSpace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(10, 10)
		w := NewWriter(v, withLayout(v.config()))

		pop := w.Push(Decorator{Prefix: "| "})
		defer pop()

		r := w.Open(Options{})
		defer r.Erase()

		r.Set(Content{Text: "aaaa bbbb cc", Cursor: &Cell{Col: 12}})

		if got, want := v.text(), "| aaaa\n| bbbb cc"; got != want {
			t.Fatalf("text = %q; want %q", got, want)
		}

		wantCursor(t, v, "at the end of a wrapped line", 9, 1)
	})
}
