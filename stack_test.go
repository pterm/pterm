package pterm

import (
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/vttest"
)

func TestStackSnapshots(t *testing.T) {
	snapshot(t, "report", func(out *Output) {
		c := out.Canvas()

		out.Println(NewStack(
			Success.WithOutput(out).Sprint("Deployed api 1.4.2"),
			NewTable(services(c)).WithHeader(true),
			c.Sprint(ToneFaint, "5 services, 1 degraded"),
		).WithGap(1))
	})

	snapshot(t, "centered", func(out *Output) {
		out.Println(NewStack(
			NewTable([][]string{{"Replica", "State"}, {"api-1", "ready"}, {"api-2", "ready"}}).WithHeader(true),
			out.Canvas().Sprint(ToneMuted, "rolled out in 2m 9s"),
		).WithAlign(AlignCenter))
	})
}

func TestStackLayout(t *testing.T) {
	tests := []struct {
		name  string
		stack Stack
		width int
		want  string
	}{
		{"no content", NewStack(), 80, ""},
		{"one operand per line", NewStack("a", "b\nc", 3), 80, "a\nb\nc\n3"},
		{"no blank line between operands by default", NewStack(NewTable([][]string{{"x"}}), "y"), 80, "x\ny"},
		{"a fixed gap", NewStack("a", "b", "c").WithGap(2), 80, "a\n\n\nb\n\n\nc"},
		{"a negative gap is none", NewStack("a", "b").WithGap(-1), 80, "a\nb"},
		{"an empty string is an empty line", NewStack("a", "", "b"), 80, "a\n\nb"},
		{"a Viewer that renders nothing takes no line", NewStack("a", NewTable(nil), "b").WithGap(1), 80, "a\n\nb"},
		{"only Viewers that render nothing", NewStack(NewTable(nil), Stack{}), 80, ""},
		{"a nil pointer is <nil>", NewStack((*Table)(nil), nil), 80, "<nil>\n<nil>"},
		{"an error shows its text", NewStack(errors.New("boom")), 80, "boom"},
		{
			"a value that cannot be content says so", NewStack(NewSpinner("x"), &RunningSpinner{}), 80,
			"%!v(pterm.Spinner is not a Viewer)\n%!v(pterm.RunningSpinner is not a Viewer)",
		},
		{"a string that is too wide wraps", NewStack("one two three four five"), 9, "one two\nthree\nfour five"},
		{"a word that is too wide breaks", NewStack("abcdefghij"), 4, "abcd\nefgh\nij"},
		{"an unknown width wraps nothing", NewStack("one two three four five"), 0, "one two three four five"},
		{"caller text is cleaned", NewStack("a\tb\x1b[2Kc"), 80, "a       bc"},
		{"each operand centered by itself", NewStack("ab", "abcd").WithAlign(AlignCenter), 10, "    ab\n   abcd"},
		{"each operand right-aligned by itself", NewStack("ab", "abcd").WithAlign(AlignRight), 10, "        ab\n      abcd"},
		{"an operand keeps its shape", NewStack("ab\nabcd", "x").WithAlign(AlignCenter), 10, "   ab\n   abcd\n    x"},
		{"a nested stack moves as one block", NewStack(NewStack("ab", "abcd")).WithAlign(AlignCenter), 10, "   ab\n   abcd"},
		{
			"a centered stack in a centered stack moves once",
			NewStack(NewStack("ab", "abcd").WithAlign(AlignCenter)).WithAlign(AlignCenter), 10,
			"    ab\n   abcd",
		},
		{
			"a right-aligned stack in a centered stack keeps its own alignment",
			NewStack(NewStack("ab", "abcd").WithAlign(AlignRight), "x").WithAlign(AlignCenter), 10,
			"     ab\n   abcd\n    x",
		},
		{"centered line by line", NewStack("ab\nabcd").WithAlign(AlignCenter).WithEachLine(true), 10, "    ab\n   abcd"},
		{"right-aligned line by line", NewStack("ab\n\nabcd").WithAlign(AlignRight).WithEachLine(true), 10, "        ab\n\n      abcd"},
		{"an odd space goes to the right", NewStack("ab").WithAlign(AlignCenter), 5, " ab"},
		{"an alignment that is none is ignored", NewStack("ab").WithAlign(AlignRight).WithAlign(Alignment(7)), 6, "    ab"},
		{"an unknown width aligns nothing", NewStack("ab").WithAlign(AlignRight), 0, "ab"},
		{"an own width holds where the canvas has none", NewStack("ab").WithAlign(AlignRight).WithWidth(6), 0, "    ab"},
		{"an own width wraps", NewStack("one two three").WithWidth(7), 0, "one two\nthree"},
		{"an own width never passes the canvas", NewStack("ab").WithAlign(AlignRight).WithWidth(60), 6, "    ab"},
		{"a narrower own width wins", NewStack("ab").WithAlign(AlignRight).WithWidth(4), 60, "  ab"},
		{"a negative own width is none", NewStack("ab").WithAlign(AlignRight).WithWidth(-3), 6, "    ab"},
		{"wide characters count two cells", NewStack("日本").WithAlign(AlignRight), 6, "  日本"},
		{"a table gets the width", NewStack(NewTable([][]string{{"alpha", "beta"}})), 9, "al…   be…"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.stack.View(Canvas{}.WithWidth(tt.width)); got != tt.want {
				t.Errorf("View at width %d:\n%q\nwant:\n%q", tt.width, got, tt.want)
			}
		})
	}
}

// The automatic blank lines of a container: one in front of a section that
// is not the first operand, one behind a header.
func TestBlankAfter(t *testing.T) {
	tests := []struct {
		prev, next any
		want       bool
	}{
		{"a", "b", false},
		{"a", Section{}, true},
		{"a", &Section{}, true},
		{Section{}, "b", false},
		{Header{}, "b", true},
		{&Header{}, Section{}, true},
		{NewTable(nil), Header{}, false},
	}

	for _, tt := range tests {
		if got := blankAfter(tt.prev, tt.next); got != tt.want {
			t.Errorf("blankAfter(%T, %T) = %v; want %v", tt.prev, tt.next, got, tt.want)
		}
	}
}

// Every option returns a copy and leaves the stack it was called on alone.
func TestStackIsImmutable(t *testing.T) {
	content := []any{"ab", "cd"}
	base := NewStack(content...)
	_ = base.WithGap(3).WithAlign(AlignRight).WithEachLine(true).WithWidth(4)

	if got, want := base.View(Canvas{}.WithWidth(10)), "ab\ncd"; got != want {
		t.Errorf("the base stack after options on copies = %q; want %q", got, want)
	}
}

func TestAlignmentString(t *testing.T) {
	tests := map[Alignment]string{AlignLeft: "left", AlignCenter: "center", AlignRight: "right", Alignment(42): "Alignment(42)", Alignment(-1): "Alignment(-1)"}

	for a, want := range tests {
		if got := a.String(); got != want {
			t.Errorf("Alignment(%d).String() = %q; want %q", int(a), got, want)
		}
	}
}

// A stack with an own width is the way to write a file at a fixed width:
// no escape sequences, whatever the content carries, and the width holds.
func TestStackWriteToFile(t *testing.T) {
	var buf strings.Builder

	stack := NewStack(ToneSuccess.Sprint("one two three"), NewTable([][]string{{"four", "five"}})).WithWidth(9)

	if _, err := stack.WriteTo(&buf); err != nil {
		t.Fatalf("WriteTo error = %v; want nil", err)
	}

	want := "one two\nthree\nfo…   fi…\n"
	if buf.String() != want {
		t.Errorf("WriteTo(buffer) wrote:\n%q\nwant:\n%q", buf.String(), want)
	}
}

func FuzzStack(f *testing.F) {
	f.Add("one two three", "日本語のテキスト", 12, 0, false)
	f.Add("\x1b[31mred\x1b[0m and more", "\t\x00\xff", 1, 2, true)
	f.Add("", "a\nb\nc", 0, 1, false)

	f.Fuzz(func(t *testing.T, a, b string, width, align int, eachLine bool) {
		width = min(max(width, 0), 120)
		stack := NewStack(a, b, NewTable([][]string{{a, b}})).
			WithAlign(Alignment(align % 3)).WithEachLine(eachLine)

		for _, c := range fuzzCanvases(width) {
			checkView(t, c, stack.View(c))
		}
	})
}

func TestStackHugeArguments(t *testing.T) {
	for _, n := range hugeArguments {
		for _, width := range []int{0, 80} {
			c := Canvas{}.WithWidth(width)

			bounded(t, fmt.Sprintf("WithGap(%d) at width %d", n, width), func() string {
				return NewStack("a", "b").WithGap(n).View(c)
			})
			bounded(t, fmt.Sprintf("WithWidth(%d) right at width %d", n, width), func() string {
				return NewStack("a", "b").WithWidth(n).WithAlign(AlignRight).View(c)
			})
			bounded(t, fmt.Sprintf("WithWidth(%d) centered by line at width %d", n, width), func() string {
				return NewStack("a", "bc").WithWidth(n).WithAlign(AlignCenter).WithEachLine(true).View(c)
			})
		}
	}

	if got, want := len(NewStack("a", "b").WithGap(math.MaxInt).View(Canvas{})), len("a\n\nb")+sizeCap-1; got != want {
		t.Errorf("NewStack(a, b).WithGap(MaxInt) is %d bytes long; want %d, the gap capped at %d lines", got, want, sizeCap)
	}
}

func TestStackCleansCallerText(t *testing.T) {
	for _, c := range fuzzCanvases(80) {
		checkView(t, c, NewStack(hostileText, NewStack(hostileText)).View(c))
	}
}

// hostileText holds what no caller text may bring into the output: a bell,
// a carriage return, a CSI sequence that erases the screen, an OSC sequence
// that sets the window title, and a C1 control.
const hostileText = "a\ab\rc\x1b[2Jd\x1b]0;title\ae\u009b2Jf"

// hugeArguments are the arguments that every size option is tested with:
// the ends of int, the first negative number and zero.
var hugeArguments = []int{math.MaxInt, math.MinInt, -1, 0}

// bounded calls view and fails the test named name if it panics, does not
// return within a minute, or returns more than 256 MiB of text.
func bounded(t *testing.T, name string, view func() string) {
	t.Helper()

	type result struct {
		out   string
		fault any
	}

	done := make(chan result, 1)

	go func() {
		defer func() {
			if fault := recover(); fault != nil {
				done <- result{fault: fault}
			}
		}()

		done <- result{out: view()}
	}()

	// The timer is a deadline for a hang, not a measurement: a view under
	// test returns in less than a second, but a busy CI runner can stall for
	// more than ten.
	timer := time.NewTimer(time.Minute)
	defer timer.Stop()

	select {
	case r := <-done:
		switch {
		case r.fault != nil:
			t.Errorf("%s panicked: %v", name, r.fault)
		case len(r.out) > 256<<20:
			t.Errorf("%s returned %d bytes; want a bounded rendering", name, len(r.out))
		}

	case <-timer.C:
		t.Fatalf("%s did not return within a minute", name)
	}
}

// fuzzCanvases returns the canvases that the fuzz targets render on, all
// width columns wide: the plain one, true color on the dark theme, 256
// colors on the light theme, and 16 colors with ASCII glyphs.
func fuzzCanvases(width int) []Canvas {
	out := pinned(io.Discard).WithWidth(width)

	return []Canvas{
		Canvas{}.WithWidth(width),
		out.WithColorLevel(color.LevelTrueColor).Canvas(),
		out.WithColorLevel(color.Level256).WithTheme(ThemeLight()).Canvas(),
		out.WithColorLevel(color.Level16).WithGlyphs(GlyphsASCII()).Canvas(),
	}
}

// checkView fails the test if got, the rendering of a printer on c, breaks
// the promise of a [Viewer]: a line wider than c, an escape sequence on a
// canvas without styles, or on any other canvas an escape sequence that
// is not SGR or a hyperlink, is not terminated, or is left open at the end
// of a line.
func checkView(t *testing.T, c Canvas, got string) {
	t.Helper()

	if c.lk().level == color.LevelNone {
		vttest.NoEscapes(t, got)
	} else {
		wellFormed(t, got)
	}

	if width := c.Width(); width > 0 {
		for line := range strings.SplitSeq(got, "\n") {
			if w := c.Cells(line); w > width {
				t.Fatalf("a line of %d cells at width %d: %q", w, width, line)
			}
		}
	}
}

// wellFormed fails the test if s holds a control character other than a
// line break, an escape sequence other than SGR and OSC 8 hyperlinks, an
// escape sequence that is not terminated, or a line that ends with a style
// or a hyperlink still open.
func wellFormed(t *testing.T, s string) {
	t.Helper()

	for n, line := range strings.Split(s, "\n") {
		var (
			open = map[string]bool{}
			link bool
		)

		for i := 0; i < len(line); {
			b := line[i]

			if b != esc {
				if b < 0x20 || b == 0x7f || isC1(line[i:]) {
					t.Fatalf("line %d holds the control character %q at byte %d: %q", n, line[i:i+1], i, line)
				}

				i++

				continue
			}

			seq := line[i : i+sequenceLen(line[i:])]
			i += len(seq)

			switch {
			case strings.HasPrefix(seq, "\x1b[") && strings.HasSuffix(seq, "m") && len(seq) > 2:
				sgrState(open, seq[2:len(seq)-1])
			case strings.HasPrefix(seq, "\x1b]8;") && (strings.HasSuffix(seq, "\x1b\\") || strings.HasSuffix(seq, "\a")):
				uri := strings.TrimSuffix(strings.TrimSuffix(seq, "\a"), "\x1b\\")
				link = !strings.HasSuffix(uri, ";")
			default:
				t.Fatalf("line %d holds the escape sequence %q, which is no SGR or a hyperlink or is not terminated: %q", n, seq, line)
			}
		}

		for attr, on := range open {
			if on {
				t.Fatalf("line %d ends with the SGR attribute %s still set: %q", n, attr, line)
			}
		}

		if link {
			t.Fatalf("line %d ends inside a hyperlink: %q", n, line)
		}
	}
}

// isC1 reports whether s starts with a C1 control character, U+0080 to
// U+009F, written in UTF-8.
func isC1(s string) bool {
	return len(s) >= 2 && s[0] == 0xc2 && s[1] >= 0x80 && s[1] <= 0x9f
}

// sgrState applies the parameters params of one SGR sequence to open, which
// holds whether each group of attributes is set.
func sgrState(open map[string]bool, params string) {
	fields := strings.FieldsFunc(params, func(r rune) bool { return r == ';' })
	if len(fields) == 0 {
		clear(open)

		return
	}

	for i := 0; i < len(fields); i++ {
		head, _, _ := strings.Cut(fields[i], ":")

		code := head
		if n, err := strconv.Atoi(head); err == nil {
			code = strconv.Itoa(n)
		}

		switch code {
		case "0":
			clear(open)
		case "1", "2":
			open["intensity"] = true
		case "22":
			open["intensity"] = false
		case "3":
			open["italic"] = true
		case "23":
			open["italic"] = false
		case "4", "21":
			open["underline"] = true
		case "24":
			open["underline"] = false
		case "5", "6":
			open["blink"] = true
		case "25":
			open["blink"] = false
		case "7":
			open["reverse"] = true
		case "27":
			open["reverse"] = false
		case "8":
			open["hidden"] = true
		case "28":
			open["hidden"] = false
		case "9":
			open["strike"] = true
		case "29":
			open["strike"] = false
		case "39":
			open["foreground"] = false
		case "49":
			open["background"] = false
		case "59":
			open["underline color"] = false
		case "38", "48", "58":
			open[map[string]string{"38": "foreground", "48": "background", "58": "underline color"}[code]] = true

			if strings.Contains(fields[i], ":") {
				continue
			}

			if i+1 < len(fields) && fields[i+1] == "5" {
				i += 2
			} else if i+1 < len(fields) && fields[i+1] == "2" {
				i += 4
			}

		default:
			n, err := strconv.Atoi(code)

			switch {
			case err == nil && isBasicColor(n) && (n < 40 || (n >= 90 && n < 100)):
				open["foreground"] = true
			case err == nil && isBasicColor(n):
				open["background"] = true
			default:
				open["other "+code] = true
			}
		}
	}
}
