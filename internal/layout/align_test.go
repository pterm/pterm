package layout

import (
	"fmt"
	"testing"
)

func TestPad(t *testing.T) {
	tests := []struct {
		name  string
		in    string
		width int
		a     Align
		want  string
	}{
		{"start", "ab", 5, Start, "ab   "},
		{"end", "ab", 5, End, "   ab"},
		{"center", "ab", 5, Center, " ab  "},
		{"center even", "ab", 6, Center, "  ab  "},
		{"exact", "abcde", 5, Start, "abcde"},
		{"cut", "abcdefg", 5, Start, "abcde"},
		{"cut end aligned", "abcdefg", 5, End, "abcde"},
		{"empty", "", 3, Start, "   "},
		{"cjk", "日本", 5, Start, "日本 "},
		{"cjk cut", "日本語", 5, Start, "日本 "},
		{"cjk cut center", "日本語", 5, Center, "日本 "},
		{"emoji", "👍", 3, End, " 👍"},
		{"styled", red + "ab" + reset, 4, Start, red + "ab" + reset + "  "},
		{"styled unclosed", red + "ab", 4, End, "  " + red + "ab" + reset},
		{"styled cut", red + "abcdef" + reset, 3, Start, red + "abc" + reset},
		{"link", link("https://pterm.sh", "ab"), 3, Start, link("https://pterm.sh", "ab") + " "},
		{"lines", "a\nbbb\n", 3, End, "  a\nbbb\n   "},
		{"style carried", red + "a\nb" + reset, 2, Start, red + "a" + reset + " \n" + red + "b" + reset + " "},
		{"unknown width", "abc", 0, Start, "abc"},
		{"prepend mark", "x\u0600123", 4, Start, "x\u0600123"},
		{"prepend mark padded", "\u06001", 3, End, "  \u06001"},
		{"prepend mark cut", "\u0600日本", 3, Start, "\u0600日 "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Ruler{}).Pad(tt.in, tt.width, tt.a); got != tt.want {
				t.Errorf("Pad(%q, %d, %d) = %q; want %q", tt.in, tt.width, tt.a, got, tt.want)
			}
		})
	}
}

func TestPadEastAsian(t *testing.T) {
	r := Ruler{EastAsian: true}

	if got, want := r.Pad("──", 6, Start), "──  "; got != want {
		t.Errorf("Pad(%q, 6, Start) = %q; want %q", "──", got, want)
	}
}

func TestIndent(t *testing.T) {
	tests := []struct {
		in   string
		n    int
		want string
	}{
		{"a", 2, "  a"},
		{"a\n\nb", 2, "  a\n\n  b"},
		{"a\n", 1, " a\n"},
		{"a", 0, "a"},
		{"a", -1, "a"},
		{red + "a" + reset, 1, " " + red + "a" + reset},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%q", tt.in), func(t *testing.T) {
			if got := Indent(tt.in, tt.n); got != tt.want {
				t.Errorf("Indent(%q, %d) = %q; want %q", tt.in, tt.n, got, tt.want)
			}
		})
	}
}

func TestTrimRight(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"abc", "abc"},
		{"abc   ", "abc"},
		{"a b  \nc  ", "a b\nc"},
		{"   ", ""},
		{"ab  " + reset, "ab" + reset},
		{"ab " + red + " " + reset + " ", "ab" + red + reset},
		{"a \u0301", "a \u0301"},
		{"a\t", "a\t"},
		{"日本  ", "日本"},
		{red + "ab   " + reset, red + "ab" + reset},
		{"\x1b[41mab   " + reset, "\x1b[41mab   " + reset},
		{"\x1b[48;5;4mab  " + reset + "  ", "\x1b[48;5;4mab  " + reset},
		{"\x1b[7mab  " + reset, "\x1b[7mab  " + reset},
		{"\x1b[4mab  " + reset, "\x1b[4mab  " + reset},
		{"\x1b[4:3mab  " + reset, "\x1b[4:3mab  " + reset},
		{"\x1b[9mab  " + reset, "\x1b[9mab  " + reset},
		{"\x1b[53mab  " + reset, "\x1b[53mab  " + reset},
		{"\x1b[41mab\x1b[49m   " + reset, "\x1b[41mab\x1b[49m" + reset},
		{"\x1b[4mab\x1b[24m  ", "\x1b[4mab\x1b[24m"},
		{"\x1b[1;41mab" + reset + "  ", "\x1b[1;41mab" + reset},
		// The plain spaces before a visible one are part of the line.
		{"ab  \x1b[41m " + reset + "  ", "ab  \x1b[41m " + reset},
		{"\x1b[41mab  \ncd  " + reset + "  ", "\x1b[41mab  \ncd  " + reset},
		{"\x1b[41mab" + reset + "\ncd  ", "\x1b[41mab" + reset + "\ncd"},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%q", tt.in), func(t *testing.T) {
			if got := TrimRight(tt.in); got != tt.want {
				t.Errorf("TrimRight(%q) = %q; want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestJoinHorizontal(t *testing.T) {
	tests := []struct {
		name   string
		v      Align
		gap    int
		blocks []string
		want   string
	}{
		{"none", Start, 1, nil, ""},
		{"one", Start, 1, []string{"a\nb"}, "a\nb"},
		{"top", Start, 1, []string{"a\nbb\nccc", "x"}, "a   x\nbb\nccc"},
		{"middle", Center, 1, []string{"a\nbb\nccc", "x"}, "a\nbb  x\nccc"},
		{"bottom", End, 1, []string{"a\nbb\nccc", "x"}, "a\nbb\nccc x"},
		{"gap", Start, 3, []string{"a", "b"}, "a   b"},
		{"negative gap", Start, -2, []string{"a", "b"}, "ab"},
		{"empty middle block", Start, 1, []string{"a", "", "c"}, "a  c"},
		{"cjk", Start, 1, []string{"日本\nx", "y\nz"}, "日本 y\nx    z"},
		{
			"styled",
			Start, 1,
			[]string{red + "a\nbb" + reset, "c\nd"},
			red + "a" + reset + "  c\n" + red + "bb" + reset + " d",
		},
		{"three", Center, 1, []string{"a\nb\nc\nd", "x\ny", "1"}, "a\nb x 1\nc y\nd"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Ruler{}).JoinHorizontal(tt.v, tt.gap, tt.blocks...); got != tt.want {
				t.Errorf("JoinHorizontal(%d, %d, %q) = %q; want %q", tt.v, tt.gap, tt.blocks, got, tt.want)
			}
		})
	}
}

func TestJoinVertical(t *testing.T) {
	tests := []struct {
		name   string
		h      Align
		blocks []string
		want   string
	}{
		{"none", Start, nil, ""},
		{"start", Start, []string{"ab", "abcd"}, "ab\nabcd"},
		{"center", Center, []string{"ab", "abcdef"}, "  ab\nabcdef"},
		{"end", End, []string{"ab", "abcdef"}, "    ab\nabcdef"},
		{"block kept whole", End, []string{"a\nbbb", "ccccc"}, "  a\n  bbb\nccccc"},
		{"cjk", Center, []string{"日本", "abcdef"}, " 日本\nabcdef"},
		{"styled", End, []string{red + "a\nb" + reset, "ccc"}, "  " + red + "a" + reset + "\n  " + red + "b" + reset + "\nccc"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Ruler{}).JoinVertical(tt.h, tt.blocks...); got != tt.want {
				t.Errorf("JoinVertical(%d, %q) = %q; want %q", tt.h, tt.blocks, got, tt.want)
			}
		})
	}
}

// TestJoinGuard places text next to each other that would join into one
// grapheme cluster and so lose columns: two regional indicators make a flag,
// a joiner takes the pictograph after it, Hangul jamo make a syllable and a
// virama takes the consonant after it.
func TestJoinGuard(t *testing.T) {
	var r Ruler

	const (
		ri1, ri2 = "🇩", "🇪"
		lead     = "\u1100" // HANGUL CHOSEONG KIYEOK
		vowel    = "\u1161" // HANGUL JUNGSEONG A
		trail    = "\u11A8" // HANGUL JONGSEONG KIYEOK
		syllable = "가"
		woman    = "👩\u200d"
		girl     = "👧"
		halfKa   = "क\u094d"
		ka       = "क"

		// x makes the text styled. Plain text gets no guard, see
		// TestPlainStaysPlain.
		x = red + "x" + reset
	)

	tests := []struct {
		name string
		got  string
		want int
	}{
		{"flag across a dropped escape", r.Pad(ri1+"\x1b"+ri2, 12, End), 12},
		{"flag across a dropped escape, cut", r.Truncate(ri1+"\x1b"+ri2+"abc", 5, "", End), 5},
		{"flag across a dropped escape, wrapped", r.Wrap(ri1+"\x1b"+ri2, 10, KeepSpaces), 4},
		{"syllable across a dropped escape", r.Pad(lead+"\x1b"+vowel, 5, Start), 5},
		{"emoji across a dropped escape", r.Pad(woman+"\x1b"+girl, 6, Center), 6},
		{"conjunct across a dropped escape", r.Pad(halfKa+"\x1b"+ka, 4, Start), 4},
		{"flag from two blocks", r.JoinHorizontal(Start, 0, x+ri1, ri2), 5},
		{"flag from three blocks", r.JoinHorizontal(Start, 0, x+ri1, "", ri2), 5},
		{"syllable from two blocks", r.JoinHorizontal(Start, 0, x+lead, vowel), 4},
		{"syllable from a syllable and a jamo", r.JoinHorizontal(Start, 0, x+syllable, trail), 4},
		{"emoji from two blocks", r.JoinHorizontal(Start, 0, x+woman, girl), 5},
		{"conjunct from two blocks", r.JoinHorizontal(Start, 0, x+halfKa, ka), 3},
		{"flag from two cells", r.Pad(x+ri1, 3, Start) + r.Pad(ri2, 2, Start), 5},
		{"syllable from two cells", r.Pad(x+lead, 3, Start) + r.Pad(vowel, 1, Start), 4},
		{"syllable from a syllable and a jamo cell", r.Pad(syllable, 2, Start) + r.Pad(trail+x, 2, Start), 4},
		{"emoji from two cells", r.Pad(x+woman, 3, Start) + r.Pad(girl, 2, Start), 5},
		{"flag from two lines", r.Wrap(x+ri1, 9, KeepSpaces) + r.Wrap(ri2, 9, KeepSpaces), 5},
		{"flag from two slices", r.Slice(x+ri1+"x", 0, 3) + r.Slice("x"+ri2, 1, 3), 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := r.Width(tt.got); got != tt.want {
				t.Errorf("width of %q = %d; want %d", tt.got, got, tt.want)
			}
		})
	}
}

// TestJoinGuardLeavesTextAlone checks that ordinary text, which joins
// nothing, comes back without a guard: plain input stays free of escape
// sequences.
func TestJoinGuardLeavesTextAlone(t *testing.T) {
	var r Ruler

	for _, in := range []string{
		"한국어 텍스트",
		"가",
		"🇩🇪 Germany 🇫🇷",
		"👍 ok 👩\u200d👩\u200d👧",
		"नमस्ते दुनिया",
		"क्षि",
		"日本語",
		"cafe\u0301",
	} {
		if got := r.Wrap(in, 40, KeepSpaces); got != in {
			t.Errorf("Wrap(%q, 40, KeepSpaces) = %q; want the input", in, got)
		}

		if got := r.Pad(in, r.Width(in), Start); got != in {
			t.Errorf("Pad(%q, %d, Start) = %q; want the input", in, r.Width(in), got)
		}

		if got := r.JoinHorizontal(Start, 1, in, in); got != in+" "+in {
			t.Errorf("JoinHorizontal(Start, 1, %q, %q) = %q; want %q", in, in, got, in+" "+in)
		}
	}
}

// TestPlainStaysPlain checks that text without escape sequences comes back
// without any, also where clusters meet that a guard would keep apart in
// styled text.
func TestPlainStaysPlain(t *testing.T) {
	var r Ruler

	inputs := []string{
		"plain words that wrap",
		"\u0301mark first",
		"lone indicator 🇩",
		"🇩🇪 flag",
		"jamo \u1100",
		"joiner 👩\u200d",
		"virama क\u094d",
		"\u0600prepended",
		"日本語のテキスト",
	}

	for _, in := range inputs {
		width := r.Width(in)

		outputs := []struct {
			call string
			out  string
		}{
			{"Wrap", r.Wrap(in, 6, KeepSpaces)},
			{"Wrap fits", r.Wrap(in, width, KeepSpaces)},
			{"WrapPrefix", r.WrapPrefix(in, 8, KeepSpaces, "क\u094d", "\u1100 ")},
			{"Truncate", r.Truncate(in, 5, "…", End)},
			{"Truncate start", r.Truncate(in, 5, "🇩", Start)},
			{"Truncate center", r.Truncate(in, 5, "\u0600", Center)},
			{"Truncate fits", r.Truncate(in, width, "…", End)},
			{"Pad", r.Pad(in, width+3, Center)},
			{"Pad fits", r.Pad(in, width, Start)},
			{"Pad cuts", r.Pad(in, 4, End)},
			{"Slice", r.Slice(in, 1, 5)},
			{"JoinHorizontal", r.JoinHorizontal(Start, 0, in, in)},
			{"Frame", r.Frame(in, Frame{Border: rounded, PaddingX: 1, Width: width + 4})},
		}

		for _, o := range outputs {
			if hasEscape(o.out) {
				t.Errorf("%s(%q) = %q; want no escape sequence", o.call, in, o.out)
			}
		}
	}
}

func TestGapGuardKeepsHyperlink(t *testing.T) {
	var r Ruler

	// The lone ESC is dropped, so the mark would join the "e" it never
	// stood next to. The reset between them must not open the link again.
	in := link("https://pterm.sh", "e\x1b\u0301x")
	want := "\x1b]8;;https://pterm.sh\x1b\\e" + reset + "\u0301x" + linkClose + " "

	if got := r.Pad(in, 3, Start); got != want {
		t.Errorf("Pad(%q, 3, Start) = %q; want %q", in, got, want)
	}

	in = link("https://pterm.sh", red+"e\x1b\u0301x")
	want = "\x1b]8;;https://pterm.sh\x1b\\" + red + "e" + reset + red + "\u0301x" + linkClose + reset + " "

	if got := r.Pad(in, 3, Start); got != want {
		t.Errorf("Pad(%q, 3, Start) = %q; want %q", in, got, want)
	}
}
