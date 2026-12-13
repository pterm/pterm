package layout

import (
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"strings"
	"testing"

	"github.com/pterm/pterm/internal/vttest"
)

func TestMain(m *testing.M) {
	os.Exit(vttest.VerifyNoLeaks(m))
}

// The tests in this file hold the package against a terminal emulator: what
// the package says about a text must be what a terminal does with it.

// hardText is text that is easy to measure wrong.
var hardText = []struct {
	name string
	s    string
	// loneMarks is set for text with a code point of no width that has no
	// base character in its own cluster. The emulator gives such a code
	// point a cell of its own when it arrives at the right margin, where
	// xterm attaches it to the cell before, so its row count is no
	// reference for this text.
	loneMarks bool
}{
	{name: "ascii", s: "hello world"},
	{name: "combining marks", s: "e\u0301te\u0301 cafe\u0301"},
	{name: "combining stack", s: "a\u0300\u0301\u0302\u0303b o\u031B\u0323"},
	{name: "precomposed", s: "été ñ ü Ω≈ç√ ±½"},
	{name: "cjk", s: "日本語のテキスト"},
	{name: "cjk mixed", s: "a日b本c"},
	{name: "fullwidth and halfwidth", s: "ｆｕｌｌ ﾊﾝｶｸ"},
	{name: "zwj family", s: "👩\u200D👩\u200D👧 family"},
	{name: "zwj family of four", s: "👨\u200D👩\u200D👧\u200D👦"},
	{name: "flags", s: "🇩🇪🇫🇷🇮🇹"},
	{name: "flags and a lone indicator", s: "🇩🇪🇫"},
	{name: "skin tones", s: "👍🏽 👋🏿"},
	{name: "variation selectors", s: "❤\uFE0F ❤\uFE0E ☀\uFE0F"},
	{name: "keycaps", s: "1\uFE0F\u20E3 #\uFE0F\u20E3"},
	{name: "tag flag", s: "🏴\U000E0067\U000E0062\U000E0065\U000E006E\U000E0067\U000E007F"},
	{name: "hangul syllables and jamo", s: "한글 \u1112\u1161\u11AB \u1100\u1161"},
	{name: "lone jamo", s: "\u1100 \u1161 \u11A8"},
	{name: "thai", s: "ภาษาไทย น้ำ"},
	{name: "devanagari", s: "नमस्ते क्षि"},
	{name: "box drawing", s: "╭──╮ █▓▒░"},
	{name: "zero width joiner", s: "a\u200Db"},
	{name: "prepend mark", s: "x\u0600123", loneMarks: true},
	{name: "prepend marks", s: "\u06DD1 \u070Fa", loneMarks: true},
	{name: "zero width space", s: "a\u200Bb", loneMarks: true},
	{name: "soft hyphen", s: "a\u00ADb", loneMarks: true},
	{name: "mark without base", s: "\u0301x", loneMarks: true},
	// Left out: a prepend mark before a wide character, such as U+0600
	// before 日. The emulator takes the width of that cluster from the mark
	// and prints nothing for it.
}

// show writes s to a new terminal of the given size.
func show(t *testing.T, s string, cols, rows int) *vttest.Terminal {
	t.Helper()

	term := vttest.NewTerminal(t, cols, rows)
	if _, err := io.WriteString(term, s); err != nil {
		t.Fatalf("write to the terminal: %v", err)
	}

	return term
}

func TestWidthMatchesTerminal(t *testing.T) {
	var r Ruler

	for _, tt := range hardText {
		t.Run(tt.name, func(t *testing.T) {
			if got, want := r.Width(tt.s), show(t, tt.s, 80, 2).Cursor().X; got != want {
				t.Errorf("Width(%q) = %d; the terminal moves the cursor by %d", tt.s, got, want)
			}
		})
	}
}

func TestRowsMatchTerminal(t *testing.T) {
	var r Ruler

	for _, tt := range hardText {
		if tt.loneMarks {
			continue
		}

		t.Run(tt.name, func(t *testing.T) {
			for width := 1; width <= 14; width++ {
				if got, want := r.Rows(tt.s, width), show(t, tt.s, width, 60).Cursor().Y+1; got != want {
					t.Errorf("Rows(%q, %d) = %d; the terminal uses %d", tt.s, width, got, want)
				}
			}
		})
	}
}

func TestPadMatchesTerminal(t *testing.T) {
	var r Ruler

	for _, tt := range hardText {
		t.Run(tt.name, func(t *testing.T) {
			for width := 1; width <= 14; width++ {
				for _, a := range []Align{Start, Center, End} {
					out := r.Pad(tt.s, width, a)
					if got := show(t, out, 80, 2).Cursor().X; got != width {
						t.Errorf("Pad(%q, %d, %d) = %q; the terminal moves the cursor by %d", tt.s, width, a, out, got)
					}
				}
			}
		})
	}
}

func TestTruncateMatchesTerminal(t *testing.T) {
	var r Ruler

	for _, tt := range hardText {
		t.Run(tt.name, func(t *testing.T) {
			for width := 1; width <= 14; width++ {
				for _, at := range []Align{Start, Center, End} {
					out := r.Truncate(tt.s, width, "…", at)

					got := show(t, out, 80, 2).Cursor().X
					if got > width || got != r.Width(out) {
						t.Errorf("Truncate(%q, %d, …, %d) = %q of width %d; the terminal moves the cursor by %d",
							tt.s, width, at, out, r.Width(out), got)
					}
				}
			}
		})
	}
}

// sgrForms is one sequence for every form of SGR parameter that the style
// tracking tells apart, closers and resets included.
var sgrForms = []string{
	"\x1b[1m", "\x1b[2m", "\x1b[3m", "\x1b[4m", "\x1b[5m", "\x1b[6m", "\x1b[7m", "\x1b[8m", "\x1b[9m", "\x1b[21m",
	"\x1b[22m", "\x1b[23m", "\x1b[24m", "\x1b[25m", "\x1b[27m", "\x1b[28m", "\x1b[29m",
	"\x1b[30m", "\x1b[31m", "\x1b[34m", "\x1b[37m", "\x1b[39m", "\x1b[90m", "\x1b[97m",
	"\x1b[40m", "\x1b[42m", "\x1b[47m", "\x1b[49m", "\x1b[100m", "\x1b[107m",
	"\x1b[38;5;0m", "\x1b[38;5;196m", "\x1b[48;5;21m", "\x1b[38;2;0;0;0m", "\x1b[38;2;10;20;30m", "\x1b[48;2;200;100;0m",
	"\x1b[38:5:99m", "\x1b[38:2::1:2:3m", "\x1b[38:2:4:5:6m", "\x1b[48:5:7m", "\x1b[48:2::7:8:9m",
	"\x1b[4:1m", "\x1b[4:2m", "\x1b[4:3m", "\x1b[4:0m", "\x1b[58;5;3m", "\x1b[58;2;1;2;3m", "\x1b[58:2::4:5:6m", "\x1b[59m",
	"\x1b[m", "\x1b[0m", "\x1b[00m", "\x1b[0;1m", "\x1b[1;0m", "\x1b[1;31m", "\x1b[1;3;4;31;42m", "\x1b[;1m", "\x1b[1;;4m",
	"\x1b[38;5;196;48;5;21;1;4m", "\x1b[38;2;1;2;3;48;2;4;5;6m", "\x1b[22;23;24;39;49m", "\x1b[31;39;32m", "\x1b[01;031m",
	"\x1b[53m", "\x1b[55m", "\x1b[99m",
}

// unbroken is text without a break opportunity that Wrap prefers over the
// right margin, so Wrap has to break it where a terminal does.
var unbroken = []string{
	"abcdefghijklmnopqrstuvwxyz",
	"ABCDEFG",
	"xy",
	"e\u0301a\u0300o\u0302u\u0308i\u0303",
}

// TestWrapMatchesAutowrap prints styled words that are too long for a line
// twice: as they are, which leaves the line breaks to the terminal, and
// wrapped. Both must look the same, with every style and hyperlink on the
// same cells. That only holds when each wrapped line re-opens exactly the
// styles that were active at its start.
func TestWrapMatchesAutowrap(t *testing.T) {
	// Every check is a subtest, so the terminals it opens are closed when
	// it ends. Under the race detector the terminals of all checks together
	// take gigabytes, more than a Windows runner can commit.
	check := func(t *testing.T, s string, width int) {
		t.Helper()

		t.Run(fmt.Sprintf("width %d", width), func(t *testing.T) {
			var r Ruler

			out := r.Wrap(s, width, KeepSpaces)

			want := show(t, s, width, 60).StyledScreen()
			if got := show(t, out, width, 60).StyledScreen(); got != want {
				t.Errorf("Wrap(%q, %d, KeepSpaces) = %q shows as\n%s\nthe terminal wraps the input as\n%s", s, width, out, got, want)
			}

			// A line must not leave anything open: text printed after the
			// wrapped lines has no style.
			screen := show(t, out+"\nZ", width, 60).StyledScreen()
			if last := screen[strings.LastIndexByte(screen, '\n')+1:]; last != "Z" {
				t.Errorf("Wrap(%q, %d, KeepSpaces) = %q leaves a style open: text after it shows as %q", s, width, out, last)
			}
		})
	}

	t.Run("one sequence", func(t *testing.T) {
		for _, seq := range sgrForms {
			for width := 3; width <= 8; width++ {
				check(t, red+"\x1b[4mab"+seq+unbroken[0]+reset, width)
				check(t, seq+unbroken[0], width)
			}
		}
	})

	t.Run("hyperlink", func(t *testing.T) {
		for width := 3; width <= 8; width++ {
			check(t, "ab"+link("https://pterm.sh", "cdefghijkl"+red+"mnopqrstu")+"vwxyz", width)
			check(t, "\x1b]8;id=a;https://pterm.sh\aabcdefghijkl\x1b]8;;https://example.com\x1b\\mnopqrstuvwxyz", width)
		}
	})

	t.Run("random mixes", func(t *testing.T) {
		rng := rand.New(rand.NewPCG(13, 12)) //nolint:gosec // the mixes must be the same on every run, not unpredictable

		links := []string{"\x1b]8;;https://pterm.sh\x1b\\", "\x1b]8;id=1;https://example.com\a", linkClose}

		for range 400 {
			var b strings.Builder

			for range rng.IntN(10) + 3 {
				switch n := rng.IntN(10); {
				case n < 4:
					b.WriteString(sgrForms[rng.IntN(len(sgrForms))])
				case n < 5:
					b.WriteString(links[rng.IntN(len(links))])
				default:
					b.WriteString(unbroken[rng.IntN(len(unbroken))])
				}
			}

			check(t, b.String(), rng.IntN(11)+2)
		}
	})
}

// TestWrapWideMatchesAutowrap does the same with wide characters, which a
// terminal moves to the next row whole when one column is left.
func TestWrapWideMatchesAutowrap(t *testing.T) {
	var r Ruler

	for _, s := range []string{
		"日本語のテキストを折り返す",
		red + "日本語の" + bold + "テキストを" + reset + "折り返す",
		link("https://pterm.sh", "日本語のテキスト") + "を折り返す",
		"\x1b[38;2;1;2;3m日本\x1b[39m語のテキ\x1b[1mストを折り返す",
	} {
		for width := 2; width <= 9; width++ {
			out := r.Wrap(s, width, KeepSpaces)

			want := show(t, s, width, 60).StyledScreen()
			if got := show(t, out, width, 60).StyledScreen(); got != want {
				t.Errorf("Wrap(%q, %d, KeepSpaces) = %q shows as\n%s\nthe terminal wraps the input as\n%s", s, width, out, got, want)
			}
		}
	}
}

// TestGradientMatchesTerminal checks the bounded style state on a text that
// changes its color with every character: every cell keeps its own color
// through wrapping, cutting and padding.
func TestGradientMatchesTerminal(t *testing.T) {
	var r Ruler

	s := gradient(300)

	want := show(t, s, 40, 20).StyledScreen()
	if got := show(t, r.Wrap(s, 40, KeepSpaces), 40, 20).StyledScreen(); got != want {
		t.Errorf("Wrap of a gradient shows as\n%s\nthe terminal wraps it as\n%s", got, want)
	}

	rows := strings.Split(want, "\n")

	cut := r.Truncate(s, 40, "", End)
	if got := show(t, cut, 80, 2).StyledScreen(); got != rows[0] {
		t.Errorf("Truncate of a gradient shows as\n%s\nwant its first 40 cells\n%s", got, rows[0])
	}

	for i, row := range rows {
		line := r.Slice(s, 40*i, 40*i+40)
		if got := show(t, line, 80, 2).StyledScreen(); got != row {
			t.Errorf("Slice(gradient, %d, %d) shows as\n%s\nwant\n%s", 40*i, 40*i+40, got, row)
		}
	}

	if got, want := fmt.Sprint(show(t, r.Pad(s, 50, Center), 80, 2).Cursor().X), "50"; got != want {
		t.Errorf("Pad of a gradient moves the cursor by %s; want %s", got, want)
	}
}
