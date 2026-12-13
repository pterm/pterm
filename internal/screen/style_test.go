package screen

import (
	"bytes"
	"fmt"
	"strings"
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

		fmt.Fprint(w, "red-two\x1b[0m\nplain\n")
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.styled(t), "‹bg=red›red one‹›\n‹bg=red›red-two‹›\nplain\nspinner"; got != want {
			t.Errorf("screen after the write that ends the style = %q; want %q", got, want)
		}

		// An entry is no part of the byte stream and has no style either.
		fmt.Fprint(w, "\x1b[4munder\n")

		if err := w.WriteEntry(Content{Mark: "* ", Text: "entry"}); err != nil {
			t.Fatal(err)
		}

		r.Finish(Text("done"))
		fmt.Fprint(w, "lined\x1b[0m\n")

		want := "‹bg=red›red one‹›\n‹bg=red›red-two‹›\nplain\n‹underline›under‹›\n* entry\ndone\n‹underline›lined‹›"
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

	// open is what puts a terminal into the style behind in, and rest the
	// unfinished sequence at the end of in.
	tests := []struct {
		name string
		in   string
		open string
		rest string
	}{
		{name: "plain text", in: "plain"},
		{name: "one attribute", in: "\x1b[1mbold", open: "\x1b[1m"},
		{name: "attributes add up", in: "\x1b[1m\x1b[31mx", open: "\x1b[1m\x1b[31m"},
		{name: "attributes of one sequence", in: "\x1b[1;31mx", open: "\x1b[1m\x1b[31m"},
		{name: "reset", in: "\x1b[1m\x1b[0m"},
		{name: "reset without number", in: "\x1b[1m\x1b[m"},
		{name: "reset and attribute in one", in: "\x1b[1m\x1b[0;4m", open: "\x1b[4m"},
		{name: "attribute and reset in one", in: "\x1b[1m\x1b[4;0m"},
		{name: "empty parameter", in: "\x1b[1m\x1b[4;m"},
		{name: "color replaces color", in: "\x1b[31m\x1b[1m\x1b[32m", open: "\x1b[1m\x1b[32m"},
		{name: "attribute set twice", in: "\x1b[1m\x1b[4m\x1b[1m", open: "\x1b[4m\x1b[1m"},
		{name: "default color", in: "\x1b[31;44m\x1b[39m", open: "\x1b[44m"},
		{name: "bright colors", in: "\x1b[91;104m", open: "\x1b[91m\x1b[104m"},
		{name: "bright colors end", in: "\x1b[91;104m\x1b[39;49m"},
		{name: "bold and faint end together", in: "\x1b[1;2;3m\x1b[22m", open: "\x1b[3m"},
		{name: "blink ends", in: "\x1b[5;6m\x1b[25m"},
		{name: "underline styles replace each other", in: "\x1b[4m\x1b[21m\x1b[4:3m", open: "\x1b[4:3m"},
		{name: "underline style none", in: "\x1b[4m\x1b[4:0m"},
		{name: "underline color", in: "\x1b[58;5;9m\x1b[4m\x1b[59m", open: "\x1b[4m"},
		{name: "zero inside a 256 color", in: "\x1b[38;5;0m", open: "\x1b[38;5;0m"},
		{name: "zeros inside a true color", in: "\x1b[48;2;0;0;0m", open: "\x1b[48;2;0;0;0m"},
		{name: "attribute after a 256 color", in: "\x1b[38;5;1;4m", open: "\x1b[38;5;1m\x1b[4m"},
		{name: "reset after a true color", in: "\x1b[1m\x1b[38;2;1;2;3;0m"},
		{name: "color with colons", in: "\x1b[38:2::0:0:0m", open: "\x1b[38:2::0:0:0m"},
		{name: "attributes after a color with colons", in: "\x1b[38:5:1;5;7m", open: "\x1b[38:5:1m\x1b[5m\x1b[7m"},
		{name: "color without arguments", in: "\x1b[38;5m", open: "\x1b[38m\x1b[5m"},
		{name: "unknown parameters", in: "\x1b[77;78m\x1b[1m", open: "\x1b[77m\x1b[78m\x1b[1m"},
		{name: "unknown parameter twice", in: "\x1b[77m\x1b[78m\x1b[77m", open: "\x1b[78m\x1b[77m"},
		{
			name: "more unknown parameters than the style keeps",
			in:   "\x1b[1;77;78;79;80;81m",
			open: "\x1b[1m\x1b[78m\x1b[79m\x1b[80m\x1b[81m",
		},
		{name: "parameter too long for a number", in: "\x1b[1234567890123456789012m", open: "\x1b[1234567890123456789012m"},
		{
			// The number is one above what 64 bits hold. It is no bold.
			name: "parameter that overflows into a known one",
			in:   "\x1b[18446744073709551617m\x1b[22m",
			open: "\x1b[18446744073709551617m",
		},
		{name: "other CSI", in: "\x1b[2K\x1b[1A"},
		{name: "private CSI ending in m", in: "\x1b[>4;2m"},
		{name: "hyperlink", in: link + "text", open: link},
		{name: "hyperlink with BEL", in: "\x1b]8;id=1;http://x\atext", open: "\x1b]8;id=1;http://x\a"},
		{name: "closed hyperlink", in: link + "text\x1b]8;;\x1b\\"},
		{name: "other OSC", in: "\x1b]0;title\a"},
		{name: "style inside a hyperlink", in: link + "\x1b[4m", open: link + "\x1b[4m"},
		{name: "reset inside a hyperlink", in: link + "\x1b[4m\x1b[0m", open: link},
		{name: "two byte escapes", in: "\x1b7\x1b(B\x1b[1m", open: "\x1b[1m"},
		{name: "CSI cut off", in: "x\x1b[3", rest: "\x1b[3"},
		{name: "OSC cut off", in: "\x1b]8;;http://exa", rest: "\x1b]8;;http://exa"},
		{name: "OSC cut off inside its end", in: "\x1b]8;;http://x\x1b", rest: "\x1b]8;;http://x\x1b"},
		{name: "ESC at the end", in: "x\x1b", rest: "\x1b"},
		{name: "CSI ended by a line", in: "\x1b[3\n1m"},
		{name: "OSC ended by a line", in: "\x1b]8;;http://x\nmore"},
		{name: "OSC ended by another sequence", in: "\x1b]8;;http://x\x1b[1m", open: "\x1b[1m"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var st style

			rest := st.scan(tt.in)

			if got := st.open(); got != tt.open || rest != tt.rest {
				t.Errorf("scan(%q) leaves open %q, rest %q; want open %q, rest %q", tt.in, got, rest, tt.open, tt.rest)
			}

			if got, want := st.plain(), tt.open == ""; got != want {
				t.Errorf("plain after scan(%q) = %v; want %v", tt.in, got, want)
			}

			// Opening the style again leads to the same style.
			var again style

			again.scan(st.open())

			if got := again.open(); got != tt.open {
				t.Errorf("scan(%q) leaves open %q; want the same", tt.open, got)
			}
		})
	}
}

// A style is as large as the attributes that are set. Output that changes
// its colors for hours must not make every frame longer.
func TestStyleStaysSmall(t *testing.T) {
	var st style

	for i := range 10000 {
		st.scan(fmt.Sprintf("\x1b[%dm\x1b[1m\x1b[38;5;%dmtext\x1b[39m\x1b[%dm", 31+i%7, i%256, 70+i%10))
	}

	if got, want := st.open(), "\x1b[76m\x1b[77m\x1b[78m\x1b[1m\x1b[79m"; got != want {
		t.Errorf("style after ten thousand color changes opens with %q; want %q", got, want)
	}
}

// The style that normal output carries from line to line must not grow with
// the lines, with or without a decorator, and neither the style inside the
// content of a region.
func TestStyleDoesNotGrowWithLines(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 8)
		w := NewWriter(v, withLayout(v.config()))

		pop := w.Push(Decorator{Prefix: "| "})
		defer pop()

		r := w.Open(Options{})
		defer r.Erase()

		fmt.Fprint(w, "\x1b[1m\x1b[31m")

		for range 200 {
			fmt.Fprintln(w, "line")
			synctest.Sleep(DefaultFrameInterval)
		}

		r.Set(Text("\x1b[4m" + strings.Repeat("line\n", 200)))
		synctest.Sleep(DefaultFrameInterval)

		longest := 0
		for _, p := range v.writes {
			longest = max(longest, len(p))
		}

		// Eight rows of thirty cells, with a handful of sequences each.
		if longest > 2000 {
			t.Errorf("longest write for short styled lines = %d bytes; want less than 2000", longest)
		}
	})
}

// The style of a mark ends with the mark, also when the mark does not end
// it: the text behind it and the lines below it are not in that style.
func TestStyleOfMark(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 8)
		w := NewWriter(v, withLayout(v.config()))

		if err := w.WriteEntry(Content{Mark: "\x1b[32m✔ ", Text: "saved\nto disk"}); err != nil {
			t.Fatal(err)
		}

		r := w.Open(Options{})
		r.Set(Content{Mark: "\x1b[31m✘ ", Text: "failed"})

		other := w.Open(Options{})
		other.Set(Text("below"))
		synctest.Sleep(DefaultFrameInterval)

		want := "‹fg=green›✔‹› saved\n  to disk\n‹fg=red›✘‹› failed\nbelow"
		if got := v.styled(t); got != want {
			t.Errorf("screen with marks that leave their style open = %q; want %q", got, want)
		}

		r.Erase()
		other.Erase()
	})
}

// Outside of a live phase an entry interrupts the normal output too, and
// the output goes on in its style afterwards.
func TestStyleAroundEntry(t *testing.T) {
	v := newVT(30, 8)
	w := NewWriter(v, withLayout(v.config()))

	fmt.Fprint(w, "\x1b[4mlined ")

	if err := w.WriteEntry(Text("entry")); err != nil {
		t.Fatal(err)
	}

	fmt.Fprint(w, "on\x1b[0m\n")

	if got, want := v.styled(t), "‹underline›lined ‹›\nentry\n‹underline›on‹›"; got != want {
		t.Errorf("screen with an entry inside styled output = %q; want %q", got, want)
	}
}

// An escape sequence that never ends is not kept forever. What follows the
// part that the screen gave up on is read as new output.
func TestUnfinishedSequenceIsBounded(t *testing.T) {
	var out safeBuffer

	w := NewWriter(&out, Config{})

	fmt.Fprint(w, "\x1b]8;;http://example.com/")

	for range 100 {
		fmt.Fprint(w, strings.Repeat("a", 100))
	}

	s := w.screen()

	s.lock()
	carry := len(s.carry)
	s.unlock()

	if carry > maxCarry {
		t.Errorf("bytes kept of an unfinished sequence = %d; want at most %d", carry, maxCarry)
	}

	fmt.Fprint(w, "\x1b[1mbold")

	s.lock()
	open := s.style.open()
	s.unlock()

	if want := "\x1b[1m"; open != want {
		t.Errorf("style after output behind an endless sequence opens with %q; want %q", open, want)
	}
}

// Colored lines often end their color behind the newline. That starts no
// line: what comes next gets no empty line in front of it, and nothing
// waits for a newline that will not come.
func TestStyleChangeBehindNewline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 10)
		w := NewWriter(v, withLayout(v.config()))

		fmt.Fprint(w, "\x1b[31mred\n\x1b[0m")

		if err := w.WriteEntry(Text("entry")); err != nil {
			t.Fatal(err)
		}

		fmt.Fprint(w, "\x1b[31mred-two\n\x1b[0m")

		r := w.Open(Options{})
		r.Set(Text("spin"))

		fmt.Fprint(w, "\x1b[31mred-three\n\x1b[0m")

		if err := w.WriteEntry(Text("second entry")); err != nil {
			t.Fatal(err)
		}

		// A sequence may arrive in pieces.
		fmt.Fprint(w, "\x1b[4")
		fmt.Fprint(w, "m")
		fmt.Fprint(w, "lined\n\x1b[")
		fmt.Fprint(w, "m")

		r.Finish(Text("done"))
		fmt.Fprintln(w, "plain")

		want := "‹fg=red›red‹›\nentry\n‹fg=red›red-two‹›\n‹fg=red›red-three‹›\nsecond entry\n‹underline›lined‹›\ndone\nplain"
		if got := v.styled(t); got != want {
			t.Errorf("screen = %q; want %q", got, want)
		}
	})
}

// Under a decorator outside of a live phase, the terminal follows a style
// change behind a newline at once: nothing else may be written before the
// program ends.
func TestStyleChangeBehindNewlineUnderDecorator(t *testing.T) {
	var buf bytes.Buffer

	w := NewWriter(&buf, Config{
		Size:  func() (int, int) { return 20, 0 },
		Wrap:  testWrap,
		Width: testWidth,
	})

	pop := w.Push(Decorator{Prefix: "| "})
	defer pop()

	fmt.Fprint(w, "\x1b[31mred\n\x1b[0m")

	if got, want := buf.String(), "| \x1b[31mred\x1b[0m\n\x1b[31m\x1b[0m"; got != want {
		t.Errorf("output after a colored line = %q; want %q", got, want)
	}

	buf.Reset()

	if err := w.WriteEntry(Text("entry")); err != nil {
		t.Fatal(err)
	}

	if got, want := buf.String(), "| entry\n"; got != want {
		t.Errorf("output of the entry behind it = %q; want %q", got, want)
	}
}

// Whether a line has begun is a question of what the terminal shows, and
// sequences show nothing: not behind text, where the line stays begun, and
// not in pieces.
func TestStyleChangeInsideLine(t *testing.T) {
	tests := []struct {
		name   string
		writes []string
		want   string
	}{
		{
			name:   "behind text",
			writes: []string{"abc", "\x1b[1m"},
			want:   "abc\x1b[1m\n\x1b[0mentry\n\x1b[1m",
		},
		{
			name:   "in two writes",
			writes: []string{"\x1b[3", "1m"},
			want:   "\x1b[31m\x1b[0mentry\n\x1b[31m",
		},
		{
			name:   "a hyperlink",
			writes: []string{"\x1b]8;;http://example.com\x1b\\"},
			want:   "\x1b]8;;http://example.com\x1b\\\x1b]8;;\x1b\\entry\n\x1b]8;;http://example.com\x1b\\",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out safeBuffer

			w := NewWriter(&out, Config{})

			for _, s := range tt.writes {
				fmt.Fprint(w, s)
			}

			if err := w.WriteEntry(Text("entry")); err != nil {
				t.Fatal(err)
			}

			if got := out.String(); got != tt.want {
				t.Errorf("output of %q and an entry = %q; want %q", tt.writes, got, tt.want)
			}
		})
	}
}

// Only what changes the style is taken out of an unfinished line. Any other
// sequence is output that the program wants on the terminal.
func TestOtherSequenceWaitsWithItsLine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(30, 8)
		w := NewWriter(v, v.config())

		r := w.Open(Options{})
		defer r.Erase()

		r.Set(Text("spin"))

		fmt.Fprint(w, "\x1b[2K")
		fmt.Fprint(w, "text\r\nmore\n")
		synctest.Sleep(DefaultFrameInterval)

		got := string(bytes.Join(v.writes, nil))

		if want := "\x1b[2Ktext\r\nmore\r\n"; !strings.Contains(got, want) {
			t.Errorf("bytes written = %q; want them to contain %q", got, want)
		}
	})
}
