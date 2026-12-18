package screen

import (
	"bytes"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
)

// rail is the decorator of a flow: a bar in the first column, and the glyph
// of a status line in its place.
var rail = Decorator{
	Prefix: "│  ",
	Mark:   func(mark string) string { return strings.TrimSpace(mark) + "  " },
}

func TestDecoratedOutput(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 20)
		w := NewWriter(v, v.config())

		// Without a decorator a mark is the start of the first line and the
		// indent of the others.
		if err := w.WriteEntry(Content{Mark: "✔ ", Text: "plain status\nits detail"}); err != nil {
			t.Fatal(err)
		}

		if err := w.WriteEntry(Text("┌  capture")); err != nil {
			t.Fatal(err)
		}

		pop := w.Push(rail)

		if got, want := w.Width(), 27; got != want {
			t.Errorf("Width under the rail = %d; want %d", got, want)
		}

		fmt.Fprintln(w, "Packets")
		fmt.Fprintln(w)
		fmt.Fprint(w, "two lines\nin one write\n")

		if err := w.WriteEntry(Content{Mark: "✔ ", Text: "3 packets captured\nsecond line"}); err != nil {
			t.Fatal(err)
		}

		// An unfinished line shows at once, and the rest of it wraps where
		// the whole line would behind the rail.
		fmt.Fprint(w, "this line arrives in pieces ")
		fmt.Fprint(w, "and is longer than the terminal\n")

		pop()
		pop()

		if got, want := w.Width(), 30; got != want {
			t.Errorf("Width after pop = %d; want %d", got, want)
		}

		if err := w.WriteEntry(Text("└  Capture finished")); err != nil {
			t.Fatal(err)
		}

		want := strings.Join([]string{
			"✔ plain status",
			"  its detail",
			"┌  capture",
			"│  Packets",
			"│",
			"│  two lines",
			"│  in one write",
			"✔  3 packets captured",
			"│  second line",
			"│  this line arrives in pieces",
			"│   and is longer than the ter",
			"│  minal",
			"└  Capture finished",
		}, "\n")
		if got := v.text(); got != want {
			t.Errorf("text of a flow = %q; want %q", got, want)
		}

		if got := openScreens(); got != 0 {
			t.Errorf("screens with regions or decorators after pop = %d; want 0", got)
		}
	})
}

func TestDecoratedRegion(t *testing.T) {
	for _, cols := range []int{8, 12, 20, 60} {
		t.Run(fmt.Sprintf("cols=%d", cols), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				v := newVT(cols, 60)
				w := NewWriter(v, v.config())

				// decorated returns the rows the terminal shows for an
				// entry behind the rail.
				decorated := func(mark, text string) []string {
					var rows []string

					for i, line := range strings.Split(text, "\n") {
						for j, piece := range wrapPieces(line, cols-3) {
							prefix := "│  "
							if i == 0 && j == 0 && mark != "" {
								prefix = strings.TrimSpace(mark) + "  "
							}

							rows = append(rows, strings.TrimRight(prefix+piece, " "))
						}
					}

					return rows
				}

				fmt.Fprintln(w, "┌  start")

				pop := w.Push(rail)
				defer pop()

				r := w.Open(Options{})
				defer r.Erase()

				scrollback := make([]string, 0, 16)
				scrollback = append(scrollback, "┌  start")
				text := "Downloading the packages takes a while\n\nplease wait"

				for n := len(text); n > 0; n -= 5 {
					r.Set(Content{Mark: "⠋ ", Text: text[:n]})
					synctest.Sleep(DefaultFrameInterval)

					want := strings.Join(append(append([]string{}, scrollback...), decorated("⠋ ", text[:n])...), "\n")
					if got := v.text(); got != want {
						t.Errorf("text with a region of %d bytes = %q; want %q", n, got, want)

						return
					}
				}

				r.Set(Content{Mark: "⠙ ", Text: text})
				synctest.Sleep(DefaultFrameInterval)

				fmt.Fprintln(w, "a log line that does not fit into one row of the terminal")

				scrollback = append(scrollback, decorated("", "a log line that does not fit into one row of the terminal")...)

				want := strings.Join(append(append([]string{}, scrollback...), decorated("⠙ ", text)...), "\n")
				if got := v.text(); got != want {
					t.Errorf("text after a write above the region = %q; want %q", got, want)
				}

				r.Finish(Content{Mark: "✔ ", Text: "Downloaded the packages\nin no time"})

				scrollback = append(scrollback, decorated("✔ ", "Downloaded the packages\nin no time")...)
				if got, want := v.text(), strings.Join(scrollback, "\n"); got != want {
					t.Errorf("text after Finish = %q; want %q", got, want)
				}
			})
		})
	}
}

func TestPushAndPopWithOpenRegion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(20, 10)
		w := NewWriter(v, v.config())

		var (
			mu     sync.Mutex
			widths []int
		)

		fixed := w.Open(Options{})
		fixed.Set(Content{Mark: "⠋ ", Text: "spinner\nsecond line"})

		view := w.Open(Options{})
		view.SetFunc(func(size Size) Content {
			mu.Lock()
			defer mu.Unlock()

			widths = append(widths, size.Cols)

			return Text(strings.Repeat("=", size.Cols))
		})
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "⠋ spinner\n  second line\n===================="; got != want {
			t.Errorf("text before Push = %q; want %q", got, want)
		}

		// The flow starts around the open regions.
		fmt.Fprintln(w, "┌  flow")

		pop := w.Push(rail)

		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "┌  flow\n⠋  spinner\n│  second line\n│  ================="; got != want {
			t.Errorf("text after Push = %q; want %q", got, want)
		}

		// A second decorator nests inside the first. It has no Mark, so the
		// mark stays behind its prefix.
		popInner := w.Push(Decorator{Prefix: "> "})

		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "┌  flow\n│  > ⠋ spinner\n│  >   second line\n│  > ==============="; got != want {
			t.Errorf("text after a nested Push = %q; want %q", got, want)
		}

		fmt.Fprintln(w, "nested line")

		// The outer decorator goes first; any order works.
		pop()
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "┌  flow\n│  > nested line\n> ⠋ spinner\n>   second line\n> =================="; got != want {
			t.Errorf("text after popping the outer decorator = %q; want %q", got, want)
		}

		popInner()
		fmt.Fprintln(w, "└  end")
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "┌  flow\n│  > nested line\n└  end\n⠋ spinner\n  second line\n===================="; got != want {
			t.Errorf("text after popping both decorators = %q; want %q", got, want)
		}

		mu.Lock()
		got := fmt.Sprint(widths)
		mu.Unlock()

		if want := "[20 17 15 18 20]"; got != want {
			t.Errorf("widths the view was called with = %s; want %s", got, want)
		}

		fixed.Erase()
		view.Erase()

		if got := openScreens(); got != 0 {
			t.Errorf("screens with regions or decorators = %d; want 0", got)
		}
	})
}

func TestDecoratedTallContent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(12, 5)
		w := NewWriter(v, v.config())

		pop := w.Push(rail)
		defer pop()

		r := w.Open(Options{})
		r.Set(Content{Mark: "⠋ ", Text: "one\ntwo\nthree\nfour\nfive\nsix"})

		// The marker wraps behind the rail and takes two of the five rows.
		if got, want := v.text(), "⠋  one\n│  two\n│  three\n│  ... 3 mor\n│  e lines"; got != want {
			t.Errorf("text of a tall region under a decorator = %q; want %q", got, want)
		}

		r.Finish(Content{Mark: "✔ ", Text: "done"})

		if got, want := v.text(), "✔  done"; got != want {
			t.Errorf("text after Finish = %q; want %q", got, want)
		}
	})
}

// A decorator belongs to the terminal: the second stream joins the rail,
// another terminal does not.
func TestDecoratorSharedScreen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 10)
		stdout := NewWriter(v, v.config())
		stderr := NewWriter(alias{v}, v.config())

		elsewhere := newVT(30, 10)
		other := NewWriter(elsewhere, elsewhere.config())

		pop := stdout.Push(rail)

		fmt.Fprintln(stdout, "step")
		fmt.Fprintln(stderr, "warning")
		fmt.Fprintln(other, "unrelated")

		if got, want := stderr.Width(), 27; got != want {
			t.Errorf("Width of the second stream under the rail = %d; want %d", got, want)
		}

		if got, want := other.Width(), 30; got != want {
			t.Errorf("Width of another terminal = %d; want %d", got, want)
		}

		pop()

		if got, want := v.text(), "│  step\n│  warning"; got != want {
			t.Errorf("text of both streams under the rail = %q; want %q", got, want)
		}

		if got, want := elsewhere.text(), "unrelated"; got != want {
			t.Errorf("text of the other terminal = %q; want %q", got, want)
		}
	})
}

func TestDecoratedStaticMode(t *testing.T) {
	styled := Decorator{
		Prefix: "\x1b[90m|\x1b[0m ",
		Mark:   func(mark string) string { return "\x1b[32m" + strings.TrimSpace(mark) + "\x1b[0m " },
	}

	tests := []struct {
		name string
		cols int
		deco Decorator

		// run writes to a buffer, so it drops the errors of WriteEntry.
		run  func(w *Writer)
		want string
	}{
		{
			name: "output and entries",
			deco: rail,
			run: func(w *Writer) {
				fmt.Fprintln(w, "Packets")
				fmt.Fprint(w, "\n")
				_ = w.WriteEntry(Content{Mark: "✔ ", Text: "3 packets captured\ndetails"})
				_ = w.WriteEntry(Text(""))
			},
			want: "│  Packets\n│\n✔  3 packets captured\n│  details\n│\n",
		},
		{
			name: "unknown width does not wrap",
			deco: rail,
			run: func(w *Writer) {
				fmt.Fprintln(w, strings.Repeat("long ", 30))
			},
			want: "│  " + strings.Repeat("long ", 30) + "\n",
		},
		{
			name: "known width wraps behind the prefix",
			cols: 10,
			deco: rail,
			run: func(w *Writer) {
				fmt.Fprintln(w, "0123456789abcdef")
				_ = w.WriteEntry(Content{Mark: "✔ ", Text: "0123456789"})
			},
			want: "│  0123456\n│  789abcd\n│  ef\n✔  0123456\n│  789\n",
		},
		{
			name: "region lines",
			deco: rail,
			run: func(w *Writer) {
				r := w.Open(Options{Announce: true})
				r.Set(Content{Mark: "⠋ ", Text: "Capturing\nframe detail"})
				r.Set(Content{Mark: "⠙ ", Text: "Capturing more"})
				fmt.Fprintln(w, "log")
				r.Finish(Content{Mark: "✔ ", Text: "Captured"})

				silent := w.Open(Options{Announce: true})
				silent.SetFunc(func(size Size) Content { return Text(fmt.Sprintf("width %d", size.Cols)) })
				silent.Erase()
			},
			want: "⠋  Capturing\n│  log\n✔  Captured\n│  width 0\n",
		},
		{
			name: "unfinished lines show at once",
			deco: rail,
			run: func(w *Writer) {
				fmt.Fprint(w, "one ")
				fmt.Fprint(w, "line\nnext ")
				_ = w.WriteEntry(Text("entry"))
				fmt.Fprint(w, "tail")
			},
			// The decorator is popped after run: the tail leaves with the
			// prefix and without a newline.
			want: "│  one line\n│  next \n│  entry\n│  tail",
		},
		{
			name: "styled prefixes pass unchanged",
			cols: 12,
			deco: styled,
			run: func(w *Writer) {
				fmt.Fprintln(w, "0123456789ab")
				_ = w.WriteEntry(Content{Mark: "v ", Text: "done"})
			},
			want: "\x1b[90m|\x1b[0m 0123456789\n\x1b[90m|\x1b[0m ab\n\x1b[32mv\x1b[0m done\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer

			w := NewWriter(&buf, Config{
				Size:  func() (int, int) { return tt.cols, 0 },
				Wrap:  testWrap,
				Width: testWidth,
			})

			fmt.Fprint(w, "before")

			pop := w.Push(tt.deco)
			tt.run(w)
			pop()

			want := "before\n" + tt.want
			if got := buf.String(); got != want {
				t.Errorf("static output under a decorator = %q; want %q", got, want)
			}

			plain := strings.ReplaceAll(strings.ReplaceAll(buf.String(), tt.deco.Prefix, ""), "\x1b[32mv\x1b[0m ", "")
			if strings.ContainsRune(plain, 0x1b) {
				t.Errorf("static output %q contains escape bytes that are not part of the prefixes", buf.String())
			}

			if got := openScreens(); got != 0 {
				t.Errorf("screens with regions or decorators = %d; want 0", got)
			}
		})
	}
}

// Every operation at once, from many goroutines. The race detector and the
// state at the end are the checks; the rows depend on the interleaving.
func TestConcurrentOperations(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 12)
		stdout := NewWriter(v, v.config())
		stderr := NewWriter(alias{v}, v.config())

		var wg sync.WaitGroup

		for g := range 6 {
			wg.Go(func() {
				for i := range 30 {
					w := stdout
					if (g+i)%3 == 0 {
						w = stderr
					}

					switch i % 5 {
					case 0:
						fmt.Fprintf(w, "line %d of %d\n", i, g)
					case 1:
						fmt.Fprintf(w, "half %d ", i)
					case 2:
						if err := w.WriteEntry(Content{Mark: "* ", Text: "entry\nwith two lines"}); err != nil {
							t.Errorf("WriteEntry: error = %v; want <nil>", err)
						}

					case 3:
						pop := w.Push(rail)
						_ = w.Width()

						pop()

					case 4:
						r := w.Open(Options{OnInterrupt: func() {}})
						r.Set(Content{Mark: "⠋ ", Text: "working"})
						r.SetFunc(func(size Size) Content { return Text(strings.Repeat("=", size.Cols)) })
						r.Refresh()

						if i%2 == 0 {
							r.Finish(Content{Mark: "✔ ", Text: "done"})
						} else {
							r.Erase()
						}
					}
				}
			})
		}

		wg.Wait()

		if v.cursorHidden() {
			t.Error("cursor is hidden after all regions closed; want visible")
		}

		if watching() {
			t.Error("a signal handler is still installed after all regions closed")
		}

		if got := openScreens(); got != 0 {
			t.Errorf("screens with regions or decorators = %d; want 0", got)
		}

		// A line written now must come out complete, below everything else.
		fmt.Fprintln(stdout)
		fmt.Fprintln(stdout, "the end")

		if got := v.text(); !strings.HasSuffix(got, "\nthe end") {
			t.Errorf("text ends with %q; want a last row %q", got[max(len(got)-40, 0):], "the end")
		}
	})
}

// Prefixes that are wider than the terminal leave one cell for the text, so
// that output still gets through.
func TestPrefixWiderThanTerminal(t *testing.T) {
	var (
		buf    bytes.Buffer
		widths []int
	)

	w := NewWriter(&buf, Config{
		Size:  func() (int, int) { return 3, 0 },
		Width: testWidth,
		Wrap: func(line string, cols int) string {
			widths = append(widths, cols)

			return testWrap(line, max(cols, 1))
		},
	})

	pop := w.Push(Decorator{Prefix: "#### "})

	if got := w.Width(); got != 1 {
		t.Errorf("Width with a prefix of five cells on a terminal of three = %d; want 1", got)
	}

	fmt.Fprintln(w, "ab")
	pop()

	if got, want := buf.String(), "#### a\n#### b\n"; got != want {
		t.Errorf("output = %q; want %q", got, want)
	}

	if want := []int{1}; !slices.Equal(widths, want) {
		t.Errorf("widths that the lines were wrapped to = %v; want %v", widths, want)
	}
}

// An empty line of styled content is as empty as any other: it shows the
// prefix without the spaces at its end, and no sequence.
func TestEmptyLineInStyledContent(t *testing.T) {
	var buf bytes.Buffer

	w := NewWriter(&buf, Config{
		Size:  func() (int, int) { return 20, 0 },
		Wrap:  testWrap,
		Width: testWidth,
	})

	pop := w.Push(Decorator{Prefix: "| "})
	defer pop()

	if err := w.WriteEntry(Text("\x1b[1mone\n\nthree")); err != nil {
		t.Fatal(err)
	}

	if got, want := buf.String(), "| \x1b[1mone\x1b[0m\n|\n| \x1b[1mthree\x1b[0m\n"; got != want {
		t.Errorf("output = %q; want %q", got, want)
	}
}

// An unfinished line under a decorator shows with its prefix, below
// whatever the terminal showed last, and what follows the pop goes on
// behind it.
func TestPopLeavesUnfinishedLine(t *testing.T) {
	var buf bytes.Buffer

	w := NewWriter(&buf, Config{
		Size:  func() (int, int) { return 20, 0 },
		Wrap:  testWrap,
		Width: testWidth,
	})

	fmt.Fprint(w, "before")

	pop := w.Push(Decorator{Prefix: "| "})

	fmt.Fprint(w, "held")
	pop()
	fmt.Fprintln(w, " and more")

	if got, want := buf.String(), "before\n| held and more\n"; got != want {
		t.Errorf("output = %q; want %q", got, want)
	}

	// At the start of a line there is nothing to get below.
	buf.Reset()

	pop = w.Push(Decorator{Prefix: "| "})

	fmt.Fprint(w, "held")
	pop()
	fmt.Fprintln(w)

	if got, want := buf.String(), "| held\n"; got != want {
		t.Errorf("output at the start of a line = %q; want %q", got, want)
	}
}

// Calling pop a second time does nothing, and in particular does not make
// the screen forget that something is open on it.
func TestPopTwice(t *testing.T) {
	recordRaise(t)

	synctest.Test(t, func(t *testing.T) {
		v := newVT(20, 8)
		w := NewWriter(v, v.config())

		pop := w.Push(Decorator{Prefix: "| "})
		pop()
		pop()

		if got := openScreens(); got != 0 {
			t.Errorf("screens with regions or decorators after pop = %d; want 0", got)
		}

		r := w.Open(Options{})
		r.Set(Text("spin"))

		if got := openScreens(); got != 1 {
			t.Errorf("screens with regions or decorators with a region open = %d; want 1", got)
		}

		// Restore finds the screen only if it is known to hold something.
		Restore()

		if !isDone(r) || v.cursorHidden() {
			t.Errorf("after Restore: region closed = %v, cursor hidden = %v; want true, false", isDone(r), v.cursorHidden())
		}
	})
}

// A signal reaches the decorators after the regions, the decorator pushed
// last first, also when no region is open; a terminal that echoed ^C gets
// it cleared first.
func TestDecoratorInterrupt(t *testing.T) {
	raised := recordRaise(t)

	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 8)
		w := NewWriter(v, v.config())

		var calls []string

		var popOuter, popInner func()

		popOuter = w.Push(Decorator{Prefix: "| ", OnInterrupt: func() {
			calls = append(calls, "outer")

			popOuter()
			fmt.Fprintln(w, "outer closed")
		}})

		if !watching() {
			t.Error("no signal handler is installed while a decorator with OnInterrupt is pushed")
		}

		popInner = w.Push(Decorator{Prefix: "> ", OnInterrupt: func() {
			calls = append(calls, "inner")

			popInner()
			fmt.Fprintln(w, "inner closed")
		}})

		fmt.Fprintln(w, "line")

		// What the terminal echoes for Ctrl+C, unknown to the screen.
		if _, err := v.Write([]byte("^C")); err != nil {
			t.Fatal(err)
		}

		Interrupt(os.Interrupt)

		if want := []string{"inner", "outer"}; !slices.Equal(calls, want) {
			t.Errorf("OnInterrupt calls = %v; want %v", calls, want)
		}

		if got, want := raised(), []os.Signal{os.Interrupt}; !slices.Equal(got, want) {
			t.Errorf("signals passed on = %v; want %v", got, want)
		}

		if got, want := v.text(), "| > line\n| inner closed\nouter closed"; got != want {
			t.Errorf("text after the signal = %q; want %q", got, want)
		}

		if watching() || openScreens() != 0 {
			t.Errorf("after the signal: handler installed %t, screens held %d; want false, 0", watching(), openScreens())
		}

		// A decorator without OnInterrupt installs no handler.
		pop := w.Push(Decorator{Prefix: "| "})
		defer pop()

		if watching() {
			t.Error("a decorator without OnInterrupt installed a signal handler")
		}
	})
}

// The region callbacks run before those of the decorators, so a live line
// ends inside the rail that the decorator then closes.
func TestDecoratorInterruptAfterRegions(t *testing.T) {
	recordRaise(t)

	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 8)
		w := NewWriter(v, v.config())

		var calls []string

		var pop func()

		pop = w.Push(Decorator{Prefix: "| ", OnInterrupt: func() {
			calls = append(calls, "decorator")

			pop()
			fmt.Fprintln(w, "closed")
		}})

		var r *Region

		r = w.Open(Options{OnInterrupt: func() {
			calls = append(calls, "region")

			r.Finish(Text("interrupted"))
		}})
		r.Set(Text("working"))
		synctest.Sleep(DefaultFrameInterval)

		Interrupt(os.Interrupt)

		if want := []string{"region", "decorator"}; !slices.Equal(calls, want) {
			t.Errorf("OnInterrupt calls = %v; want %v", calls, want)
		}

		if got, want := v.text(), "| interrupted\nclosed"; got != want {
			t.Errorf("text after the signal = %q; want %q", got, want)
		}
	})
}

// Push and pop leave the views to the next frame, so a caller may hold a
// lock that a view takes.
func TestPushRunsNoView(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 8)
		w := NewWriter(v, v.config())

		var (
			mu    sync.Mutex
			inner bool
			cols  []int
		)

		r := w.Open(Options{})
		r.SetFunc(func(size Size) Content {
			if !mu.TryLock() {
				inner = true

				return Text("blocked")
			}
			defer mu.Unlock()

			cols = append(cols, size.Cols)

			return Text("view")
		})
		synctest.Sleep(DefaultFrameInterval)

		mu.Lock()
		pop := w.Push(Decorator{Prefix: "| "})
		mu.Unlock()

		synctest.Sleep(DefaultFrameInterval)

		mu.Lock()
		pop()
		mu.Unlock()

		synctest.Sleep(DefaultFrameInterval)
		r.Erase()

		if inner {
			t.Error("Push or pop ran a view on the goroutine of the caller")
		}

		if want := []int{30, 28, 30}; !slices.Equal(cols, want) {
			t.Errorf("widths the view saw = %v; want %v", cols, want)
		}
	})
}

// An unfinished line under a decorator shows at once, and what continues
// it breaks where the whole line would.
func TestUnfinishedLineUnderDecorator(t *testing.T) {
	tests := []struct {
		name   string
		writes []string
		want   string
	}{
		{"one write", []string{"one two three four\n"}, "| one two th\n| ree four\n"},
		{"in pieces", []string{"one ", "two th", "ree four\n"}, "| one two th\n| ree four\n"},
		{"a piece that fills the row", []string{"one two th", "ree", " four\n"}, "| one two th\n| ree four\n"},
		{"unfinished", []string{"one ", "two"}, "| one two"},
		{"styled pieces", []string{"\x1b[1mone ", "two\x1b[0m\n"}, "| \x1b[1mone \x1b[0m\x1b[1m\x1b[0m\x1b[1mtwo\x1b[0m\n"},
		{"a sequence in pieces", []string{"one \x1b[", "1mtwo\x1b[0m\n"}, "| one \x1b[1mtwo\x1b[0m\n"},
		{"a character in pieces", []string{"one \xe7\x95", "\x8c\n"}, "| one 界\n"},
		{"a sequence and then the pop", []string{"one \x1b["}, "| one "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer

			w := NewWriter(&buf, Config{
				Size:  func() (int, int) { return 12, 0 },
				Wrap:  testWrap,
				Width: testWidth,
			})

			pop := w.Push(Decorator{Prefix: "| "})
			defer pop()

			for _, s := range tt.writes {
				fmt.Fprint(w, s)
			}

			// The decorator is still pushed: nothing waits for it.
			if got := buf.String(); got != tt.want {
				t.Errorf("output of %q = %q; want %q", tt.writes, got, tt.want)
			}
		})
	}
}

// column is the decorator of an inset: a column of 10 cells in the middle
// of the terminal.
var column = Decorator{
	Margins: func(cols int) (left, right int) {
		free := max(cols-10, 0)

		return free / 2, free - free/2
	},
}

func TestMargins(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(20, 10)
		w := NewWriter(v, v.config())

		pop := w.Push(column)
		defer pop()

		if got, want := w.Width(), 10; got != want {
			t.Errorf("Width in the column = %d; want %d", got, want)
		}

		// Lines start at the column and wrap at its right edge, an empty
		// line stays empty, and a mark goes behind the left margin.
		fmt.Fprintln(w, "abc")
		fmt.Fprintln(w)
		fmt.Fprintln(w, "abcdefghijklmno")

		if err := w.WriteEntry(Content{Mark: "✔ ", Text: "done"}); err != nil {
			t.Fatal(err)
		}

		r := w.Open(Options{})
		r.Set(Content{Mark: "⠋ ", Text: "spinner", Cursor: &Cell{Col: 0}})
		synctest.Sleep(DefaultFrameInterval)

		want := strings.Join([]string{
			"     abc",
			"",
			"     abcdefghij",
			"     klmno",
			"     ✔ done",
			"     ⠋ spinner",
		}, "\n")
		if got := v.text(); got != want {
			t.Errorf("text in the column = %q; want %q", got, want)
		}

		if x, _ := v.cursor(); x != 7 {
			t.Errorf("cursor of the region in column %d; want 7", x)
		}

		// A resize moves what is drawn below the output to the middle of
		// the new width. What scrolled stays where it is.
		v.resize(30, 10)
		synctest.Sleep(resizeSettle + DefaultFrameInterval)

		if got, want := w.Width(), 10; got != want {
			t.Errorf("Width in the column after a resize = %d; want %d", got, want)
		}

		rows := strings.Split(v.text(), "\n")
		if got, want := rows[len(rows)-1], "          ⠋ spinner"; got != want {
			t.Errorf("region after a resize = %q; want %q", got, want)
		}

		r.Erase()
	})
}

func TestMarginsClamped(t *testing.T) {
	tests := []struct {
		name        string
		left, right int
		want        int
	}{
		{name: "too wide", left: 50, right: 50, want: 1},
		{name: "negative", left: -3, right: -1, want: 12},
		{name: "left only", left: 4, right: 0, want: 8},
		{name: "right only", left: 0, right: 4, want: 8},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := newVT(12, 4)
			w := NewWriter(v, Config{Size: v.size, Width: testWidth, Wrap: testWrap})

			pop := w.Push(Decorator{Margins: func(int) (int, int) { return tt.left, tt.right }})
			defer pop()

			if got := w.Width(); got != tt.want {
				t.Errorf("Width with margins %d and %d of 12 columns = %d; want %d", tt.left, tt.right, got, tt.want)
			}
		})
	}
}

func TestMarginsRightWrap(t *testing.T) {
	var buf bytes.Buffer

	w := NewWriter(&buf, Config{Size: func() (int, int) { return 12, 4 }, Width: testWidth, Wrap: testWrap})

	pop := w.Push(Decorator{Margins: func(int) (int, int) { return 0, 6 }})
	defer pop()

	fmt.Fprintln(w, "abcdefghij")

	if got, want := buf.String(), "abcdef\nghij\n"; got != want {
		t.Errorf("line in a column with a right margin = %q; want %q", got, want)
	}
}

func TestMarginsUnknownWidth(t *testing.T) {
	var buf bytes.Buffer

	w := NewWriter(&buf, Config{Width: testWidth, Wrap: testWrap})

	pop := w.Push(column)
	defer pop()

	fmt.Fprintln(w, "no margin where the width is unknown")

	if got, want := buf.String(), "no margin where the width is unknown\n"; got != want {
		t.Errorf("output of unknown width = %q; want %q", got, want)
	}
}

func TestMarginsWithRail(t *testing.T) {
	tests := []struct {
		name  string
		decos []Decorator
		want  string
	}{
		{
			name:  "rail inside the column",
			decos: []Decorator{column, rail},
			want:  "     │  text\n     ✔  done",
		},
		{
			name:  "column inside the rail",
			decos: []Decorator{rail, column},
			want:  "│     text\n│     ✔ done",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				v := newVT(20, 6)
				w := NewWriter(v, v.config())

				for _, d := range tt.decos {
					defer w.Push(d)()
				}

				fmt.Fprintln(w, "text")

				if err := w.WriteEntry(Content{Mark: "✔ ", Text: "done"}); err != nil {
					t.Fatal(err)
				}

				if got := v.text(); got != tt.want {
					t.Errorf("text = %q; want %q", got, tt.want)
				}
			})
		})
	}
}
