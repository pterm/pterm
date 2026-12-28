package pterm

import (
	"io"
	"strings"
	"testing"

	"github.com/pterm/pterm/internal/layout"
	"github.com/pterm/pterm/internal/vttest"
)

// project is the tree of the style guide.
var project = []Node{{Text: "api", Children: []Node{
	{Text: "cmd", Children: []Node{{Text: "server", Hint: "main package"}}},
	{Text: "internal", Children: []Node{
		{Text: "http", Hint: "handlers and middleware"},
		{Text: "store", Hint: "postgres access, migrations and the queries that every handler shares"},
	}},
	{Text: "go.mod"},
	{Text: "README.md"},
}}}

func TestTreeSnapshots(t *testing.T) {
	snapshotView(t, "project", NewTree(project))
	snapshotView(t, "roots", NewTree([]Node{
		{Text: "doctor", Hint: "diagnostics"},
		{Text: "server", Hint: "manage servers", Children: []Node{{Text: "start"}, {Text: "stop"}}},
	}))
}

func TestTreeLayout(t *testing.T) {
	tests := []struct {
		name  string
		tree  Tree
		width int
		want  string
	}{
		{"no roots", NewTree(nil), 80, ""},
		{"a root alone", NewTree([]Node{{Text: "api"}}), 80, "api"},
		{
			"branches", NewTree(project), 0,
			"api\n├─ cmd\n│  └─ server  main package\n├─ internal\n│  ├─ http  handlers and middleware\n" +
				"│  └─ store  postgres access, migrations and the queries that every handler shares\n├─ go.mod\n└─ README.md",
		},
		{"several roots", NewTree([]Node{{Text: "a", Children: []Node{{Text: "b"}}}, {Text: "c"}}), 80, "a\n└─ b\nc"},
		{"an empty entry is its branch", NewTree([]Node{{Text: "a", Children: []Node{{}, {}}}}), 80, "a\n├─\n└─"},
		{"an empty root is an empty line", NewTree([]Node{{Children: []Node{{Text: "b"}}}}), 80, "\n└─ b"},
		{"a hint behind a root", NewTree([]Node{{Text: "a", Hint: "h"}}), 80, "a  h"},
		{
			"a text wraps under itself beside the stems", NewTree([]Node{{Text: "a", Children: []Node{{Text: "one two three"}, {Text: "b"}}}}), 12,
			"a\n├─ one two\n│  three\n└─ b",
		},
		{"the last entry wraps without a stem", NewTree([]Node{{Text: "a", Children: []Node{{Text: "one two three"}}}}), 12, "a\n└─ one two\n   three"},
		{"lines of a text", NewTree([]Node{{Text: "a", Children: []Node{{Text: "one\ntwo"}, {Text: "b"}}}}), 80, "a\n├─ one\n│  two\n└─ b"},
		{"a root wraps under itself", NewTree([]Node{{Text: "one two three"}}), 8, "one two\nthree"},
		{
			"deep entries are cut instead of wrapped on a narrow canvas",
			NewTree([]Node{{Text: "a", Children: []Node{{Text: "b", Children: []Node{{Text: "one two three"}}}}}}), 10,
			"a\n└─ b\n   └─ one…",
		},
		{
			"seven cells behind the branch lines are cut",
			NewTree([]Node{{Text: "a", Children: []Node{{Text: "b", Children: []Node{{Text: "one two three"}}}}}}), 13,
			"a\n└─ b\n   └─ one tw…",
		},
		{
			"eight cells behind the branch lines wrap",
			NewTree([]Node{{Text: "a", Children: []Node{{Text: "b", Children: []Node{{Text: "one two three"}}}}}}), 14,
			"a\n└─ b\n   └─ one two\n      three",
		},
		{"an unknown width wraps nothing", NewTree([]Node{{Text: "a", Children: []Node{{Text: strings.Repeat("x ", 50)}}}}), 0, "a\n└─ " + strings.TrimSpace(strings.Repeat("x ", 50))},
		{"text is cleaned", NewTree([]Node{{Text: "a\tb\x1b[2K", Hint: "c\nd"}}), 80, "a       b  c d"},
		{"wide characters", NewTree([]Node{{Text: "日本", Children: []Node{{Text: "語"}}}}), 80, "日本\n└─ 語"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.tree.View(Canvas{}.WithWidth(tt.width)); got != tt.want {
				t.Errorf("View at width %d:\n%q\nwant:\n%q", tt.width, got, tt.want)
			}
		})
	}
}

func TestTreeLooks(t *testing.T) {
	ascii := pinned(io.Discard).WithGlyphs(GlyphsASCII()).Canvas()
	want := "a\n|- b\n|  `- c\n`- d"

	if got := NewTree([]Node{{Text: "a", Children: []Node{{Text: "b", Children: []Node{{Text: "c"}}}, {Text: "d"}}}}).View(ascii); got != want {
		t.Errorf("a tree in ASCII:\n%s\nwant:\n%s", got, want)
	}

	c := variantOutput(nil, vttest.Variant{Colors: vttest.TrueColor, Width: 80}).Canvas()
	got := NewTree([]Node{{Text: "a", Children: []Node{{Text: "b", Hint: "h"}}}}).View(c)
	want = c.SprintStyle(Style{bold: true}, "a") + "\x1b[0m\n" + c.Sprint(ToneBorder, "└─ ") + "\x1b[0mb" + hintGap + c.Sprint(ToneFaint, "h") + "\x1b[0m"

	if got != want {
		t.Errorf("a colored tree = %q; want a bold root, border lines and a faint hint, %q", got, want)
	}
}

func TestNewTreeFromIndented(t *testing.T) {
	text := "\nsrc\n  cmd\n    main.go\n  internal\n\nREADME.md\n"
	want := "src\n├─ cmd\n│  └─ main.go\n└─ internal\nREADME.md"

	if got := NewTreeFromIndented(text).View(Canvas{}); got != want {
		t.Errorf("NewTreeFromIndented(%q):\n%s\nwant:\n%s", text, got, want)
	}

	if got, want := NewTreeFromIndented("a\n\tb\n  \tc\n    d").View(Canvas{}), "a\n├─ b\n├─ c\n└─ d"; got != want {
		t.Errorf("NewTreeFromIndented with tabs and spaces:\n%s\nwant:\n%s", got, want)
	}

	if got := NewTreeFromIndented("").View(Canvas{}); got != "" {
		t.Errorf("NewTreeFromIndented(\"\") = %q; want nothing", got)
	}
}

func TestTreeMany(t *testing.T) {
	wide := Node{Text: "root"}
	for range 10000 {
		wide.Children = append(wide.Children, Node{Text: "x"})
	}

	if got := NewTree([]Node{wide}).View(Canvas{}.WithWidth(80)); strings.Count(got, "\n") != 10000 {
		t.Errorf("a tree of 10001 entries has %d lines", strings.Count(got, "\n")+1)
	}

	deep := Node{Text: "leaf"}
	for range 500 {
		deep = Node{Text: "level", Children: []Node{deep}}
	}

	for _, width := range []int{0, 40, 1} {
		got := NewTree([]Node{deep}).View(Canvas{}.WithWidth(width))
		// At width 1 the root wraps letter by letter; every other entry is cut.
		if lines := strings.Count(got, "\n") + 1; width > 1 && lines != 501 {
			t.Errorf("a tree 501 levels deep at width %d has %d lines", width, lines)
		}

		for line := range strings.SplitSeq(got, "\n") {
			if w := (layout.Ruler{}).Width(line); width > 0 && w > width {
				t.Fatalf("a line of %d cells in a deep tree at width %d: %q", w, width, line)
			}
		}
	}
}

func FuzzTree(f *testing.F) {
	f.Add("api", "cmd", "main package", 40)
	f.Add("日本語のテキスト", "\x1b[31mred\x1b[0m", "line\nbreak", 12)
	f.Add("\x00", "\x1b[2K\r", "\xff", 1)

	f.Fuzz(func(t *testing.T, a, b, hint string, width int) {
		width = min(max(width, 0), 120)
		tree := NewTree([]Node{{Text: a, Hint: hint, Children: []Node{{Text: b, Children: []Node{{Text: a, Hint: hint}}}, {Text: b}}}})

		got := tree.View(Canvas{}.WithWidth(width))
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
