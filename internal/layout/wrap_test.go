package layout

import "testing"

func TestWrap(t *testing.T) {
	tests := []struct {
		name  string
		in    string
		width int
		sp    Spaces
		want  string
	}{
		{"fits", "hello world", 20, KeepSpaces, "hello world"},
		{"exact", "hello world", 11, KeepSpaces, "hello world"},
		{"words", "the quick brown fox", 10, KeepSpaces, "the quick\nbrown fox"},
		{"newlines kept", "a b\n\nc d", 3, KeepSpaces, "a b\n\nc d"},
		{"keep inner spaces", "a  b   c", 20, KeepSpaces, "a  b   c"},
		{"collapse inner spaces", "a  b   c", 20, CollapseSpaces, "a b c"},
		{"keep indentation", "  indented text here", 10, KeepSpaces, "  indented\ntext here"},
		{"collapse indentation", "  indented text", 20, CollapseSpaces, "indented text"},
		{"drop spaces at break", "aaaa     bbbb", 6, KeepSpaces, "aaaa\nbbbb"},
		{"keep trailing that fits", "ab  ", 3, KeepSpaces, "ab "},
		{"collapse trailing", "ab  ", 3, CollapseSpaces, "ab"},
		{"indentation dropped for fitting word", "    abcdefgh", 10, KeepSpaces, "abcdefgh"},
		{"long word broken", "abcdefghij", 4, KeepSpaces, "abcd\nefgh\nij"},
		{"long word fills line", "ab cdefghij", 5, KeepSpaces, "ab cd\nefghi\nj"},
		{"long word after full line", "abcd efghijkl", 4, KeepSpaces, "abcd\nefgh\nijkl"},
		{"cjk", "日本語のテキスト", 6, KeepSpaces, "日本語\nのテキ\nスト"},
		{"cjk odd width", "日本語", 5, KeepSpaces, "日本\n語"},
		{"cjk mixed", "hello 日本語", 8, KeepSpaces, "hello 日\n本語"},
		{"zwj not split", "ab👩‍👩‍👧cd", 3, KeepSpaces, "ab\n👩‍👩‍👧\ncd"},
		{"break after emoji", "ab👍cd", 5, KeepSpaces, "ab👍\ncd"},
		{"combining not split", "cafe\u0301s", 4, KeepSpaces, "cafe\u0301\ns"},
		{"flags not split", "🇩🇪🇫🇷🇮🇹", 4, KeepSpaces, "🇩🇪🇫🇷\n🇮🇹"},
		{"wide grapheme in width 1", "a日b", 1, KeepSpaces, "a\n日\nb"},
		{"unknown width", "a b c", 0, KeepSpaces, "a b c"},
		{
			"style carried across break",
			red + "the quick brown" + reset + " fox", 9, KeepSpaces,
			red + "the quick" + reset + "\n" + red + "brown" + reset + " fox",
		},
		{
			"nested styles carried",
			red + "aa " + bold + "bb cc" + reset, 5, KeepSpaces,
			red + "aa " + bold + "bb" + reset + "\n" + red + bold + "cc" + reset,
		},
		{
			"style across hard newline",
			red + "ab\ncd" + reset, 10, KeepSpaces,
			red + "ab" + reset + "\n" + red + "cd" + reset,
		},
		{
			"style opened in space run",
			"aa " + red + "bb" + reset, 2, KeepSpaces,
			"aa\n" + red + "bb" + reset,
		},
		{
			"unclosed style closed",
			red + "aa bb", 2, KeepSpaces,
			red + "aa" + reset + "\n" + red + "bb" + reset,
		},
		{
			"link carried across break",
			link("https://pterm.sh", "read the docs"), 8, KeepSpaces,
			"\x1b]8;;https://pterm.sh\x1b\\read the" + linkClose + "\n\x1b]8;;https://pterm.sh\x1b\\docs" + linkClose,
		},
		{
			"long styled word broken",
			red + "abcdef" + reset, 3, KeepSpaces,
			red + "abc" + reset + "\n" + red + "def" + reset,
		},
		{"control kept", "a\x01b c", 3, KeepSpaces, "a\x01b\nc"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Ruler{}).Wrap(tt.in, tt.width, tt.sp); got != tt.want {
				t.Errorf("Wrap(%q, %d, %d) = %q; want %q", tt.in, tt.width, tt.sp, got, tt.want)
			}
		})
	}
}

func TestWrapEastAsian(t *testing.T) {
	r := Ruler{EastAsian: true}
	in := "── ──"

	if got, want := r.Wrap(in, 4, KeepSpaces), "──\n──"; got != want {
		t.Errorf("Wrap(%q, 4, KeepSpaces) = %q; want %q", in, got, want)
	}
}
