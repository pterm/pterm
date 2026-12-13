package screen

import (
	"fmt"
	"testing"
	"testing/synctest"
)

// A style that normal output leaves open belongs to the normal output: it
// continues in the next write, and no region in between takes it.
func TestStyleOfNormalOutput(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 8)
		w := NewWriter(v, withLayout(v.config()))

		r := w.Open(Options{})
		r.Set(Text("spinner"))

		fmt.Fprint(w, "\x1b[41mred one\n")
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.styled(t), "‹bg=red›red one‹›\nspinner"; got != want {
			t.Errorf("screen after a write that leaves a style open = %q; want %q", got, want)
		}

		fmt.Fprint(w, "red two\x1b[0m\nplain\n")
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.styled(t), "‹bg=red›red one‹›\n‹bg=red›red two‹›\nplain\nspinner"; got != want {
			t.Errorf("screen after the write that ends the style = %q; want %q", got, want)
		}

		// An entry is no part of the byte stream and has no style either.
		fmt.Fprint(w, "\x1b[4munder\n")

		if err := w.WriteEntry(Content{Mark: "* ", Text: "entry"}); err != nil {
			t.Fatal(err)
		}

		r.Finish(Text("done"))
		fmt.Fprint(w, "lined\x1b[0m\n")

		want := "‹bg=red›red one‹›\n‹bg=red›red two‹›\nplain\n‹underline›under‹›\n* entry\ndone\n‹underline›lined‹›"
		if got := v.styled(t); got != want {
			t.Errorf("screen after an entry inside styled output = %q; want %q", got, want)
		}
	})
}

// The style may be open before the first region is.
func TestStyleOpenBeforeRegion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 8)
		w := NewWriter(v, withLayout(v.config()))

		// The sequence arrives in two writes.
		fmt.Fprint(w, "\x1b[4")
		fmt.Fprint(w, "1mred\n")

		r := w.Open(Options{})
		r.Set(Text("spinner"))

		if got, want := v.styled(t), "‹bg=red›red‹›\nspinner"; got != want {
			t.Errorf("screen with a region below styled output = %q; want %q", got, want)
		}

		r.Erase()
		fmt.Fprint(w, "still red\x1b[m\n")

		if got, want := v.styled(t), "‹bg=red›red‹›\n‹bg=red›still red‹›"; got != want {
			t.Errorf("screen after the region closed = %q; want %q", got, want)
		}
	})
}

// A region line closes the styles and the hyperlink it opens, and the next
// line of the same content opens them again.
func TestStyleOfRegions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 8)
		w := NewWriter(v, withLayout(v.config()))

		a := w.Open(Options{})
		b := w.Open(Options{})

		a.Set(Text("\x1b[41mregion a\nsecond line"))
		b.Set(Text("region b"))
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.styled(t), "‹bg=red›region a‹›\n‹bg=red›second line‹›\nregion b"; got != want {
			t.Errorf("screen of a region with an open style = %q; want %q", got, want)
		}

		a.Finish(Text("\x1b[41mfinal a"))
		fmt.Fprintln(w, "plain log")
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.styled(t), "‹bg=red›final a‹›\nplain log\nregion b"; got != want {
			t.Errorf("screen after final content with an open style = %q; want %q", got, want)
		}

		b.Set(Text("\x1b]8;;http://example.com\x1b\\link"))
		synctest.Sleep(DefaultFrameInterval)
		fmt.Fprintln(w, "log after link")
		synctest.Sleep(DefaultFrameInterval)

		want := "‹bg=red›final a‹›\nplain log\nlog after link\n‹link=http://example.com›link‹›"
		if got := v.styled(t); got != want {
			t.Errorf("screen of a region with an open hyperlink = %q; want %q", got, want)
		}

		b.Erase()
		fmt.Fprintln(w, "after erase")

		if got, want := v.styled(t), "‹bg=red›final a‹›\nplain log\nlog after link\nafter erase"; got != want {
			t.Errorf("screen after the region with the hyperlink closed = %q; want %q", got, want)
		}
	})
}

// Under a decorator the prefix of every line stays outside the style that
// the output carries from line to line.
func TestStyleUnderDecorator(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(12, 8)
		w := NewWriter(v, withLayout(v.config()))

		pop := w.Push(Decorator{Prefix: "| "})

		fmt.Fprint(w, "\x1b[41mone\ntwo and a wrap\n")
		fmt.Fprint(w, "three\x1b[0m\nfour\n")

		r := w.Open(Options{})
		r.Set(Text("\x1b[41mregion\nline"))
		fmt.Fprint(w, "\x1b[41mfive")
		r.Erase()
		pop()
		fmt.Fprint(w, " six\x1b[0m\n")

		want := "| ‹bg=red›one‹›\n| ‹bg=red›two and a‹›\n| ‹bg=red›wrap‹›\n| ‹bg=red›three‹›\n| four\n| ‹bg=red›five six‹›"
		if got := v.styled(t); got != want {
			t.Errorf("screen of styled output under a decorator = %q; want %q", got, want)
		}
	})
}

func TestStyleScan(t *testing.T) {
	const link = "\x1b]8;;http://example.com\x1b\\"

	tests := []struct {
		name string
		in   string
		want style
		rest string
	}{
		{name: "plain text", in: "plain"},
		{name: "one attribute", in: "\x1b[1mbold", want: style{sgr: "\x1b[1m"}},
		{name: "attributes add up", in: "\x1b[1m\x1b[31mx", want: style{sgr: "\x1b[1m\x1b[31m"}},
		{name: "reset", in: "\x1b[1m\x1b[0m"},
		{name: "reset without number", in: "\x1b[1m\x1b[m"},
		{name: "reset and attribute in one", in: "\x1b[1m\x1b[0;4m", want: style{sgr: "\x1b[0;4m"}},
		{name: "attribute and reset in one", in: "\x1b[1m\x1b[4;0m"},
		{name: "zero inside a 256 color", in: "\x1b[38;5;0m", want: style{sgr: "\x1b[38;5;0m"}},
		{name: "zeros inside a true color", in: "\x1b[48;2;0;0;0m", want: style{sgr: "\x1b[48;2;0;0;0m"}},
		{name: "reset after a true color", in: "\x1b[1m\x1b[38;2;1;2;3;0m"},
		{name: "color with colons", in: "\x1b[38:2::0:0:0m", want: style{sgr: "\x1b[38:2::0:0:0m"}},
		{name: "other CSI", in: "\x1b[2K\x1b[1A"},
		{name: "private CSI ending in m", in: "\x1b[>4;2m"},
		{name: "hyperlink", in: link + "text", want: style{link: link}},
		{name: "hyperlink with BEL", in: "\x1b]8;id=1;http://x\atext", want: style{link: "\x1b]8;id=1;http://x\a"}},
		{name: "closed hyperlink", in: link + "text\x1b]8;;\x1b\\"},
		{name: "other OSC", in: "\x1b]0;title\a"},
		{name: "style inside a hyperlink", in: link + "\x1b[4m", want: style{sgr: "\x1b[4m", link: link}},
		{name: "two byte escapes", in: "\x1b7\x1b(B\x1b[1m", want: style{sgr: "\x1b[1m"}},
		{name: "CSI cut off", in: "x\x1b[3", rest: "\x1b[3"},
		{name: "OSC cut off", in: "\x1b]8;;http://exa", rest: "\x1b]8;;http://exa"},
		{name: "OSC cut off inside its end", in: "\x1b]8;;http://x\x1b", rest: "\x1b]8;;http://x\x1b"},
		{name: "ESC at the end", in: "x\x1b", rest: "\x1b"},
		{name: "CSI ended by a line", in: "\x1b[3\n1m"},
		{name: "OSC ended by a line", in: "\x1b]8;;http://x\nmore"},
		{name: "OSC ended by another sequence", in: "\x1b]8;;http://x\x1b[1m", want: style{sgr: "\x1b[1m"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var st style

			rest := st.scan(tt.in)

			if st != tt.want || rest != tt.rest {
				t.Errorf("scan(%q) = %+v, rest %q; want %+v, rest %q", tt.in, st, rest, tt.want, tt.rest)
			}
		})
	}
}
