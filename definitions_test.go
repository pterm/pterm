package pterm

import (
	"strings"
	"testing"

	"github.com/pterm/pterm/internal/layout"
	"github.com/pterm/pterm/internal/vttest"
)

// flags are the definitions of the style guide.
var flags = []Pair{
	{Key: "--env <name>", Value: "Environment to deploy to. Defaults to the one named in acme.toml."},
	{Key: "--replicas <n>", Value: "Number of instances to run. The rollout replaces them one at a time, so a single replica means a short gap in service."},
	{Key: "-y, --yes", Value: "Answer every confirmation with yes."},
}

func TestDefinitionsSnapshots(t *testing.T) {
	snapshotView(t, "flags", NewDefinitions(flags))
}

func TestDefinitionsLayout(t *testing.T) {
	tests := []struct {
		name  string
		defs  Definitions
		width int
		want  string
	}{
		{"no terms", NewDefinitions(nil), 80, ""},
		{"terms padded to the longest", NewDefinitions(flags[1:]), 0, "--replicas <n>   " + flags[1].Value.(string) + "\n-y, --yes        Answer every confirmation with yes."},
		{
			"a description wraps in its column", NewDefinitions(flags[:1]), 60,
			"--env <name>   Environment to deploy to. Defaults to the one\n               named in acme.toml.",
		},
		{
			"at 80 columns at most", NewDefinitions(flags[1:2]), 200,
			"--replicas <n>   Number of instances to run. The rollout replaces them one at a\n                 time, so a single replica means a short gap in service.",
		},
		{
			"fewer than 24 columns put a description below its term", NewDefinitions(flags[:1]), 38,
			"--env <name>\n    Environment to deploy to. Defaults\n    to the one named in acme.toml.",
		},
		{"24 columns are enough", NewDefinitions([]Pair{{Key: "-a", Value: "x"}}), 29, "-a   x"},
		{"the hint is not shown", NewDefinitions([]Pair{{Key: "-a", Value: "x", Hint: "h"}}), 80, "-a   x"},
		{"a term alone", NewDefinitions([]Pair{{Key: "-a", Value: "x"}, {Key: "Global flags"}}), 80, "-a   x\nGlobal flags"},
		{"a description alone", NewDefinitions([]Pair{{Key: "-a", Value: "x"}, {Value: "See also acme help"}}), 80, "-a   x\nSee also acme help"},
		{"a nil pointer Viewer reads <nil>", NewDefinitions([]Pair{{Key: "-a", Value: (*widthViewer)(nil)}}), 80, "-a   <nil>"},
		{"a Viewer gets the description column", NewDefinitions([]Pair{{Key: "-a", Value: widthViewer{}}}), 100, "-a   [75]"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.defs.View(Canvas{}.WithWidth(tt.width)); got != tt.want {
				t.Errorf("View at width %d:\n%q\nwant:\n%q", tt.width, got, tt.want)
			}
		})
	}
}

func TestDefinitionsColors(t *testing.T) {
	c := variantOutput(nil, vttest.Variant{Colors: vttest.TrueColor, Width: 80}).Canvas()

	if got, want := NewDefinitions([]Pair{{Key: "-a", Value: "x"}}).View(c), c.Sprint(ToneAccent, "-a")+"\x1b[0m   x"; got != want {
		t.Errorf("a colored definition = %q; want the term in the accent tone, %q", got, want)
	}
}

func FuzzDefinitions(f *testing.F) {
	f.Add("--env <name>", "Environment to deploy to.", "-y", "line\nbreak", 40)
	f.Add("日本語", "\x1b[31mred\x1b[0m", "", "", 12)
	f.Add("\t", "\x1b[2K\r", "\x00", "\xff", 1)

	f.Fuzz(func(t *testing.T, k1, v1, k2, v2 string, width int) {
		width = min(max(width, 0), 120)
		got := NewDefinitions([]Pair{{Key: k1, Value: v1}, {Key: k2, Value: v2}}).View(Canvas{}.WithWidth(width))
		vttest.NoEscapes(t, got)

		if width == 0 {
			return
		}

		for line := range strings.SplitSeq(got, "\n") {
			if w := (layout.Ruler{}).Width(line); w > width {
				t.Fatalf("a line of %d cells at width %d: %q", w, width, line)
			}
		}
	})
}
