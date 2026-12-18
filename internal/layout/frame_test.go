package layout

import "testing"

var (
	rounded = Border{
		TopLeft: "╭", Top: "─", TopRight: "╮",
		Left: "│", Right: "│",
		BottomLeft: "╰", Bottom: "─", BottomRight: "╯",
	}
	ascii = Border{
		TopLeft: "+", Top: "-", TopRight: "+",
		Left: "|", Right: "|",
		BottomLeft: "+", Bottom: "-", BottomRight: "+",
	}
)

func TestFrame(t *testing.T) {
	tests := []struct {
		name    string
		r       Ruler
		content string
		f       Frame
		want    string
	}{
		{
			name:    "plain",
			content: "hi",
			f:       Frame{Border: rounded},
			want:    "╭──╮\n│hi│\n╰──╯",
		},
		{
			name:    "padding",
			content: "hi",
			f:       Frame{Border: rounded, PaddingX: 1, PaddingY: 1},
			want:    "╭────╮\n│    │\n│ hi │\n│    │\n╰────╯",
		},
		{
			name:    "lines padded to the widest",
			content: "a\nbbb",
			f:       Frame{Border: ascii},
			want:    "+---+\n|a  |\n|bbb|\n+---+",
		},
		{
			name:    "empty content",
			content: "",
			f:       Frame{Border: ascii},
			want:    "++\n||\n++",
		},
		{
			name:    "title start",
			content: "hello",
			f:       Frame{Border: rounded, Title: "T", PaddingX: 1},
			want:    "╭─ T ───╮\n│ hello │\n╰───────╯",
		},
		{
			name:    "title center",
			content: "hello",
			f:       Frame{Border: rounded, Title: "T", TitleAlign: Center, PaddingX: 1},
			want:    "╭── T ──╮\n│ hello │\n╰───────╯",
		},
		{
			name:    "title end",
			content: "hello",
			f:       Frame{Border: rounded, Title: "T", TitleAlign: End, PaddingX: 1},
			want:    "╭─── T ─╮\n│ hello │\n╰───────╯",
		},
		{
			name:    "title widens the frame",
			content: "a",
			f:       Frame{Border: rounded, Title: "Title"},
			want:    "╭─ Title ─╮\n│a        │\n╰─────────╯",
		},
		{
			name:    "fixed width cuts content",
			content: "hello world",
			f:       Frame{Border: rounded, Width: 8},
			want:    "╭──────╮\n│hello │\n╰──────╯",
		},
		{
			name:    "fixed width cuts title",
			content: "x",
			f:       Frame{Border: rounded, Title: "A long title", Width: 10},
			want:    "╭─ A lo ─╮\n│x       │\n╰────────╯",
		},
		{
			name:    "fixed width too narrow for title",
			content: "x",
			f:       Frame{Border: ascii, Title: "T", Width: 5},
			want:    "+---+\n|x  |\n+---+",
		},
		{
			name:    "padding shrinks to fixed width",
			content: "x",
			f:       Frame{Border: ascii, PaddingX: 5, Width: 5},
			want:    "+---+\n| x |\n+---+",
		},
		{
			name:    "cjk content",
			content: "日本",
			f:       Frame{Border: ascii, PaddingX: 1},
			want:    "+------+\n| 日本 |\n+------+",
		},
		{
			name:    "east asian glyphs",
			r:       Ruler{EastAsian: true},
			content: "abc",
			f:       Frame{Border: rounded},
			want:    "╭──╮\n│abc │\n╰──╯",
		},
		{
			name:    "east asian title",
			r:       Ruler{EastAsian: true},
			content: "abcdefghij",
			f:       Frame{Border: rounded, Title: "T"},
			want:    "╭─ T  ──╮\n│abcdefghij│\n╰─────╯",
		},
		{
			name:    "no edges",
			content: "hi",
			f:       Frame{Border: Border{Left: "│"}, PaddingX: 1},
			want:    "│ hi ",
		},
		{
			name:    "styled glyphs and content",
			content: red + "a\nb" + reset,
			f: Frame{Border: Border{
				TopLeft: "+", Top: bold + "-" + reset, TopRight: "+",
				Left: "|", Right: "|",
			}},
			want: "+" + bold + "-" + reset + "+\n|" + red + "a" + reset + "|\n|" + red + "b" + reset + "|",
		},
		{
			name:    "width below the sides",
			content: "hello",
			f:       Frame{Border: rounded, Width: 1},
			want:    "╭╮\n││\n╰╯",
		},
		{
			name:    "width of the sides",
			content: "hello",
			f:       Frame{Border: rounded, Width: 2, PaddingX: 1, Title: "T"},
			want:    "╭╮\n││\n╰╯",
		},
		{
			name:    "border style",
			content: "hi",
			f:       Frame{Border: rounded, BorderStyle: faint},
			want: faint + "╭──╮" + reset + "\n" +
				faint + "│" + reset + "hi" + faint + "│" + reset + "\n" +
				faint + "╰──╯" + reset,
		},
		{
			name:    "border style around a title",
			content: "hello",
			f:       Frame{Border: rounded, BorderStyle: faint, Title: red + "T" + reset, PaddingX: 1, PaddingY: 1},
			want: faint + "╭─" + reset + " " + red + "T" + reset + " " + faint + "───╮" + reset + "\n" +
				faint + "│" + reset + "       " + faint + "│" + reset + "\n" +
				faint + "│" + reset + " hello " + faint + "│" + reset + "\n" +
				faint + "│" + reset + "       " + faint + "│" + reset + "\n" +
				faint + "╰───────╯" + reset,
		},
		{
			name:    "border style without edges",
			content: "hi",
			f:       Frame{Border: Border{Left: "│"}, BorderStyle: faint, PaddingX: 1},
			want:    faint + "│" + reset + " hi ",
		},
		{
			name:    "border style keeps only sgr",
			content: "hi",
			f:       Frame{Border: Border{Left: "|"}, BorderStyle: "x\x1b[2J" + red + "\x1b]8;;https://pterm.sh\x1b\\\n" + bold},
			want:    red + bold + "|" + reset + "hi",
		},
		{
			name:    "border style that sets nothing",
			content: "hi",
			f:       Frame{Border: Border{Left: "|"}, BorderStyle: red + reset},
			want:    "|hi",
		},
		{
			name:    "border style skips styled glyphs",
			content: "hi",
			f: Frame{BorderStyle: faint, Border: Border{
				TopLeft: "+", Top: bold + "-" + reset, TopRight: "+",
				Left: "|", Right: "|",
			}},
			want: faint + "+" + reset + bold + "-" + reset + bold + "-" + reset + faint + "+" + reset + "\n" +
				faint + "|" + reset + "hi" + faint + "|" + reset,
		},
		{
			name:    "border style with glyphs of different widths",
			content: "hi",
			f: Frame{BorderStyle: faint, Border: Border{
				TopLeft: "+", Top: "-", TopRight: "+",
				Left: "||", Right: "||",
			}},
			want: " " + faint + "+--+" + reset + " \n" +
				faint + "||" + reset + "hi" + faint + "||" + reset,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.r.Frame(tt.content, tt.f); got != tt.want {
				t.Errorf("Frame(%q, %+v) =\n%s\n%q; want\n%s\n%q", tt.content, tt.f, got, got, tt.want, tt.want)
			}
		})
	}
}

func TestFrameZero(t *testing.T) {
	if got, want := (Ruler{}).Frame("a\nbbb", Frame{}), "a  \nbbb"; got != want {
		t.Errorf("Frame(%q, Frame{}) = %q; want %q", "a\nbbb", got, want)
	}
}

// TestFrameBorderStyleSize checks that a styled border costs its sequences
// once per run of border cells, whatever the width of the frame.
func TestFrameBorderStyleSize(t *testing.T) {
	var r Ruler

	out := r.Frame("content", Frame{Border: rounded, BorderStyle: faint, Width: 80})
	plain := r.Frame("content", Frame{Border: rounded, Width: 80})

	// Two runs on the content line, one each on the top and bottom edges.
	if got, want := len(out)-len(plain), 4*len(faint+reset); got != want {
		t.Errorf("a border style adds %d bytes to a frame of 80 columns; want %d", got, want)
	}

	if got := Strip(out); got != plain {
		t.Errorf("Frame with a border style has the text\n%s\nwant\n%s", got, plain)
	}
}
