package layout

import (
	"fmt"
	"testing"
)

func TestWidth(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want int
		wide int // width with Ruler.EastAsian set
	}{
		{"empty", "", 0, 0},
		{"ascii", "hello", 5, 5},
		{"combining mark", "e\u0301te\u0301", 3, 3},
		{"precomposed ambiguous", "été", 3, 5},
		{"cjk", "日本語", 6, 6},
		{"cjk mixed", "a日b", 4, 4},
		{"emoji zwj family", "👩‍👩‍👧", 2, 2},
		{"emoji vs16", "❤️", 2, 2},
		{"text heart", "❤", 1, 1},
		{"flag", "🇩🇪", 2, 2},
		{"two flags", "🇩🇪🇫🇷", 4, 4},
		{"skin tone", "👍🏽", 2, 2},
		{"box drawing", "╭──╮", 4, 8},
		// U+2591 LIGHT SHADE is neutral, the other shades are ambiguous.
		{"block elements", "█▓▒░", 4, 7},
		{"sgr", red + "red" + reset, 3, 3},
		{"sgr colon form", "\x1b[38:2::255:0:0mx\x1b[m", 1, 1},
		{"private csi", "\x1b[?25lx\x1b[?25h", 1, 1},
		{"osc 8 st", link("https://pterm.sh", "docs"), 4, 4},
		{"osc 8 bel", "\x1b]8;;https://pterm.sh\adocs\x1b]8;;\a", 4, 4},
		{"osc title", "\x1b]0;title\aok", 2, 2},
		{"unterminated osc", "ok\x1b]8;;https://pterm.sh", 2, 2},
		{"dcs", "\x1bPq#0\x1b\\x", 1, 1},
		{"charset escape", "\x1b(Bx", 1, 1},
		{"lone esc", "a\x1b", 1, 1},
		{"esc before multibyte", "\x1bé", 1, 2},
		{"tab is a control", "a\tb", 2, 2},
		{"carriage return", "a\rb", 2, 2},
		{"zero width space", "a\u200bb", 2, 2},
		{"invalid utf-8", "a\xffb", 3, 3},
		{"widest line", "ab\n日本語\nc", 6, 6},
		{"trailing newline", "abc\n", 3, 3},
		{"styled across lines", red + "ab\ncde" + reset, 3, 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Ruler{}).Width(tt.in); got != tt.want {
				t.Errorf("Width(%q) = %d; want %d", tt.in, got, tt.want)
			}

			if got := (Ruler{EastAsian: true}).Width(tt.in); got != tt.wide {
				t.Errorf("EastAsian Width(%q) = %d; want %d", tt.in, got, tt.wide)
			}
		})
	}
}

func TestRows(t *testing.T) {
	tests := []struct {
		in    string
		width int
		want  int
	}{
		{"", 10, 1},
		{"abc", 10, 1},
		{"abcdefghij", 10, 1},
		{"abcdefghijk", 10, 2},
		{"abcdefghij\n", 10, 2},
		{"a\nb\nc", 10, 3},
		{"abcdefghijklmnopqrstu", 10, 3},
		// A wide character that does not fit the last column starts the
		// next row and leaves that column empty.
		{"abcdefghi日", 10, 2},
		{"abcdefgh日", 10, 1},
		{"日本語日本語", 5, 3},
		{red + "abcdefghij" + reset, 5, 2},
		{link("https://pterm.sh", "abcdef"), 3, 2},
		{"日", 1, 1},
		{"日本", 1, 2},
		{"abc\ndef", 0, 2},
		{"abcdefghijk", -1, 1},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%q", tt.in), func(t *testing.T) {
			if got := (Ruler{}).Rows(tt.in, tt.width); got != tt.want {
				t.Errorf("Rows(%q, %d) = %d; want %d", tt.in, tt.width, got, tt.want)
			}
		})
	}
}

func TestStrip(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"plain", "plain"},
		{red + "red" + reset, "red"},
		{"\x1b[38;2;10;20;30mx\x1b[39m", "x"},
		{link("https://pterm.sh", "docs"), "docs"},
		{"\x1b]8;;https://pterm.sh\adocs\x1b]8;;\a", "docs"},
		{"\x1b]0;title\x07rest", "rest"},
		{"a\x1b]0;unterminated\nb", "a\nb"},
		{"a\x1b[12\x01b", "a\x01b"},
		{"\x1b7saved\x1b8", "saved"},
		{"\x1b(0lqk\x1b(B", "lqk"},
		{"\x1bPq#0;2;0;0;0\x1b\\after", "after"},
		{"\x1b_apc\x1b\\x", "x"},
		{"end\x1b", "end"},
		{"\x1b\x1b[31mx", "x"},
		{"\x1b]0;a\x1b[31mb", "b"},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%q", tt.in), func(t *testing.T) {
			if got := Strip(tt.in); got != tt.want {
				t.Errorf("Strip(%q) = %q; want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestSanitize(t *testing.T) {
	tests := []struct {
		in   string
		tab  int
		want string
	}{
		{"plain", 8, "plain"},
		{"a\tb", 4, "a   b"},
		{"abcd\tb", 4, "abcd    b"},
		{"\tx", 0, "        x"},
		{"日\tx", 4, "日  x"},
		{red + "a" + reset + "\tb", 4, red + "a" + reset + "   b"},
		{"one\ttwo\n\tthree", 4, "one two\n    three"},
		{"line\r\nnext", 8, "line\nnext"},
		{"progress\rdone", 8, "progressdone"},
		{"bell\a", 8, "bell"},
		{"del\x7f", 8, "del"},
		{"c1\u0085x", 8, "c1x"},
		{"\x1b[2Jclear", 8, "clear"},
		{"\x1b[1Aup", 8, "up"},
		{"\x1b]0;title\aok", 8, "ok"},
		{link("https://pterm.sh", "docs"), 8, link("https://pterm.sh", "docs")},
		{"bad\xffbyte", 8, "bad\uFFFDbyte"},
		{"lone\x1b", 8, "lone"},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%q", tt.in), func(t *testing.T) {
			if got := (Ruler{}).Sanitize(tt.in, tt.tab); got != tt.want {
				t.Errorf("Sanitize(%q, %d) = %q; want %q", tt.in, tt.tab, got, tt.want)
			}
		})
	}
}

func TestSanitizeLine(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"one\ntwo", "one two"},
		{"one\r\ntwo", "one two"},
		{"a\tb\nc\td", "a       b c     d"},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%q", tt.in), func(t *testing.T) {
			if got := (Ruler{}).SanitizeLine(tt.in, 8); got != tt.want {
				t.Errorf("SanitizeLine(%q, 8) = %q; want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestEscapeLen(t *testing.T) {
	tests := []struct {
		in   string
		want int
	}{
		{"\x1b", 1},
		{"\x1b[m", 3},
		{"\x1b[31mx", 5},
		{"\x1b[38;5;196mx", 11},
		{"\x1b[?25h", 6},
		{"\x1b[1 q", 5},
		{"\x1b[12", 4},
		{"\x1b[12\nx", 4},
		{"\x1b]0;t\a", 6},
		{"\x1b]0;t\x1b\\", 7},
		{"\x1b]0;t\x1b[", 5},
		{"\x1b]0;t\nx", 5},
		{"\x1b]0;t", 5},
		{"\x1b(B", 3},
		{"\x1b(", 2},
		{"\x1b7", 2},
		{"\x1b\n", 1},
		{"\x1bé", 1},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%q", tt.in), func(t *testing.T) {
			if got := escapeLen(tt.in); got != tt.want {
				t.Errorf("escapeLen(%q) = %d; want %d", tt.in, got, tt.want)
			}
		})
	}
}

func TestStyleApply(t *testing.T) {
	tests := []struct {
		name string
		seqs []string
		want style
	}{
		{"set", []string{red}, style{sgr: red}},
		{"add", []string{red, bold}, style{sgr: red + bold}},
		{"reset", []string{red, reset}, style{}},
		{"empty reset", []string{red, "\x1b[m"}, style{}},
		{"double zero reset", []string{red, "\x1b[00m"}, style{}},
		{"reset then set", []string{red, "\x1b[0;1m"}, style{sgr: "\x1b[0;1m"}},
		{"set then reset", []string{bold, "\x1b[31;0m"}, style{}},
		{"256 color black", []string{"\x1b[38;5;0m"}, style{sgr: "\x1b[38;5;0m"}},
		{"rgb black", []string{"\x1b[48;2;0;0;0m"}, style{sgr: "\x1b[48;2;0;0;0m"}},
		{"rgb then reset", []string{"\x1b[38;2;0;0;0;0m"}, style{}},
		{"default fg is no reset", []string{red, "\x1b[39m"}, style{sgr: red + "\x1b[39m"}},
		{"private csi m", []string{"\x1b[>4;2m"}, style{}},
		{"open link", []string{"\x1b]8;;https://pterm.sh\x1b\\"}, style{link: "\x1b]8;;https://pterm.sh\x1b\\"}},
		{"link with id", []string{"\x1b]8;id=1;https://pterm.sh\a"}, style{link: "\x1b]8;id=1;https://pterm.sh\a"}},
		{"close link", []string{"\x1b]8;;https://pterm.sh\a", "\x1b]8;;\a"}, style{}},
		{"unterminated link", []string{"\x1b]8;;https://pterm.sh"}, style{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var st style
			for _, seq := range tt.seqs {
				st.apply(seq)
			}

			if st != tt.want {
				t.Errorf("apply(%q) = %+q; want %+q", tt.seqs, st, tt.want)
			}
		})
	}
}
