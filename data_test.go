package pterm

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"
)

// widthViewer renders as the width of the canvas it gets, so a test sees
// how much room a printer hands a nested Viewer.
type widthViewer struct{}

func (widthViewer) View(c Canvas) string { return fmt.Sprintf("[%d]", c.Width()) }

func TestDurationValue(t *testing.T) {
	tests := []struct {
		in   time.Duration
		want string
	}{
		{0, "0s"},
		{500 * time.Microsecond, "500µs"},
		{850 * time.Millisecond, "850ms"},
		{999*time.Millisecond + 999*time.Microsecond, "999ms"},
		{time.Second, "1s"},
		{3200 * time.Millisecond, "3.2s"},
		{3290 * time.Millisecond, "3.2s"},
		{9999 * time.Millisecond, "9.9s"},
		{42 * time.Second, "42s"},
		{72 * time.Second, "1m 12s"},
		{time.Minute, "1m"},
		{64 * time.Minute, "1h 4m"},
		{12 * time.Hour, "12h"},
		{12*time.Hour + 59*time.Second, "12h"},
		{96 * time.Hour, "4d"},
		{102 * time.Hour, "4d 6h"},
		{-90 * time.Second, "-1m 30s"},
		{math.MinInt64, "-106751d 23h"},
		{math.MaxInt64, "106751d 23h"},
	}

	for _, tt := range tests {
		if got := durationValue(tt.in); got != tt.want {
			t.Errorf("durationValue(%d) = %q; want %q", int64(tt.in), got, tt.want)
		}
	}
}

func TestParseIndented(t *testing.T) {
	leaf := func(text string, children ...Node) Node { return Node{Text: text, Children: children} }

	tests := []struct {
		name string
		in   string
		want []Node
	}{
		{"empty", "", nil},
		{"only blank lines", "\n  \n\t\n", nil},
		{"one line", "a", []Node{leaf("a")}},
		{"siblings", "a\nb", []Node{leaf("a"), leaf("b")}},
		{"a child", "a\n  b", []Node{leaf("a", leaf("b"))}},
		{
			"back to a root", "a\n  b\n    c\n  d\ne",
			[]Node{leaf("a", leaf("b", leaf("c")), leaf("d")), leaf("e")},
		},
		{"a jump of several levels is one level", "a\n        b\n  c", []Node{leaf("a", leaf("b"), leaf("c"))}},
		{"blank lines are skipped", "a\n\n   \n  b", []Node{leaf("a", leaf("b"))}},
		{"windows line ends", "a\r\n  b\r\n", []Node{leaf("a", leaf("b"))}},
		{"tabs indent", "a\n\tb\n\t\tc", []Node{leaf("a", leaf("b", leaf("c")))}},
		{"a tab is four spaces", "a\n\tb\n    c", []Node{leaf("a", leaf("b"), leaf("c"))}},
		{"a tab goes to the next stop", "a\n  \tb\n    c", []Node{leaf("a", leaf("b"), leaf("c"))}},
		{"a first line that is indented is a root", "  a\nb\n  c", []Node{leaf("a"), leaf("b", leaf("c"))}},
		{"between two levels goes under the shallower", "a\n    b\n  c", []Node{leaf("a", leaf("b"), leaf("c"))}},
		{"inner spaces stay, trailing ones go", "a  b \t", []Node{leaf("a  b")}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseIndented(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parseIndented(%q) = %+v; want %+v", tt.in, got, tt.want)
			}
		})
	}

	// Deep nesting needs no stack of the caller's size.
	var deep strings.Builder
	for i := range 5000 {
		deep.WriteString(strings.Repeat(" ", i) + "x\n")
	}

	nodes, depth := parseIndented(deep.String()), 0
	for len(nodes) == 1 {
		nodes, depth = nodes[0].Children, depth+1
	}

	if depth != 5000 {
		t.Errorf("parseIndented of 5000 lines, each deeper, is %d levels deep; want 5000", depth)
	}
}

func TestContent(t *testing.T) {
	type point struct{ X, Y int }

	tests := []struct {
		name  string
		value any
		hint  string
		width int
		want  string
	}{
		{"a string", "a b", "", 0, "a b"},
		{"a string is cleaned", "a\tb\x1b[2K", "", 0, "a       b"},
		{"a number", 42, "", 0, "42"},
		{"a struct like fmt.Sprint", point{1, 2}, "", 0, "{1 2}"},
		{"a duration", 90 * time.Minute, "", 0, "1h 30m"},
		{"a Viewer gets the width", widthViewer{}, "", 17, "[17]"},
		{"a Viewer of unknown width", widthViewer{}, "", 0, "[0]"},
		{"a hint behind the text", "a", "h", 0, "a  h"},
		{"a hint behind the first line", "a\nb", "h", 0, "a  h\nb"},
		{"a hint behind a Viewer", fixedViewer("v\nw"), "h", 0, "v  h\nw"},
		{"text and hint wrap together", "one two", "three", 8, "one two\nthree"},
		{"no content of this package", Spinner{}, "", 0, "%!v(pterm.Spinner is not a Viewer)"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := content(Canvas{}, tt.value, tt.hint, tt.width); got != tt.want {
				t.Errorf("content(%#v, %q, %d) = %q; want %q", tt.value, tt.hint, tt.width, got, tt.want)
			}
		})
	}
}

func TestCheckStateString(t *testing.T) {
	tests := map[CheckState]string{
		CheckPending: "pending", CheckRunning: "running", CheckDone: "done",
		CheckFailed: "failed", CheckSkipped: "skipped", CheckState(42): "CheckState(42)",
	}

	for s, want := range tests {
		if got := s.String(); got != want {
			t.Errorf("CheckState(%d).String() = %q; want %q", int(s), got, want)
		}
	}
}

// hostile is caller text with the controls that a printer must not let
// through: a bell, a carriage return, an erase sequence, a title sequence
// and a C1 control.
const hostile = "a\a\rb\x1b[2J\x1b]0;title\a\u009b2Jc"

// noControls fails t when got, the output of a printer that was given
// [hostile] text, still holds a control character other than a line
// break, or an escape sequence.
func noControls(t *testing.T, name, got string) {
	t.Helper()

	for _, r := range got {
		if r == '\n' {
			continue
		}

		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			t.Errorf("%s: output holds the control %U: %q", name, r, got)

			return
		}
	}
}
