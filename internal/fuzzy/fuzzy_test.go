package fuzzy

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestMatch(t *testing.T) {
	tests := []struct {
		pattern, text string
		want          []int
		ok            bool
	}{
		{"", "anything", nil, true},
		{"", "", nil, true},
		{"a", "", nil, false},
		{"us", "us-east-1", []int{0, 1}, true},
		{"uswe", "us-west-2", []int{0, 1, 3, 4}, true},
		{"west", "us-west-2", []int{3, 4, 5, 6}, true},
		{"ew", "us-west-2", nil, false},
		{"US", "us-east-1", []int{0, 1}, true},
		{"us", "US-EAST-1", []int{0, 1}, true},
		{"ärger", "ÄRGER", []int{0, 2, 3, 4, 5}, true},
		{"σ", "ΑΣ", []int{2}, true},
		// Case folds through the upper case: the final sigma, the dotless
		// i and the long s match their plain letters.
		{"σ", "ας", []int{2}, true},
		{"i", "ı", []int{0}, true},
		{"s", "ſ", []int{0}, true},
		// Of two placements with the same score, a run wins over a gap,
		// and a gap starts at the closest match.
		{"B b", "B-B b-a", []int{2, 3, 4}, true},
		{"Ba", "Bbc B- a", []int{4, 7}, true},
		{"日本", "東京 日本語", []int{7, 10}, true},
		{"gb", "go build", []int{0, 3}, true},
		// The run "build" wins over the scattered b of "bucket".
		{"build", "bucket build", []int{7, 8, 9, 10, 11}, true},
		// The start of a word wins over a letter inside one.
		{"c", "abc cde", []int{4}, true},
		{"fb", "fooBar", []int{0, 3}, true},
		{"x", "\x1b[31mx", []int{5}, true},
	}

	for _, tt := range tests {
		m := NewMatcher(tt.pattern)

		score, got, ok := m.Match(tt.text)
		if ok != tt.ok || !slices.Equal(got, tt.want) {
			t.Errorf("Match(%q, %q) = %v, %t; want %v, %t", tt.pattern, tt.text, got, ok, tt.want, tt.ok)
		}

		if s, sok := m.Score(tt.text); s != score || sok != ok {
			t.Errorf("Score(%q, %q) = %d, %t; want %d, %t as Match", tt.pattern, tt.text, s, sok, score, ok)
		}
	}
}

func TestScoreOrder(t *testing.T) {
	// Each pattern ranks the first text above the second.
	tests := []struct {
		pattern, better, worse, why string
	}{
		{"us", "us-east-1", "eu-us-1", "a prefix beats a later word"},
		{"east", "us-east-1", "elastic-search-t", "a run beats scattered letters"},
		{"eb", "eu-backup", "webserver", "word starts beat letters inside words"},
		{"gb", "goBuild", "gobuild", "a camelCase hump is a word start"},
		{"api", "api", "rapid", "a prefix beats the inside of a word"},
		{"ab", "ab", "a-b", "a run beats a gap"},
		{"ac", "abc", "abbbbbc", "a short gap beats a long one"},
		{"ab", "a-b", "b-ab", "the start of the match weighs most"},
	}

	for _, tt := range tests {
		m := NewMatcher(tt.pattern)

		better, ok1 := m.Score(tt.better)
		worse, ok2 := m.Score(tt.worse)

		if !ok1 || !ok2 || better <= worse {
			t.Errorf("%s: Score(%q, %q) = %d, Score(%q, %q) = %d; want the first higher", tt.why, tt.pattern, tt.better, better, tt.pattern, tt.worse, worse)
		}
	}
}

func TestFilter(t *testing.T) {
	texts := []string{"eu-central-1", "eu-west-1", "us-east-1", "us-west-2", "ap-south-1"}

	tests := []struct {
		pattern string
		want    []int
	}{
		{"", []int{0, 1, 2, 3, 4}},
		{"us", []int{2, 3, 1}},
		{"west", []int{1, 3}},
		{"xyz", []int{}},
		{"1", []int{0, 1, 2, 4}},
	}

	for _, tt := range tests {
		got := Filter(tt.pattern, len(texts), func(i int) string { return texts[i] })
		if !slices.Equal(got, tt.want) {
			t.Errorf("Filter(%q) = %v; want %v", tt.pattern, got, tt.want)
		}
	}

	if got := Filter("", -1, nil); len(got) != 0 {
		t.Errorf("Filter of -1 texts = %v; want none", got)
	}
}

func TestFilterKeepsTheOrderOfEqualScores(t *testing.T) {
	texts := []string{"b-x", "a-x", "c-x", "x"}

	// Every text matches x at a word start except the last, where x is a
	// prefix and scores higher.
	got := Filter("x", len(texts), func(i int) string { return texts[i] })
	if want := []int{3, 0, 1, 2}; !slices.Equal(got, want) {
		t.Errorf("Filter(x) = %v; want %v", got, want)
	}
}

func TestMatchLongText(t *testing.T) {
	// 3,000 by 10,000 cells is past the table that Match keeps, so the
	// positions are the leftmost placement.
	pattern, text := strings.Repeat("a", 3000), strings.Repeat("ab", 5000)
	m := NewMatcher(pattern)

	score, positions, ok := m.Match(text)
	if !ok || len(positions) != 3000 || positions[0] != 0 || positions[2999] != 5998 {
		t.Fatalf("Match of %d by %d = %d positions from %v, %t; want 3000 from 0 to 5998", len(pattern), len(text), len(positions), positions[:1], ok)
	}

	if s, _ := m.Score(text); s != score {
		t.Errorf("Match score = %d; want the score of Score, %d", score, s)
	}
}

func TestZeroMatcher(t *testing.T) {
	var m Matcher

	if s, ok := m.Score("text"); s != 0 || !ok {
		t.Errorf("zero Matcher: Score = %d, %t; want 0, true", s, ok)
	}

	if !m.Empty() {
		t.Errorf("zero Matcher: Empty = false; want true")
	}
}

// FuzzMatch checks that a match is a subsequence of the text, that the
// positions point at the characters of the pattern in order, and that
// Score agrees with Match.
func FuzzMatch(f *testing.F) {
	f.Add("us", "us-east-1")
	f.Add("ÄR", "ärger ÄRGER")
	f.Add("ΣΣ", "σς")
	f.Add("aa", "a\xffa")
	f.Add("", "")

	f.Fuzz(func(t *testing.T, pattern, text string) {
		m := NewMatcher(pattern)

		score, positions, ok := m.Match(text)
		if s, sok := m.Score(text); s != score || sok != ok {
			t.Fatalf("Score(%q, %q) = %d, %t; Match gave %d, %t", pattern, text, s, sok, score, ok)
		}

		if ok != subsequence(pattern, text) {
			t.Fatalf("Match(%q, %q) ok = %t; want %t", pattern, text, ok, !ok)
		}

		if !ok {
			return
		}

		want := []rune(pattern)
		if len(positions) != len(want) && len(want) > 0 {
			t.Fatalf("Match(%q, %q) = %d positions; want %d", pattern, text, len(positions), len(want))
		}

		last := -1

		for i, pos := range positions {
			r, _ := utf8.DecodeRuneInString(text[pos:])
			if pos <= last || fold(r) != fold(want[i]) {
				t.Fatalf("Match(%q, %q) positions %v: %d is %q, want %q after %d", pattern, text, positions, pos, r, want[i], last)
			}

			last = pos
		}
	})
}

// subsequence is the plain check that pattern is a subsequence of text.
func subsequence(pattern, text string) bool {
	p := []rune(pattern)
	for _, r := range text {
		if len(p) > 0 && fold(r) == fold(p[0]) {
			p = p[1:]
		}
	}

	return len(p) == 0
}

// options returns n option labels like those of a long select.
func options(n int) []string {
	words := []string{"api", "web", "worker", "cron", "db", "cache", "queue", "auth", "billing", "search"}
	regions := []string{"eu-central-1", "eu-west-1", "us-east-1", "us-west-2", "ap-south-1"}

	texts := make([]string, n)
	for i := range texts {
		texts[i] = fmt.Sprintf("%s-%s-%d.%s", words[i%len(words)], words[(i/7)%len(words)], i, regions[i%len(regions)])
	}

	return texts
}

func BenchmarkFilter(b *testing.B) {
	texts := options(100_000)

	for _, pattern := range []string{"w", "wkus", "billing-search", strings.Repeat("e", 8)} {
		b.Run(pattern, func(b *testing.B) {
			for b.Loop() {
				Filter(pattern, len(texts), func(i int) string { return texts[i] })
			}
		})
	}
}
