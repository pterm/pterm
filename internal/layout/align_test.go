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
