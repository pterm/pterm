package screen

import (
	"bytes"
	"fmt"
	"os"
	"testing"
	"testing/synctest"
)

func TestStaticMode(t *testing.T) {
	tests := []struct {
		name string
		run  func(w *Writer)
		want string
	}{
		{
			name: "writes pass unchanged",
			run: func(w *Writer) {
				fmt.Fprint(w, "one\ntwo")
				fmt.Fprint(w, " and a half\r\n")
				fmt.Fprint(w, "")
			},
			want: "one\ntwo and a half\r\n",
		},
		{
			name: "only the final content of a region",
			run: func(w *Writer) {
				r := w.Open(Options{})
				r.Set(Text("frame 1"))
				r.Set(Text("frame 2"))
				r.SetFunc(func(Size) Content { return Text("frame 3") })
				r.Refresh()
				r.Finish(Text("done"))
			},
			want: "done\n",
		},
		{
			name: "announced region",
			run: func(w *Writer) {
				r := w.Open(Options{Announce: true})
				r.Set(Text(""))
				r.Set(Text("Installing\ndetails"))
				r.Set(Text("Installing more"))
				r.Finish(Text("Installed\n"))
			},
			want: "Installing\nInstalled\n",
		},
		{
			name: "announced view",
			run: func(w *Writer) {
				r := w.Open(Options{Announce: true})
				r.SetFunc(func(size Size) Content { return Text(fmt.Sprintf("width %d\nmore", size.Cols)) })
				r.SetFunc(func(Size) Content { return Text("never shown") })
				r.Finish(Text("done"))
			},
			want: "width 0\ndone\n",
		},
		{
			name: "erased region",
			run: func(w *Writer) {
				r := w.Open(Options{Announce: true})
				r.Erase()
				r.Set(Text("late"))
				r.Finish(Text("late"))

				r = w.Open(Options{})
				r.Set(Text("silent"))
				r.Erase()
			},
			want: "",
		},
		{
			name: "region lines start on a fresh line",
			run: func(w *Writer) {
				fmt.Fprint(w, "Loading ")

				r := w.Open(Options{Announce: true})
				r.Set(Text("spinner"))
				fmt.Fprint(w, "between")
				r.Finish(Text("final"))
				fmt.Fprintln(w, "after")
			},
			want: "Loading \nspinner\nbetween\nfinal\nafter\n",
		},
		{
			name: "several regions and writes",
			run: func(w *Writer) {
				a := w.Open(Options{Announce: true})
				b := w.Open(Options{Announce: true})
				b.Set(Text("b starts"))
				a.Set(Text("a starts"))
				fmt.Fprintln(w, "log")
				b.Finish(Text("b done\nwith two lines"))
				a.Finish(Text(""))
			},
			want: "b starts\na starts\nlog\nb done\nwith two lines\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer

			tt.run(NewWriter(&buf, Config{Size: func() (int, int) { return 0, 0 }}))

			if got := buf.String(); got != tt.want {
				t.Errorf("static output = %q; want %q", got, tt.want)
			}

			if bytes.ContainsRune(buf.Bytes(), 0x1b) {
				t.Errorf("static output %q contains an escape byte", buf.String())
			}

			if got := openScreens(); got != 0 {
				t.Errorf("screens with regions or decorators = %d; want 0", got)
			}
		})
	}
}

// A static writer whose terminal has live regions of another writer must not
// write past them.
func TestStaticRegionOnLiveScreen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		live := NewWriter(v, v.config())

		cfg := v.config()
		cfg.Live = false
		static := NewWriter(alias{v}, cfg)

		spinner := live.Open(Options{})
		spinner.Set(Text("spinning"))

		r := static.Open(Options{Announce: true})
		r.Set(Text("static start"))
		r.Set(Text("static dropped"))
		fmt.Fprintln(static, "static write")
		r.Finish(Text("static done"))

		if got, want := v.text(), "static start\nstatic write\nstatic done\nspinning"; got != want {
			t.Errorf("text with a static region on a live screen = %q; want %q", got, want)
		}

		spinner.Erase()

		// With the live region gone the static writer is on its own again.
		before := v.writeCount()

		r = static.Open(Options{})
		r.Finish(Text("plain"))

		if got, want := string(v.writes[before]), "plain\n"; got != want {
			t.Errorf("bytes of a static region on an idle terminal = %q; want %q", got, want)
		}
	})
}

// Final content without a mark and without text is no content: the region
// leaves nothing behind, as if it had been erased.
func TestFinishWithoutContent(t *testing.T) {
	recordRaise(t)

	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 6)
		w := NewWriter(v, v.config())

		fmt.Fprintln(w, "a")

		r := w.Open(Options{})
		r.Set(Text("x"))
		r.Finish(Content{})

		// A region that shows nothing when a signal closes it leaves
		// nothing either.
		w.Open(Options{})
		Interrupt(os.Interrupt)

		fmt.Fprintln(w, "b")

		// An empty line is content.
		r = w.Open(Options{})
		r.Finish(Text("\n"))

		fmt.Fprintln(w, "c")

		if got, want := v.text(), "a\nb\n\nc"; got != want {
			t.Errorf("text around regions that finished without content = %q; want %q", got, want)
		}
	})
}
