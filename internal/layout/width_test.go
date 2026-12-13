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
		{"prepend mark alone", "\u0600", 0, 0},
		{"prepend before digit", "\u06001", 1, 1},
		{"prepend inside text", "x\u0600123", 4, 4},
		{"prepend before cjk", "\u0600日本", 4, 4},
		{"prepend before emoji", "\u0600👍", 2, 2},
		{"prepend before flag", "\u0600🇩🇪", 2, 2},
		{"two prepends", "\u0600\u0600a", 1, 1},
		{"prepend with mark", "\u0600\u0301a", 1, 1},
		{"prepend before ambiguous", "\u0600é", 1, 2},
		{"end of ayah", "\u06DD1", 1, 1},
		{"syriac abbreviation mark", "\u070Fa", 1, 1},
		{"pound mark above", "\u0890a", 1, 1},
		{"disputed end of ayah", "\u08E2a", 1, 1},
		{"kaithi number sign", "\U000110BD1", 1, 1},
		{"kaithi number sign above", "\U000110CD1", 1, 1},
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
		{"\u0600123456", 3, 2},
		{"\u0600日本語", 4, 2},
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
		{"user\u202Egnp.exe", 8, "usergnp.exe"},
		{"\u202Aa\u202Bb\u202Cc\u202Dd", 8, "abcd"},
		{"\u2066a\u2067b\u2068c\u2069d", 8, "abcd"},
		{"\u202E\tx", 4, "    x"},
		// Marks that only hint at a direction reorder nothing.
		{"a\u200Eb\u200Fc", 8, "a\u200Eb\u200Fc"},
		{"\x1b]8;id=a;https://pterm.sh\adocs\x1b]8;;\a", 8, "\x1b]8;id=a;https://pterm.sh\adocs\x1b]8;;\a"},
		{"\x1b]8;;http://x\r\b\x0e\x00evil\x1b\\t", 8, "t"},
		{"\x1b]8;;http://x\u009cevil\x1b\\t", 8, "t"},
		{"\x1b]8;id=\x01;http://x\at", 8, "t"},
		{"\x1b]8;;http://x\x7f\at", 8, "t"},
		{"\x1b]8;;http://x\tevil\at", 8, "t"},
		{"\x1b]8;id=\u0085;http://x\at", 8, "t"},
		{"\x1b]8;;https://pterm.sh/\u00e9\at", 8, "\x1b]8;;https://pterm.sh/\u00e9\at"},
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

func TestControlPictures(t *testing.T) {
	const (
		open = "\x1b]8;;https://pterm.sh\x1b\\"
	)

	tests := []struct {
		name      string
		in        string
		kept      string // the result with KeepStyles
		pictured  string // the result with PictureStyles
		unchanged bool   // both results are the input
	}{
		{name: "plain", in: "plain text, ünïcödé 日本", unchanged: true},
		{name: "empty", in: "", unchanged: true},
		{name: "tab and carriage return", in: "a\tb\r", kept: "a␉b␍", pictured: "a␉b␍"},
		{name: "every c0 control", in: "\x00\x01\x07\x08\x0b\x0c\x1a\x1c\x1f", kept: "␀␁␇␈␋␌␚␜␟", pictured: "␀␁␇␈␋␌␚␜␟"},
		{name: "del", in: "a\x7fb", kept: "a␡b", pictured: "a␡b"},
		{name: "line breaks stay", in: "a\r\n\tb\n", kept: "a␍\n␉b\n", pictured: "a␍\n␉b\n"},
		{name: "lone esc", in: "a\x1b", kept: "a␛", pictured: "a␛"},
		{name: "cursor movement", in: "\x1b[2J\x1b[1;1Hx", kept: "␛[2J␛[1;1Hx", pictured: "␛[2J␛[1;1Hx"},
		{name: "title", in: "\x1b]0;title\ax", kept: "␛]0;title␇x", pictured: "␛]0;title␇x"},
		{name: "sgr", in: red + "x" + reset, kept: red + "x" + reset, pictured: "␛[31mx␛[0m"},
		{name: "sgr colon form", in: "\x1b[38:2::1:2:3mx", kept: "\x1b[38:2::1:2:3mx", pictured: "␛[38:2::1:2:3mx"},
		{name: "unfinished sgr", in: "\x1b[31", kept: "␛[31", pictured: "␛[31"},
		{name: "private csi m", in: "\x1b[>4;2m", kept: "␛[>4;2m", pictured: "␛[>4;2m"},
		{name: "esc before sgr", in: "\x1b" + red, kept: "␛" + red, pictured: "␛␛[31m"},
		{name: "hyperlink", in: open + "x" + linkClose, kept: open + "x" + linkClose, pictured: "␛]8;;https://pterm.sh␛\\x␛]8;;␛\\"},
		{name: "hyperlink with bel", in: "\x1b]8;;https://pterm.sh\ax", kept: "\x1b]8;;https://pterm.sh\ax", pictured: "␛]8;;https://pterm.sh␇x"},
		{name: "hyperlink with a control", in: "\x1b]8;;http://x\revil\x1b\\t", kept: "␛]8;;http://x␍evil␛\\t", pictured: "␛]8;;http://x␍evil␛\\t"},
		{name: "unfinished hyperlink", in: "\x1b]8;;http://x", kept: "␛]8;;http://x", pictured: "␛]8;;http://x"},
		{name: "c1 and invalid bytes stay", in: "a\u0085b\u009bc\xff", unchanged: true},
		{name: "pictures stay", in: "␛[0m ␉", unchanged: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.unchanged {
				tt.kept, tt.pictured = tt.in, tt.in
			}

			if got := ControlPictures(tt.in, KeepStyles); got != tt.kept {
				t.Errorf("ControlPictures(%q, KeepStyles) = %q; want %q", tt.in, got, tt.kept)
			}

			if got := ControlPictures(tt.in, PictureStyles); got != tt.pictured {
				t.Errorf("ControlPictures(%q, PictureStyles) = %q; want %q", tt.in, got, tt.pictured)
			}
		})
	}
}

// TestControlPicturesWidth checks that every control takes one column once
// it is a picture, so a prompt can place its cursor by counting clusters.
func TestControlPicturesWidth(t *testing.T) {
	in := "\x1b[2J\ta\x7f"

	for _, r := range []Ruler{{}, {EastAsian: true}} {
		if got, want := r.Width(ControlPictures(in, PictureStyles)), 7; got != want {
			t.Errorf("%+v.Width(ControlPictures(%q, PictureStyles)) = %d; want %d", r, in, got, want)
		}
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
	const (
		rgb  = "\x1b[38;2;10;20;30m"
		href = "\x1b]8;;https://pterm.sh\x1b\\"
	)

	tests := []struct {
		name string
		seqs []string
		want string // the sequences that restore the state
	}{
		{"set", []string{red}, red},
		{"add", []string{red, bold}, red + bold},
		{"input order kept", []string{bold, red}, bold + red},
		{"reset", []string{red, reset}, ""},
		{"empty reset", []string{red, "\x1b[m"}, ""},
		{"double zero reset", []string{red, "\x1b[00m"}, ""},
		{"reset then set", []string{red, "\x1b[0;1m"}, bold},
		{"set then reset", []string{bold, "\x1b[31;0m"}, ""},
		{"empty parameter resets", []string{red, "\x1b[1;;4m"}, "\x1b[4m"},
		{"same slot replaced", []string{red, "\x1b[32m", "\x1b[94m"}, "\x1b[94m"},
		{"replaced slot moves last", []string{red, bold, "\x1b[32m"}, bold + "\x1b[32m"},
		{"split into slots", []string{"\x1b[1;31;42m"}, bold + red + "\x1b[42m"},
		{"default fg", []string{red, bold, "\x1b[39m"}, bold},
		{"default bg", []string{"\x1b[41m", "\x1b[49m"}, ""},
		{"default fg keeps bg", []string{"\x1b[31;41m", "\x1b[39m"}, "\x1b[41m"},
		{"closer without setter", []string{"\x1b[39m", "\x1b[22m"}, ""},
		{"bold and faint off", []string{bold, "\x1b[2m", red, "\x1b[22m"}, red},
		{"italic off", []string{"\x1b[3m", "\x1b[23m"}, ""},
		{"underline off", []string{"\x1b[4m", "\x1b[24m"}, ""},
		{"double underline replaces", []string{"\x1b[4m", "\x1b[21m"}, "\x1b[21m"},
		{"blink off", []string{"\x1b[5m", "\x1b[6m", "\x1b[25m"}, ""},
		{"reverse off", []string{"\x1b[7m", "\x1b[27m"}, ""},
		{"conceal off", []string{"\x1b[8m", "\x1b[28m"}, ""},
		{"strike off", []string{"\x1b[9m", "\x1b[29m"}, ""},
		{"font off", []string{"\x1b[11m", "\x1b[10m"}, ""},
		{"overline off", []string{"\x1b[53m", "\x1b[55m"}, ""},
		{"256 color black", []string{"\x1b[38;5;0m"}, "\x1b[38;5;0m"},
		{"rgb black", []string{"\x1b[48;2;0;0;0m"}, "\x1b[48;2;0;0;0m"},
		{"rgb then reset", []string{"\x1b[38;2;0;0;0;0m"}, ""},
		{"rgb then attribute", []string{"\x1b[38;2;10;20;30;1m"}, rgb + bold},
		{"rgb replaced", []string{rgb, "\x1b[38;5;9m", "\x1b[38;2;1;2;3m"}, "\x1b[38;2;1;2;3m"},
		{"underline color off", []string{"\x1b[58;5;1m", "\x1b[4m", "\x1b[59m"}, "\x1b[4m"},
		{"leading zeros", []string{"\x1b[038;05;1m", "\x1b[01m"}, "\x1b[038;05;1m\x1b[01m"},
		{"colon rgb", []string{"\x1b[38:2::255:0:0m"}, "\x1b[38:2::255:0:0m"},
		{"colon indexed then attribute", []string{"\x1b[38:5:1;4m"}, "\x1b[38:5:1m\x1b[4m"},
		{"colon color closed", []string{"\x1b[48:2::1:2:3m", "\x1b[49m"}, ""},
		{"curly underline", []string{"\x1b[4:3m"}, "\x1b[4:3m"},
		{"colon underline off", []string{"\x1b[4:3m", "\x1b[4:0m"}, ""},
		{"colon underline color", []string{"\x1b[58:2::1:2:3m", "\x1b[59m"}, ""},
		// A color that lacks arguments is kept as written, with everything
		// after it, because terminals disagree on what it means.
		{"truncated indexed color", []string{bold, "\x1b[38;5m"}, bold + "\x1b[38;5m"},
		{"truncated rgb", []string{"\x1b[1;38;2;1;2m"}, bold + "\x1b[38;2;1;2m"},
		{"color without selector", []string{"\x1b[38m"}, "\x1b[38m"},
		{"unknown color selector", []string{"\x1b[38;9;1m"}, "\x1b[38;9;1m"},
		{"unknown parameter", []string{"\x1b[99m", red}, "\x1b[99m" + red},
		{"unknown parameter once", []string{"\x1b[99m", red, "\x1b[99m"}, red + "\x1b[99m"},
		{"unknown parameter reset", []string{"\x1b[99m", reset}, ""},
		{"private csi m", []string{"\x1b[>4;2m"}, ""},
		{"open link", []string{href}, href},
		{"link with id", []string{"\x1b]8;id=1;https://pterm.sh\a"}, "\x1b]8;id=1;https://pterm.sh\a"},
		{"close link", []string{"\x1b]8;;https://pterm.sh\a", "\x1b]8;;\a"}, ""},
		{"link replaced", []string{"\x1b]8;;https://example.com\a", href}, href},
		{"link survives reset", []string{href, red, reset}, href},
		{"link before style", []string{red, href}, href + red},
		{"unterminated link", []string{"\x1b]8;;https://pterm.sh"}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var st style
			for _, seq := range tt.seqs {
				st.apply(seq)
			}

			if got := opened(&st); got != tt.want {
				t.Errorf("apply(%q) restores with %q; want %q", tt.seqs, got, tt.want)
			}
		})
	}
}

// TestStyleBounded feeds a style far more sequences than it has slots. What
// restores the state must not grow with their number.
func TestStyleBounded(t *testing.T) {
	var st style

	for i := range 100_000 {
		st.apply(fmt.Sprintf("\x1b[38;2;%d;%d;%dm", i%256, i/256%256, i%7))
		st.apply(fmt.Sprintf("\x1b[%dm", 1+i%9))
		st.apply(fmt.Sprintf("\x1b[%dm", 21+i%9))
		st.apply(fmt.Sprintf("\x1b[%dm", 110+i))
		st.apply("\x1b[38;5m")
		st.apply("\x1b[39m")
	}

	if got := opened(&st); len(got) > 256 {
		t.Errorf("state after 600000 sequences restores with %d bytes; want at most 256", len(got))
	}
}

func TestCloseLines(t *testing.T) {
	tests := []struct{ in, want string }{
		{"plain\ntext", "plain\ntext"},
		{red + "closed" + reset, red + "closed" + reset},
		{"x" + bold, "x" + bold + reset},
		{red + "a\nb" + reset, red + "a" + reset + "\n" + red + "b" + reset},
		{"\x1b]8;;u\x1b\\link", "\x1b]8;;u\x1b\\link" + linkClose},
		{"\x1b]8;;u\x1b\\a\nb\x1b]8;;\x1b\\", "\x1b]8;;u\x1b\\a" + linkClose + "\n\x1b]8;;u\x1b\\b\x1b]8;;\x1b\\"},
	}

	for _, tt := range tests {
		if got := CloseLines(tt.in); got != tt.want {
			t.Errorf("CloseLines(%q) = %q; want %q", tt.in, got, tt.want)
		}
	}
}
