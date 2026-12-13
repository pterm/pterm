package screen

import (
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/synctest"
)

// A terminal that does not say how wide it is has no rows to count: every
// line counts as one row, and the seam is not asked.
func TestRowsWithUnknownWidth(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)

		w := NewWriter(v, Config{
			Live: true,
			Rows: func(line string, cols int) int {
				t.Errorf("Rows(%q, %d) was called; want no call without a width", line, cols)

				return 1
			},
		})

		r := w.Open(Options{})
		r.Set(Text("one\ntwo\nthree"))
		synctest.Sleep(DefaultFrameInterval)
		r.Set(Text("one"))
		synctest.Sleep(DefaultFrameInterval)
		r.Finish(Text("done"))

		if got, want := v.text(), "done"; got != want {
			t.Errorf("text = %q; want %q", got, want)
		}
	})
}

// A size below zero is an unknown size.
func TestNegativeSize(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)

		w := NewWriter(v, Config{
			Live: true,
			Size: func() (int, int) { return -1, -1 },
			Rows: func(line string, cols int) int {
				t.Errorf("Rows(%q, %d) was called; want no call without a width", line, cols)

				return 1
			},
			Width: testWidth,
			Wrap: func(line string, cols int) string {
				t.Errorf("Wrap(%q, %d) was called; want no call without a width", line, cols)

				return line
			},
		})

		if got := w.Width(); got != 0 {
			t.Errorf("Width with a size below zero = %d; want 0", got)
		}

		pop := w.Push(Decorator{Prefix: "| "})
		defer pop()

		var size Size

		r := w.Open(Options{})
		r.SetFunc(func(s Size) Content {
			size = s

			return Text(strings.Repeat("line\n", 3))
		})
		synctest.Sleep(DefaultFrameInterval)
		r.Finish(Text("done"))

		if size != (Size{}) {
			t.Errorf("size for a view on a terminal of unknown size = %+v; want the zero Size", size)
		}

		if got, want := v.text(), "| done"; got != want {
			t.Errorf("text = %q; want %q", got, want)
		}
	})
}

// The seams may answer nonsense. A line still takes a row, and a width below
// zero is none.
func TestSeamsThatAnswerNonsense(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)

		cfg := v.config()
		cfg.Rows = func(string, int) int { return 0 }
		cfg.Width = func(string) int { return -3 }

		w := NewWriter(v, cfg)

		if err := w.WriteEntry(Content{Mark: "* ", Text: "entry\nsecond line"}); err != nil {
			t.Fatal(err)
		}

		r := w.Open(Options{})
		r.Set(Text("one\n\nthree"))
		synctest.Sleep(DefaultFrameInterval)
		r.Set(Content{Text: "one", Cursor: &Cell{Col: 2}})
		synctest.Sleep(DefaultFrameInterval)
		r.Finish(Text("done"))

		if got, want := v.text(), "* entry\nsecond line\ndone"; got != want {
			t.Errorf("text = %q; want %q", got, want)
		}
	})
}

// uncomparable is a writer that cannot be a map key or be compared.
type uncomparable struct {
	io.Writer

	_ []int
}

// Writers that cannot be compared are terminals of their own, unless Same
// says otherwise.
func TestUncomparableWriter(t *testing.T) {
	var a, b safeBuffer

	wa := NewWriter(uncomparable{Writer: &a}, Config{})
	wb := NewWriter(uncomparable{Writer: &b}, Config{})

	fmt.Fprint(wa, "unfinished")
	fmt.Fprintln(wb, "other terminal")

	if err := wa.WriteEntry(Text("entry")); err != nil {
		t.Fatal(err)
	}

	if got, want := a.String(), "unfinished\nentry\n"; got != want {
		t.Errorf("output of the first writer = %q; want %q", got, want)
	}

	if got, want := b.String(), "other terminal\n"; got != want {
		t.Errorf("output of the second writer = %q; want %q", got, want)
	}
}
