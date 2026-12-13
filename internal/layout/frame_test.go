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
