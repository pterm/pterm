package pterm

import (
	"io"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/vttest"
)

func TestBigTextSnapshots(t *testing.T) {
	snapshotView(t, "pterm", NewBigText("PTerm"))
	snapshotView(t, "styled", NewBigText("\x1b[38;2;35;206;197mP\x1b[39mTerm"))
	snapshotView(t, "gradient", NewBigText("Deploy").WithGradient(TonePrimary, ToneAccent))
	snapshotView(t, "wrapped", NewBigText("Hello World"))
}

func TestBigTextLayout(t *testing.T) {
	hi := "██   ██  ██\n██   ██  ██\n███████  ██\n██   ██  ██\n██   ██  ██"

	tests := []struct {
		name  string
		text  BigText
		width int
		want  string
	}{
		{"zero big text", BigText{}, 0, ""},
		{"letters two columns apart", NewBigText("HI"), 0, hi},
		{"lower case prints as upper case", NewBigText("hi"), 0, hi},
		{"unknown characters are left out", NewBigText("H~I€"), 0, hi},
		{"wide characters are left out", NewBigText("H日本I"), 0, hi},
		{"a combining mark goes with its letter", NewBigText("H\u0301I"), 0, hi},
		{"only unknown characters", NewBigText("~€日"), 0, ""},
		{"spaces at the ends go", NewBigText("  HI  "), 0, hi},
		{"text is cleaned", NewBigText("H\x1b[2KI\t"), 0, hi},
		{"a line break starts a row of letters", NewBigText("I\nI"), 0, "██\n██\n██\n██\n██\n\n██\n██\n██\n██\n██"},
		{"an empty line has no row", NewBigText("I\n\nI"), 0, "██\n██\n██\n██\n██\n\n██\n██\n██\n██\n██"},
		{"breaks between words", NewBigText("I I"), 5, "██\n██\n██\n██\n██\n\n██\n██\n██\n██\n██"},
		{"breaks between letters of a long word", NewBigText("II"), 5, "██\n██\n██\n██\n██\n\n██\n██\n██\n██\n██"},
		{"a word fits on one line", NewBigText("II"), 6, "██  ██\n██  ██\n██  ██\n██  ██\n██  ██"},
		{"a letter wider than the width is cut", NewBigText("H"), 4, "██\n██\n████\n██\n██"},
		{"an unknown width breaks nothing", NewBigText(strings.Repeat("H", 20)), 0, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.text.View(Canvas{}.WithWidth(tt.width))

			if tt.name == "an unknown width breaks nothing" {
				if lines := strings.Count(got, "\n") + 1; lines != bigHeight {
					t.Errorf("View of 20 letters on an unknown width has %d lines; want %d", lines, bigHeight)
				}

				return
			}

			if got != tt.want {
				t.Errorf("View at width %d:\n%s\nwant:\n%s", tt.width, got, tt.want)
			}
		})
	}

	// ASCII draws a block as # and its halves as the marks that sit high
	// and low in a cell.
	ascii := pinned(io.Discard).WithGlyphs(GlyphsASCII()).Canvas()
	if got, want := NewBigText("I,").View(ascii), "##\n##\n##\n##\n##  .#"; got != want {
		t.Errorf("letters in ASCII = %q; want %q", got, want)
	}

	if got, want := NewBigText("Z").View(ascii), "#######\n    .#'\n  .#'\n.#'\n#######"; got != want {
		t.Errorf("a letter with both halves in ASCII = %q; want %q", got, want)
	}
}

// Every letter of the font is five rows of one width, and the font has
// the characters the documentation promises.
func TestBigFont(t *testing.T) {
	for r, glyph := range bigFont {
		for _, row := range glyph {
			if utf8.RuneCountInString(row) != utf8.RuneCountInString(glyph[0]) || strings.Trim(row, "█▀▄ ") != "" {
				t.Errorf("letter %q has a row %q; want rows of █, ▀, ▄ and spaces as wide as its first", r, row)
			}
		}

		if unicode.IsLower(r) {
			t.Errorf("letter %q is lower case; lower case prints as upper case", r)
		}
	}

	for _, r := range "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789 !?.,:'\"-_+=*#%$@/()[]<>°" {
		if _, ok := bigFont[r]; !ok {
			t.Errorf("the font has no letter %q", r)
		}
	}
}

func TestBigTextColors(t *testing.T) {
	out := pinned(io.Discard)
	truecolor := out.WithColorLevel(color.LevelTrueColor).Canvas()
	sixteen := out.WithColorLevel(color.Level16).Canvas()

	stroke := "██"

	if got, want := NewBigText("I").View(truecolor), truecolor.Sprint(TonePrimary, stroke); !strings.HasPrefix(got, want) {
		t.Errorf("a letter = %q; want it in the primary tone, %q", got, want)
	}

	// A styled character keeps its style; the style ends with it.
	styled := truecolor.Sprint(ToneAccent, "I") + "I"

	got := NewBigText(styled).View(truecolor)
	if want := truecolor.Sprint(ToneAccent, "x")[:len(truecolor.Sprint(ToneAccent, "x"))-len("x\x1b[39m")] + stroke; !strings.HasPrefix(got, want) {
		t.Errorf("a styled letter = %q; want it in its style, %q", got, want)
	}

	if want := truecolor.Sprint(TonePrimary, stroke); !strings.Contains(got, want) {
		t.Errorf("the letter after a styled one = %q; want it in the primary tone, %q", got, want)
	}

	// A gradient runs from the left edge to the right.
	row, _, _ := strings.Cut(NewBigText("II").WithGradient(ToneSuccess, ToneDanger).View(truecolor), "\n")
	if want := truecolor.Sprint(FixedTone(truecolor.toneColor(ToneSuccess)), "█"); !strings.HasPrefix(row, want) {
		t.Errorf("the left edge of a gradient = %q; want the first stop, %q", row, want)
	}

	if want := truecolor.Sprint(FixedTone(truecolor.toneColor(ToneDanger)), "█"); !strings.HasSuffix(row, want) {
		t.Errorf("the right edge of a gradient = %q; want the last stop, %q", row, want)
	}

	// At 16 colors there is nothing between the stops.
	row, _, _ = strings.Cut(NewBigText("II").WithGradient(ToneSuccess, ToneDanger).View(sixteen), "\n")
	if want := sixteen.Sprint(ToneSuccess, "██  ") + sixteen.Sprint(ToneDanger, "██"); row != want {
		t.Errorf("a gradient at 16 colors = %q; want %q", row, want)
	}

	// A gradient replaces the colors of the text.
	if got := NewBigText(styled).WithGradient(ToneSuccess, ToneSuccess).View(sixteen); strings.Contains(got, "36m") {
		t.Errorf("a gradient over styled text = %q; want the colors of the text gone", got)
	}
}

func TestBigTextIsImmutable(t *testing.T) {
	base := NewBigText("Go")
	before := base.String()

	_ = base.WithGradient(ToneDanger, ToneInfo, ToneSuccess)

	if got := base.String(); got != before {
		t.Errorf("an option changed the big text it was called on:\n%s\nwant:\n%s", got, before)
	}
}

func FuzzBigText(f *testing.F) {
	f.Add("PTerm", 80, false)
	f.Add("日本語 \x1b[31mred\x1b[0m e\u0301", 7, true)
	f.Add("\t\n\x00 hello world, how are you", 1, false)
	f.Add("", 0, true)

	f.Fuzz(func(t *testing.T, text string, width int, gradient bool) {
		width = min(max(width, 0), 200)

		b := NewBigText(text)
		if gradient {
			b = b.WithGradient(ToneSuccess, ToneDanger)
		}

		for _, c := range fuzzCanvases(width) {
			checkView(t, c, b.View(c))
		}
	})
}

func TestBigTextCleansCallerText(t *testing.T) {
	for _, c := range fuzzCanvases(80) {
		checkView(t, c, NewBigText(hostileText).View(c))
		checkView(t, c, NewBigText(hostileText).WithGradient(ToneSuccess, ToneDanger).View(c))
	}
}

// The style of a letter is the style of its character as the escape
// sequences before it leave it, never a piece of a sequence: a character
// may occur inside the sequence that styles it.
func TestBigTextStyledLetters(t *testing.T) {
	c := pinned(io.Discard).WithColorLevel(color.LevelTrueColor).Canvas()
	accent := c.Sprint(ToneAccent, "x")
	accentOpen, _, _ := strings.Cut(accent, "x")

	tests := []struct {
		name string
		text string
		open string
	}{
		{"a styled digit that occurs in its own color", c.Sprint(ToneAccent, "1"), accentOpen},
		{"a letter that ends its own sequence", "\x1b[1mm", "\x1b[1m"},
		{"a digit of its own sequence", "\x1b[31m3", "\x1b[31m"},
		{"a hyperlink", "\x1b]8;;http://example.com\x1b\\link\x1b]8;;\x1b\\", "\x1b]8;;http://example.com\x1b\\"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NewBigText(tt.text).View(c)
			wellFormed(t, got)

			for line := range strings.SplitSeq(got, "\n") {
				if !strings.HasPrefix(strings.TrimLeft(line, " "), tt.open) {
					t.Errorf("a row of the letters = %q; want it to open with %q", line, tt.open)
				}
			}
		})
	}

	// A background shows in the gaps between letters of its style, and a
	// row without a cell of a letter writes no style for it.
	bg := "\x1b[41m"
	if got, want := NewBigText(bg+"I I\x1b[0m").View(c), strings.Repeat(bg+"██        ██\x1b[0m\n", 5); got+"\n" != want {
		t.Errorf("a background over three letters:\n%q\nwant:\n%q", got, want)
	}

	if got, want := NewBigText("\x1b[4mI\x1b[0m.").View(c), strings.Repeat("\x1b[4m██\x1b[0m\n", 4)+"\x1b[4m██\x1b[0m  "+c.Sprint(TonePrimary, "██"); got != want {
		t.Errorf("a letter without a cell on a row:\n%q\nwant:\n%q", got, want)
	}
}

// Every letter of the font is pinned, in rows of eight.
func TestBigTextFont(t *testing.T) {
	chars := []rune("ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!?.,:'\"-_+=*#%$@/()[]<>°")

	var rows []string
	for i := 0; i < len(chars); i += 6 {
		rows = append(rows, string(chars[i:min(i+6, len(chars))]))
	}

	vttest.Golden(t, "font", NewBigText(strings.Join(rows, "\n")).View(Canvas{}))
}

// A long text takes time in proportion to its length.
func TestBigTextLongText(t *testing.T) {
	// Long enough to make quadratic work miss the deadline, short enough
	// for the race detector on a slow machine, which runs it ten times
	// slower.
	text := strings.Repeat("PTerm ", 10000)

	bounded(t, "a text of 60,000 characters", func() string {
		return NewBigText(text).View(Canvas{}.WithWidth(80))
	})
}
