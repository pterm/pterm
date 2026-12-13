package vttest

import (
	"fmt"
	"strings"
	"testing"
)

func TestDiff(t *testing.T) {
	tests := []struct {
		name, want, got, diff string
	}{
		{"equal", "a\nb", "a\nb", ""},
		{
			"changed line",
			"a\nb\nc", "a\nB\nc",
			"@@ -1,3 +1,3 @@\n a\n-b\n+B\n c\n",
		},
		{
			"inserted line",
			"a\nc", "a\nb\nc",
			"@@ -1,2 +1,3 @@\n a\n+b\n c\n",
		},
		{
			"deleted line",
			"a\nb\nc", "a\nc",
			"@@ -1,3 +1,2 @@\n a\n-b\n c\n",
		},
		{
			"from empty",
			"", "a",
			"@@ -1 +1 @@\n-\n+a\n",
		},
		{
			"trailing spaces",
			"a  ", "a",
			"@@ -1 +1 @@\n-a··\n+a\n",
		},
		{
			"escapes",
			"\x1b[31mx", "\x1b[32mx",
			"@@ -1 +1 @@\n-␛[31mx\n+␛[32mx\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Diff(tt.want, tt.got); got != tt.diff {
				t.Errorf("%s: Diff(%q, %q) =\n%s\nwant\n%s", tt.name, tt.want, tt.got, got, tt.diff)
			}
		})
	}
}

func TestDiffHunks(t *testing.T) {
	var lines []string
	for i := 1; i <= 20; i++ {
		lines = append(lines, fmt.Sprint(i))
	}

	want := strings.Join(lines, "\n")
	lines[1] = "two"
	lines[17] = "eighteen"
	got := strings.Join(lines, "\n")

	diff := "@@ -1,5 +1,5 @@\n 1\n-2\n+two\n 3\n 4\n 5\n" +
		"@@ -15,6 +15,6 @@\n 15\n 16\n 17\n-18\n+eighteen\n 19\n 20\n"
	if d := Diff(want, got); d != diff {
		t.Errorf("Diff(1..20, two changes) =\n%s\nwant\n%s", d, diff)
	}
}

func TestDiffLarge(t *testing.T) {
	// Above the table limit every line is replaced, which is still a valid
	// diff, just not a minimal one.
	a := strings.Repeat("a\n", 3000)
	b := strings.Repeat("b\n", 3000)

	d := Diff(a, b)
	if got, want := strings.Count(d, "\n-"), 3000; got < want {
		t.Errorf("Diff of two 3000-line texts removed %d lines; want at least %d", got, want)
	}
}
