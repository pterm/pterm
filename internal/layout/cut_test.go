package layout

import (
	"fmt"
	"testing"
)

func TestSlice(t *testing.T) {
	tests := []struct {
		in         string
		start, end int
		want       string
	}{
		{"hello world", 0, 5, "hello"},
		{"hello world", 6, 11, "world"},
		{"hello", 2, 100, "llo"},
		{"hello", -3, 2, "he"},
		{"hello", 3, 1, ""},
		{"日本語", 0, 3, "日"},
		{"日本語", 1, 6, "本語"},
		{"日本語", 1, 5, "本"},
		{"e\u0301te\u0301", 1, 3, "te\u0301"},
		{"a👩‍👩‍👧b", 1, 3, "👩‍👩‍👧"},
		{"a👩‍👩‍👧b", 2, 4, "b"},
		{"🇩🇪🇫🇷", 2, 4, "🇫🇷"},
		{red + "hello" + reset, 1, 3, red + "el" + reset},
		{red + "he" + bold + "llo" + reset, 3, 5, red + bold + "lo" + reset},
		{"ab" + red + "cd" + reset + "ef", 0, 3, "ab" + red + "c" + reset},
		{"ab" + red + "cd" + reset + "ef", 4, 6, "ef"},
		{link("https://pterm.sh", "docs"), 1, 3, "\x1b]8;;https://pterm.sh\x1b\\oc" + linkClose},
		{"\x1b[2Kab", 0, 2, "\x1b[2Kab"},
		{"ab\x1b[2Kcd", 3, 4, "d"},
		{red + "ab\ncd" + reset, 1, 2, red + "b" + reset + "\n" + red + "d" + reset},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%q", tt.in), func(t *testing.T) {
			if got := (Ruler{}).Slice(tt.in, tt.start, tt.end); got != tt.want {
				t.Errorf("Slice(%q, %d, %d) = %q; want %q", tt.in, tt.start, tt.end, got, tt.want)
			}
		})
	}
}

func TestTruncate(t *testing.T) {
	tests := []struct {
		name  string
		in    string
		width int
		tail  string
		at    Align
		want  string
	}{
		{"fits", "hello", 5, "…", End, "hello"},
		{"end", "hello world", 8, "…", End, "hello w…"},
		{"start", "hello world", 8, "…", Start, "…o world"},
		{"center", "hello world", 8, "…", Center, "hell…rld"},
		{"three dots", "hello world", 8, "...", End, "hello..."},
		{"no tail", "hello world", 5, "", End, "hello"},
		{"tail wider than width", "hello world", 2, "...", End, ".."},
		{"width 1", "hello", 1, "…", End, "…"},
		{"unknown width", "hello", 0, "…", End, "hello"},
		{"cjk end", "日本語テキスト", 7, "…", End, "日本語…"},
		{"cjk boundary", "日本語テキスト", 6, "…", End, "日本…"},
		// テ straddles the cut, so the result is one column short.
		{"cjk start", "日本語テキスト", 6, "…", Start, "…スト"},
		{"zwj kept whole", "ab👩‍👩‍👧cd", 4, "…", End, "ab…"},
		{"combining kept", "cafe\u0301 au lait", 5, "…", End, "cafe\u0301…"},
		{"flags kept whole", "🇩🇪🇫🇷🇮🇹", 5, "…", End, "🇩🇪🇫🇷…"},
		{"styled end", red + "hello world" + reset, 6, "…", End, red + "hello" + reset + "…"},
		{"styled start", red + "hello world" + reset, 6, "…", Start, "…" + red + "world" + reset},
		{"unclosed style", red + "hello world", 6, "…", End, red + "hello" + reset + "…"},
		{"cut inside nested", red + "ab" + bold + "cd" + reset + "ef", 4, "…", End, red + "ab" + bold + "c" + reset + "…"},
		{"link end", link("https://pterm.sh", "documentation"), 5, "…", End, "\x1b]8;;https://pterm.sh\x1b\\docu" + linkClose + "…"},
		{"link start", "see " + link("https://pterm.sh", "docs"), 4, "…", Start, "…\x1b]8;;https://pterm.sh\x1b\\ocs" + linkClose},
		{"styled tail", "hello world", 6, "\x1b[2m…" + reset, End, "hello\x1b[2m…" + reset},
		{"styled fitting line closed", red + "hi", 6, "…", End, red + "hi" + reset},
		{"multi-line", "short\na much longer line", 8, "…", End, "short\na much …"},
		{"prepend mark", "no \u0600123456", 6, "…", End, "no \u060012…"},
		{"style carried", red + "first\nsecond line" + reset, 4, "…", End, red + "fir" + reset + "…\n" + red + "sec" + reset + "…"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Ruler{}).Truncate(tt.in, tt.width, tt.tail, tt.at); got != tt.want {
				t.Errorf("Truncate(%q, %d, %q, %d) = %q; want %q", tt.in, tt.width, tt.tail, tt.at, got, tt.want)
			}
		})
	}
}

func TestTruncateEastAsian(t *testing.T) {
	r := Ruler{EastAsian: true}
	in := "──────"

	if got, want := r.Truncate(in, 7, "…", End), "──…"; got != want {
		t.Errorf("Truncate(%q, 7, %q, End) = %q; want %q", in, "…", got, want)
	}
}

// TestNoEmptyHyperlink cuts text right where a hyperlink starts. A link
// that got none of its text onto a line is not opened there.
func TestNoEmptyHyperlink(t *testing.T) {
	var r Ruler

	const (
		open = "\x1b]8;;https://pterm.sh\x1b\\"
		uri  = "https://pterm.sh"
	)

	tests := []struct {
		name string
		got  string
		want string
	}{
		{"truncate end", r.Truncate("ab"+link(uri, "cdef"), 3, "…", End), "ab…"},
		{"truncate center", r.Truncate("ab"+link(uri, "cdefghij"), 4, "…", Center), "ab…" + open + "j" + linkClose},
		{"truncate start", r.Truncate(link(uri, "abcd")+"ef", 3, "…", Start), "…ef"},
		{"pad", r.Pad("ab"+link(uri, "cd"), 2, Start), "ab"},
		{"slice", r.Slice("ab"+link(uri, "cd")+"ef", 0, 2), "ab"},
		{"slice after", r.Slice("ab"+link(uri, "cd")+"ef", 4, 6), "ef"},
		{"wrap", r.Wrap("ab"+link(uri, "cd"), 2, KeepSpaces), "ab\n" + open + "cd" + linkClose},
		{"link without text", r.Pad("a"+link(uri, "")+"b", 2, Start), "ab"},
		{"link replaced before text", r.Pad("a\x1b]8;;https://example.com\x1b\\"+link(uri, "b"), 2, Start), "a" + open + "b" + linkClose},
		{"link replaced after text", r.Pad("\x1b]8;;https://example.com\x1b\\a"+link(uri, "b"), 2, Start), "\x1b]8;;https://example.com\x1b\\a" + open + "b" + linkClose},
		{"link replaced at the cut", r.Pad("\x1b]8;;https://example.com\x1b\\a"+link(uri, "b"), 1, Start), "\x1b]8;;https://example.com\x1b\\a" + linkClose},
		{"close without link", r.Pad("a"+linkClose+"b", 2, Start), "ab"},
		{"link kept", r.Pad("a"+link(uri, "b")+"c", 3, Start), "a" + open + "b" + linkClose + "c"},
		{"bel terminator kept", r.Pad("\x1b]8;;https://pterm.sh\ab\x1b]8;;\ac", 2, Start), "\x1b]8;;https://pterm.sh\ab\x1b]8;;\ac"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got %q; want %q", tt.got, tt.want)
			}
		})
	}
}

func TestClusters(t *testing.T) {
	type cluster struct {
		text, open, close string
		paints            bool
	}

	tests := []struct {
		in   string
		want []cluster
	}{
		{"", nil},
		{"ab", []cluster{{"a", "", "", false}, {"b", "", "", false}}},
		{red + "1" + reset + "2", []cluster{{"1", red, reset, false}, {"2", "", "", false}}},
		{"\x1b[1mm", []cluster{{"m", "\x1b[1m", reset, false}}},
		{"\x1b[38;2;35;206;197m7", []cluster{{"7", "\x1b[38;2;35;206;197m", reset, false}}},
		{"\x1b[41m \x1b[49m", []cluster{{" ", "\x1b[41m", reset, true}}},
		{"é" + bold + "日", []cluster{{"é", "", "", false}, {"日", bold, reset, false}}},
		{
			link("http://example.com", "lm"),
			[]cluster{
				{"l", "\x1b]8;;http://example.com\x1b\\", linkClose, false},
				{"m", "\x1b]8;;http://example.com\x1b\\", linkClose, false},
			},
		},
		{red + "\x1b]8;;u\x1b\\x", []cluster{{"x", "\x1b]8;;u\x1b\\" + red, reset + linkClose, false}}},
		{"a\x1b[2Kb", []cluster{{"a", "", "", false}, {"b", "", "", false}}},
	}

	for _, tt := range tests {
		var got []cluster

		for cl := range (Ruler{}).Clusters(tt.in) {
			got = append(got, cluster{cl.Text, cl.Open, cl.Close, cl.Paints})
		}

		if fmt.Sprint(got) != fmt.Sprint(tt.want) {
			t.Errorf("Clusters(%q) = %v; want %v", tt.in, got, tt.want)
		}
	}

	for cl := range (Ruler{}).Clusters("abc") {
		if cl.Text != "a" {
			t.Errorf("Clusters went on after yield returned false, at %q", cl.Text)
		}

		break
	}
}
