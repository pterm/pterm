package screen

import (
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
)

// Content that would move the cursor must not make the screen lose count of
// the rows it has drawn.
func TestControlCharactersInContent(t *testing.T) {
	contents := []string{
		"abc\rX",
		"ab\tcd\tef\tgh\tij",
		strings.Repeat("ab\t", 6),
		"a\x1b[2Ab",
		"one\x1b[1Btwo",
		"a\x1b[2Kb",
		"abc\x1b[Hhome",
		"a\b\b\bb",
		"bell\a",
		"a\vb",
		"a\fb",
		"x\x1b[?25hy",
		"line\r\nline2\r",
		"a\x1b[10Cb\x1b[10Cc\x1b[10Cd",
		"\x1b[5n",
		"a\x1bcreset",
		"cut off \x1b[3",
		"invalid \xff\xfe bytes",
	}

	for _, content := range contents {
		t.Run(fmt.Sprintf("%q", content), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				v := newVT(20, 8)
				w := NewWriter(v, withLayout(v.config()))

				fmt.Fprintln(w, "head1")
				fmt.Fprintln(w, "head2")

				r := w.Open(Options{})
				r.Set(Text(content))
				synctest.Sleep(DefaultFrameInterval)

				if !v.cursorHidden() {
					t.Errorf("cursor is visible with a region of %q; want hidden", content)
				}

				r.Set(Content{Mark: "\tm\x1b[1A ", Text: content})
				synctest.Sleep(DefaultFrameInterval)
				r.Set(Text("x"))
				synctest.Sleep(DefaultFrameInterval)

				if got, want := v.text(), "head1\nhead2\nx"; got != want {
					t.Errorf("text after a region showed %q = %q; want %q", content, got, want)
				}

				// Final content and entries are no different.
				r.Finish(Text(content))

				if err := w.WriteEntry(Text(content)); err != nil {
					t.Fatal(err)
				}

				r = w.Open(Options{})
				r.Set(Text("y"))
				r.Erase()

				if got, want := v.text()+"\n", "head1\nhead2\n"; !strings.HasPrefix(got, want) {
					t.Errorf("text after final content %q = %q; want it to start with %q", content, got, want)
				}

				if x, _ := v.cursor(); x != 0 {
					t.Errorf("cursor column after final content %q = %d; want 0", content, x)
				}
			})
		})
	}
}

// Tabs in content become spaces, so the rows that a line takes are known.
func TestTabsInContent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(20, 8)
		w := NewWriter(v, withLayout(v.config()))

		r := w.Open(Options{})
		r.Set(Text("ab\tcd\tef\tgh"))

		if got, want := v.text(), "ab      cd      ef\n    gh"; got != want {
			t.Errorf("text of a region with tabs = %q; want %q", got, want)
		}

		r.Erase()

		if got, want := v.text(), ""; got != want {
			t.Errorf("text after Erase = %q; want %q", got, want)
		}
	})
}

// Normal output passes as it is. Cursor movement in it acts on the rows
// above the regions, and the regions are drawn below the row where it ends,
// on rows that the frame clears first.
func TestCursorMovementInNormalOutput(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 8)
		w := NewWriter(v, withLayout(v.config()))

		r := w.Open(Options{})
		r.Set(Text("spin"))

		fmt.Fprint(w, "progress 10%\rprogress 50%\rdone        \n")
		synctest.Sleep(DefaultFrameInterval)
		fmt.Fprint(w, "tab\there\n")
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "done\ntab     here\nspin"; got != want {
			t.Errorf("text after output with carriage returns and a tab = %q; want %q", got, want)
		}

		// The line moves the cursor up and ends on the row it started on.
		fmt.Fprint(w, "this row goes away\x1b[1A\rTAB\n")
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "done\nTAB     here\nspin"; got != want {
			t.Errorf("text after output that moved the cursor up = %q; want %q", got, want)
		}

		r.Set(Text("spin 2"))
		synctest.Sleep(DefaultFrameInterval)
		r.Erase()

		if got, want := v.text(), "done\nTAB     here"; got != want {
			t.Errorf("text after Erase = %q; want %q", got, want)
		}
	})
}
