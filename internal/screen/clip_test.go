package screen

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
)

// A region that is taller than the terminal must not push the regions below
// it off the screen: a prompt has to stay visible under a long log.
func TestTallRegionAbovePrompt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 6)
		w := NewWriter(v, v.config())

		logs := w.Open(Options{})
		prompt := w.Open(Options{})

		prompt.Set(Text("? Continue [y/N]"))
		synctest.Sleep(DefaultFrameInterval)
		logs.Set(Text("l1\nl2\nl3\nl4\nl5\nl6\nl7\nl8"))
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "l1\nl2\nl3\nl4\n... 4 more lines\n? Continue [y/N]"; got != want {
			t.Errorf("text of a tall region above a prompt = %q; want %q", got, want)
		}

		logs.Erase()
		prompt.Erase()

		if got, want := v.text(), ""; got != want {
			t.Errorf("text after Erase = %q; want %q", got, want)
		}
	})
}

// A region with Options.Tail keeps its last lines.
func TestTailClipping(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 6)
		w := NewWriter(v, v.config())

		fmt.Fprintln(w, "head")

		logs := w.Open(Options{Tail: true})
		prompt := w.Open(Options{})

		prompt.Set(Text("? Continue [y/N]"))
		synctest.Sleep(DefaultFrameInterval)

		var lines []string

		for i := 1; i <= 8; i++ {
			lines = append(lines, fmt.Sprintf("l%d", i))
			logs.Set(Text(strings.Join(lines, "\n")))
			synctest.Sleep(DefaultFrameInterval)
		}

		if got, want := v.text(), "head\n... 4 more lines\nl5\nl6\nl7\nl8\n? Continue [y/N]"; got != want {
			t.Errorf("text of a tall region with Tail = %q; want %q", got, want)
		}

		logs.Finish(Text(strings.Join(lines, "\n")))

		if got, want := v.text(), "head\n"+strings.Join(lines, "\n")+"\n? Continue [y/N]"; got != want {
			t.Errorf("text after Finish = %q; want %q", got, want)
		}

		prompt.Erase()
	})
}

func TestBudget(t *testing.T) {
	tests := []struct {
		name  string
		needs []int
		limit int
		want  []int
	}{
		{name: "everything fits", needs: []int{2, 3}, limit: 5, want: []int{2, 3}},
		{name: "the tallest gives up rows", needs: []int{8, 1}, limit: 6, want: []int{5, 1}},
		{name: "the tallest gives up rows first", needs: []int{2, 9, 3}, limit: 8, want: []int{2, 3, 3}},
		{name: "then the next", needs: []int{2, 9, 3}, limit: 6, want: []int{2, 2, 2}},
		{name: "the older of two equals goes first", needs: []int{4, 4}, limit: 5, want: []int{2, 3}},
		{name: "every region keeps a row", needs: []int{9, 9, 9}, limit: 3, want: []int{1, 1, 1}},
		{name: "one region and one row", needs: []int{7}, limit: 1, want: []int{1}},
		{name: "more regions than rows", needs: []int{1, 5, 1, 2}, limit: 2, want: []int{0, 0, 1, 1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := budget(tt.needs, tt.limit); !slices.Equal(got, tt.want) {
				t.Errorf("budget(%v, %d) = %v; want %v", tt.needs, tt.limit, got, tt.want)
			}
		})
	}
}

// What a region shows of its lines when it gets fewer rows than it needs.
func TestClippedRegion(t *testing.T) {
	const content = "one\ntwo\n0123456789abcdef\nfour\nfive"

	tests := []struct {
		rows int
		tail bool
		want string
	}{
		{rows: 6, want: "one\ntwo\n0123456789ab\ncdef\nfour\nfive"},
		{rows: 5, want: "one\ntwo\n0123456789ab\ncdef\n(+2)"},
		{rows: 4, want: "one\ntwo\n(+3)"},
		{rows: 3, want: "one\ntwo\n(+3)"},
		{rows: 2, want: "one\n(+4)"},
		// One row is too little for a line and the marker: the line wins.
		{rows: 1, want: "one"},
		{rows: 5, tail: true, want: "(+2)\n0123456789ab\ncdef\nfour\nfive"},
		{rows: 4, tail: true, want: "(+3)\nfour\nfive"},
		{rows: 2, tail: true, want: "(+4)\nfive"},
		{rows: 1, tail: true, want: "five"},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("rows=%d/tail=%v", tt.rows, tt.tail), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				v := newVT(12, tt.rows)
				cfg := v.config()
				cfg.More = func(hidden int) string { return fmt.Sprintf("(+%d)", hidden) }
				w := NewWriter(v, cfg)

				r := w.Open(Options{Tail: tt.tail})
				r.Set(Text(content))

				if got := v.text(); got != tt.want {
					t.Errorf("text of a region of 6 rows on %d = %q; want %q", tt.rows, got, tt.want)
				}

				r.Erase()

				if got := v.text(); got != "" {
					t.Errorf("text after Erase = %q; want it empty", got)
				}
			})
		})
	}
}

// With one row and a first line that takes two, the marker is all that fits,
// and if the marker is too long as well, nothing is.
func TestClippedRegionWithoutRoom(t *testing.T) {
	tests := []struct {
		name string
		more func(hidden int) string
		want string
	}{
		{name: "marker of one row", want: "... 2 more lines"},
		{name: "marker of two rows", more: func(int) string { return "a marker that is longer than a row" }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				v := newVT(20, 1)
				cfg := v.config()
				cfg.More = tt.more
				w := NewWriter(v, cfg)

				r := w.Open(Options{})
				r.Set(Text("0123456789abcdefghijklmn\ntwo"))

				if got := v.text(); got != tt.want {
					t.Errorf("text of a region whose first line is taller than the terminal = %q; want %q", got, tt.want)
				}

				r.Erase()

				if got := v.text(); got != "" {
					t.Errorf("text after Erase = %q; want it empty", got)
				}
			})
		})
	}
}

// The regions may take every row of the terminal, the last one included.
func TestRegionsFillTerminal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(10, 4)
		w := NewWriter(v, v.config())

		fmt.Fprintln(w, "head 1")
		fmt.Fprintln(w, "head 2")

		// The last line ends in the last cell of the last row.
		r := w.Open(Options{})
		r.Set(Text("one\ntwo\nthree\n0123456789"))

		if got, want := v.text(), "head 1\nhead 2\none\ntwo\nthree\n0123456789"; got != want {
			t.Errorf("text of regions that fill the terminal = %q; want %q", got, want)
		}

		fmt.Fprintln(w, "log")
		synctest.Sleep(DefaultFrameInterval)
		r.Set(Text("ONE\ntwo\nthree\n0123456789"))
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "head 1\nhead 2\nlog\nONE\ntwo\nthree\n0123456789"; got != want {
			t.Errorf("text after a write and an update = %q; want %q", got, want)
		}

		r.Set(Text("x"))
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "head 1\nhead 2\nlog\nx"; got != want {
			t.Errorf("text after the regions shrank = %q; want %q", got, want)
		}

		r.Erase()
	})
}

// A view is told how many rows its region can get: the height of the
// terminal less a row for every other open region. It runs again when that
// changes.
func TestViewSize(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(20, 6)
		w := NewWriter(v, v.config())

		r := w.Open(Options{})
		r.SetFunc(func(size Size) Content { return Text(fmt.Sprintf("%dx%d", size.Cols, size.Rows)) })

		if got, want := v.text(), "20x6"; got != want {
			t.Errorf("size seen by the view of the only region = %q; want %q", got, want)
		}

		other := w.Open(Options{})

		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "20x5"; got != want {
			t.Errorf("size seen with a second region open = %q; want %q", got, want)
		}

		pop := w.Push(Decorator{Prefix: "| "})

		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "| 18x5"; got != want {
			t.Errorf("size seen under a decorator = %q; want %q", got, want)
		}

		v.resize(20, 9)
		synctest.Sleep(resizeSettle)

		if got, want := v.text(), "| 18x8"; got != want {
			t.Errorf("size seen after the terminal grew = %q; want %q", got, want)
		}

		other.Erase()
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "| 18x9"; got != want {
			t.Errorf("size seen after the second region closed = %q; want %q", got, want)
		}

		// More regions than rows still leave one row to ask for.
		v.resize(20, 2)

		others := []*Region{w.Open(Options{}), w.Open(Options{}), w.Open(Options{})}

		synctest.Sleep(resizeSettle)

		if got, want := v.text(), "| 18x1"; got != want {
			t.Errorf("size seen with more regions than rows = %q; want %q", got, want)
		}

		for _, o := range others {
			o.Erase()
		}

		r.Erase()
		pop()

		// A height that is unknown is zero.
		cfg := v.config()
		cfg.Size = func() (int, int) { return 20, 0 }
		w = NewWriter(newVT(20, 6), cfg)

		var seen Size

		r = w.Open(Options{})
		r.SetFunc(func(size Size) Content {
			seen = size

			return Content{}
		})
		r.Erase()

		if want := (Size{Cols: 20}); seen != want {
			t.Errorf("size seen with an unknown height = %+v; want %+v", seen, want)
		}
	})
}

// A terminal that loses rows cuts the drawn lines, so the screen cannot
// erase them by their old place. The region has to show its first lines
// at every height, with nothing of an earlier frame left above or below
// them, and the cursor has to stay in the cell it asks for.
func TestShrinkBelowRegion(t *testing.T) {
	lines := "l0\nl1\nl2\nl3\nl4\nl5"

	steps := []struct {
		rows int
		want string
	}{
		{3, "l0\nl1\n... 4 more lines"},
		{8, lines},
		{1, "l0"},
		{8, lines},
		{4, "l0\nl1\nl2\n... 3 more lines"},
		{2, "l0\n... 5 more lines"},
		{8, lines},
	}

	tests := []struct {
		name   string
		cursor *Cell
	}{
		{"without cursor", nil},
		{"cursor in the first line", &Cell{Line: 0, Col: 1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				v := newVT(20, 8)
				w := NewWriter(v, v.config())

				r := w.Open(Options{})
				r.SetFunc(func(Size) Content { return Content{Text: lines, Cursor: tt.cursor} })
				synctest.Sleep(DefaultFrameInterval)

				for _, step := range steps {
					v.resize(20, step.rows)
					synctest.Sleep(resizeSettle + DefaultFrameInterval)

					if got := v.text(); got != step.want {
						t.Errorf("text at %d rows = %q; want %q", step.rows, got, step.want)
					}

					if x, y := v.cursor(); tt.cursor != nil && (x != tt.cursor.Col || y != tt.cursor.Line) {
						t.Errorf("cursor at %d rows = %d,%d; want %d,%d", step.rows, x, y, tt.cursor.Col, tt.cursor.Line)
					}
				}

				r.Erase()

				if got := v.text(); got != "" {
					t.Errorf("text after Erase = %q; want %q", got, "")
				}
			})
		})
	}
}

// Output above a region stays when the terminal loses rows below the
// cursor, which shows in the region; the output scrolls off the top when
// the region takes every row.
func TestShrinkKeepsOutputAbove(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(20, 8)
		w := NewWriter(v, v.config())

		fmt.Fprintln(w, "out")

		r := w.Open(Options{})
		r.Set(Content{Text: "? q\nl1\nl2\nl3\nl4", Cursor: &Cell{Line: 0, Col: 3}})
		synctest.Sleep(DefaultFrameInterval)

		for _, step := range []struct {
			rows int
			want string
		}{
			{3, "out\n? q\nl1\n... 3 more lines"},
			{8, "out\n? q\nl1\nl2\nl3\nl4"},
		} {
			v.resize(20, step.rows)
			synctest.Sleep(resizeSettle + DefaultFrameInterval)

			if got := v.text(); got != step.want {
				t.Errorf("text at %d rows = %q; want %q", step.rows, got, step.want)
			}

			if x, y := v.cursorInText(); x != 3 || y != 1 {
				t.Errorf("cursor in the text at %d rows = %d,%d; want 3,1", step.rows, x, y)
			}
		}

		r.Finish(Text("done"))

		if got, want := v.text(), "out\ndone"; got != want {
			t.Errorf("text after Finish = %q; want %q", got, want)
		}
	})
}
