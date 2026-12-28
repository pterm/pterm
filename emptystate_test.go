package pterm

import (
	"io"
	"strings"
	"testing"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/vttest"
)

func TestEmptyStateSnapshots(t *testing.T) {
	snapshotView(t, "deployments", NewEmptyState("No deployments yet").
		WithHint("Create the first one with \x1b[38;2;232;121;249macme deploy <service>\x1b[39m"))
}

func TestEmptyStateLayout(t *testing.T) {
	tests := []struct {
		name  string
		empty EmptyState
		width int
		want  string
	}{
		{"text", NewEmptyState("No deployments yet"), 80, "○ No deployments yet"},
		{"a hint under the text", NewEmptyState("None").WithHint("Create one"), 80, "○ None\n  Create one"},
		{"the text wraps under itself", NewEmptyState("one two three"), 9, "○ one two\n  three"},
		{"the hint wraps", NewEmptyState("x").WithHint("one two three"), 9, "○ x\n  one two\n  three"},
		{"lines of the text", NewEmptyState("a\n\nb"), 80, "○ a\n\n  b"},
		{"an unknown width wraps nothing", NewEmptyState("x").WithHint("one two three"), 0, "○ x\n  one two three"},
		{"width 1", NewEmptyState("x").WithHint("y"), 1, "○"},
		{"line breaks at the end go", NewEmptyState("a\n").WithHint("b\n"), 80, "○ a\n  b"},
		{"a hint of control characters is none", NewEmptyState("a").WithHint("\a"), 80, "○ a"},
		{
			"the hint wraps at the reading width", NewEmptyState("x").WithHint(strings.Repeat("word ", 20)), 120,
			"○ x\n  " + strings.TrimSpace(strings.Repeat("word ", 15)) + "\n  " + strings.TrimSpace(strings.Repeat("word ", 5)),
		},
		{"a hint alone", NewEmptyState("").WithHint("y"), 80, "○\n  y"},
		{"the zero EmptyState", EmptyState{}, 80, "○"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := pinned(io.Discard).WithWidth(tt.width).Canvas()

			if got := tt.empty.View(c); got != tt.want {
				t.Errorf("View at width %d = %q; want %q", tt.width, got, tt.want)
			}
		})
	}
}

func TestEmptyStateCleansCallerText(t *testing.T) {
	got := NewEmptyState(hostile).WithHint(hostile)

	noControls(t, "text and hint", got.View(Canvas{}))
	noControls(t, "text and hint at width 20", got.View(Canvas{}.WithWidth(20)))
}

func TestEmptyStateTones(t *testing.T) {
	c := pinned(io.Discard).WithColorLevel(color.Level256).Canvas()

	got := NewEmptyState("None").WithHint("h").View(c)
	want := "\x1b[1;38;5;246m○\x1b[22;39m \x1b[38;5;249mNone\x1b[39m\x1b[0m\n  \x1b[38;5;246mh\x1b[39m\x1b[0m"

	if got != want {
		t.Errorf("View on 256 colors = %q; want %q", got, want)
	}
}

func FuzzEmptyState(f *testing.F) {
	f.Add("No deployments yet", "Create one", 40)
	f.Add("日本語", "\x1b[31mred\x1b[0m\t", 3)
	f.Add("", "", 0)

	f.Fuzz(func(t *testing.T, text, hint string, width int) {
		width = min(max(width, 0), 120)

		got := NewEmptyState(text).WithHint(hint).View(Canvas{}.WithWidth(width))
		vttest.NoEscapes(t, got)

		noControls(t, "fuzz", got)
		fits(t, got, width)
	})
}
