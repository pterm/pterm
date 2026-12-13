package layout

import (
	"strings"
	"testing"
)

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
		{"long accented word broken", "ab éèàùâêîôû", 5, KeepSpaces, "ab éè\nàùâêî\nôû"},
		{"long word with marks broken", "x a\u0301b\u0301c\u0301d\u0301e\u0301f\u0301g\u0301h\u0301i\u0301j\u0301", 4, KeepSpaces, "x a\u0301b\u0301\nc\u0301d\u0301e\u0301f\u0301\ng\u0301h\u0301i\u0301j\u0301"},
		{"ascii before a mark", "abcde\u0301 f", 5, KeepSpaces, "abcde\u0301\nf"},
		{"long styled word broken twice", red + "abcdefghijkl" + reset + " m", 5, KeepSpaces, red + "abcde" + reset + "\n" + red + "fghij" + reset + "\n" + red + "kl" + reset + " m"},
		{"control inside a word", "ab\x01cd ef", 4, KeepSpaces, "ab\x01cd\nef"},
		{"styled spaces collapse", "a " + red + "  " + reset + " b", 9, CollapseSpaces, "a " + red + reset + "b"},
		{"prepend mark", "ab \u060012 c", 4, KeepSpaces, "ab\n\u060012 c"},
		{"prepend mark before wide", "\u0600日本", 2, KeepSpaces, "\u0600日\n本"},
		{
			"closed color not carried",
			red + "word\x1b[39m " + red + "word\x1b[39m " + red + "word\x1b[39m", 5, KeepSpaces,
			red + "word\x1b[39m" + reset + "\n" + red + "word\x1b[39m" + reset + "\n" + red + "word\x1b[39m" + reset,
		},
		{
			"closed attribute not carried",
			bold + "aa\x1b[22m bb", 2, KeepSpaces,
			bold + "aa\x1b[22m" + reset + "\nbb",
		},
		{
			"replaced color carried once",
			red + "aa \x1b[32mbb cc" + reset, 2, KeepSpaces,
			red + "aa" + reset + "\n\x1b[32mbb" + reset + "\n\x1b[32mcc" + reset,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Ruler{}).Wrap(tt.in, tt.width, tt.sp); got != tt.want {
				t.Errorf("Wrap(%q, %d, %d) = %q; want %q", tt.in, tt.width, tt.sp, got, tt.want)
			}
		})
	}
}

func TestWrapHyphensAndSlashes(t *testing.T) {
	tests := []struct {
		name  string
		in    string
		width int
		want  string
	}{
		{"after hyphens", "state-of-the-art design", 8, "state-\nof-the-\nart\ndesign"},
		{"fits whole", "state-of-the-art", 16, "state-of-the-art"},
		{"after slashes", "/usr/local/share/doc", 11, "/usr/local/\nshare/doc"},
		{"after a run", "either--or and//or", 8, "either--\nor and//\nor"},
		{"collapse", "a  well-known   fact", 6, "a\nwell-\nknown\nfact"},
		{"not after a leading hyphen", "x --verbose-mode", 10, "x\n--verbose-\nmode"},
		{"not after a lone hyphen", "a - b -c", 3, "a -\nb\n-c"},
		{"not before a digit", "covid-19 1/2 a-1 b", 8, "covid-19\n1/2 a-1\nb"},
		{"not before punctuation", "ab <br/> cd", 7, "ab\n<br/>\ncd"},
		{"not after punctuation", "ab </em> cd", 7, "ab\n</em>\ncd"},
		{"not at the end of a word", "ab- cd/ ef", 4, "ab-\ncd/\nef"},
		{"after a digit", "v2-beta", 4, "v2-\nbeta"},
		{"letters of other scripts", "über-größe", 6, "über-\ngröße"},
		{"url kept whole", "a https://a.io/x-y/z b", 18, "a\nhttps://a.io/x-y/z\nb"},
		{"word after a url breaks again", "x://y-z a-b", 7, "x://y-z\na-b"},
		{"scheme inside a link target is no url", link("https://pterm.sh", "well-known"), 6, "\x1b]8;;https://pterm.sh\x1b\\well-" + linkClose + "\n\x1b]8;;https://pterm.sh\x1b\\known" + linkClose},
		{"style closed before the break", red + "well-" + reset + "known", 6, red + "well-" + reset + "\nknown"},
		{"style opened before the break", "well-" + red + "known" + reset, 6, "well-" + red + reset + "\n" + red + "known" + reset},
		{"hyphen after a wide cluster", "日本-語", 4, "日\n本-\n語"},
		{"long part keeps its hyphen", "abcdefgh-ij", 8, "abcdefg\nh-ij"},
		{"long part keeps its hyphens", "abcdefgh--ij", 8, "abcdefg\nh--ij"},
		{"hyphens wider than a line", "ab------cd", 4, "ab--\n----\ncd"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Ruler{}).Wrap(tt.in, tt.width, CollapseSpaces); got != tt.want {
				t.Errorf("Wrap(%q, %d, CollapseSpaces) = %q; want %q", tt.in, tt.width, got, tt.want)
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

// TestStyledSize checks that the output stays proportional to the input when
// a text sets and closes styles all the way through. Each output line may add
// what restores and closes one style, and nothing that grows with the number
// of sequences before it.
func TestStyledSize(t *testing.T) {
	var closers strings.Builder
	for range 8000 {
		closers.WriteString(red + "word\x1b[39m " + bold + "word\x1b[22m ")
	}

	inputs := []struct {
		name string
		s    string
	}{
		{"single closers", closers.String()},
		{"gradient", gradient(32000)},
	}

	const perLine = 64

	var r Ruler

	for _, in := range inputs {
		t.Run(in.name, func(t *testing.T) {
			out := r.Wrap(in.s, 80, KeepSpaces)
			if limit := len(in.s) + perLine*(strings.Count(out, "\n")+1); len(out) > limit {
				t.Errorf("Wrap of %d bytes returns %d bytes; want at most %d", len(in.s), len(out), limit)
			}

			if out := r.Truncate(in.s, 80, "…", End); len(out) > len(in.s) {
				t.Errorf("Truncate of %d bytes returns %d bytes; want fewer", len(in.s), len(out))
			}

			if out := r.Pad(in.s, 80, Start); len(out) > len(in.s) {
				t.Errorf("Pad of %d bytes returns %d bytes; want fewer", len(in.s), len(out))
			}

			if out := r.Slice(in.s, 31000, 31010); len(out) > 1024 {
				t.Errorf("Slice of 10 columns returns %d bytes; want at most 1024", len(out))
			}
		})
	}
}
