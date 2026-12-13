package pterm

import (
	"io"
	"strings"
	"testing"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/vttest"
)

func TestHeaderSnapshots(t *testing.T) {
	snapshotView(t, "deploy", NewHeader("deploy").WithBadge("acme").WithDescription("Roll out a service to a cluster"))
	snapshotView(t, "long", NewHeader("migrate").WithBadge("acme").WithTone(ToneAccent).
		WithDescription("Apply the pending database migrations of every service in the cluster, in the order of their dependencies"))
}

func TestHeaderLayout(t *testing.T) {
	rule := func(n int) string { return strings.Repeat("─", n) }

	tests := []struct {
		name   string
		header Header
		width  int
		want   string
	}{
		{"title", NewHeader("deploy"), 10, "deploy\n" + rule(10)},
		{"badge and title", NewHeader("deploy").WithBadge("acme"), 14, "ACME  deploy\n" + rule(14)},
		{"badge alone", NewHeader("").WithBadge("acme"), 6, "ACME\n" + rule(6)},
		{
			"a description that fits", NewHeader("deploy").WithBadge("acme").WithDescription("Roll out"), 40,
			"ACME  deploy  Roll out\n" + rule(40),
		},
		{
			"a description that does not fit moves below", NewHeader("deploy").WithDescription("Roll out a service"), 20,
			"deploy\nRoll out a service\n" + rule(20),
		},
		{
			"and wraps", NewHeader("deploy").WithDescription("Roll out a service"), 10,
			"deploy\nRoll out a\nservice\n" + rule(10),
		},
		{"a description that fits exactly", NewHeader("deploy").WithDescription("Roll out"), 16, "deploy  Roll out\n" + rule(16)},
		{
			"a moved description wraps at the reading width", NewHeader("deploy").WithDescription(strings.Repeat("word ", 20)), 100,
			"deploy\n" + strings.TrimSpace(strings.Repeat("word ", 16)) + "\n" + strings.TrimSpace(strings.Repeat("word ", 4)) + "\n" + rule(100),
		},
		{
			"a description alone wraps at the reading width", NewHeader("").WithDescription(strings.Repeat("word ", 20)), 120,
			strings.TrimSpace(strings.Repeat("word ", 16)) + "\n" + strings.TrimSpace(strings.Repeat("word ", 4)) + "\n" + rule(120),
		},
		{"a description without a title", NewHeader("").WithDescription("Roll out"), 10, "Roll out\n" + rule(10)},
		{
			"an unknown width moves and wraps nothing", NewHeader("deploy").WithDescription(strings.Repeat("word ", 30)), 0,
			"deploy  " + strings.TrimSpace(strings.Repeat("word ", 30)) + "\n" + rule(80),
		},
		{"a long title wraps", NewHeader("one two three"), 8, "one two\nthree\n" + rule(8)},
		{"text is on one line", NewHeader("a\nb").WithDescription("c\td"), 80, "a b  c       d\n" + rule(80)},
		{"the zero Header", Header{}, 5, rule(5)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := pinned(io.Discard).WithWidth(tt.width).Canvas()

			if got := tt.header.View(c); got != tt.want {
				t.Errorf("View at width %d = %q; want %q", tt.width, got, tt.want)
			}
		})
	}
}

func TestHeaderTones(t *testing.T) {
	c := pinned(io.Discard).WithColorLevel(color.Level16).WithWidth(30).Canvas()

	got := NewHeader("deploy").WithBadge("acme").WithDescription("ship").WithTone(ToneSuccess).View(c)
	want := "\x1b[1;7;32m ACME \x1b[22;27;39m  \x1b[1;32mdeploy\x1b[22;39m  ship\n\x1b[2m" + strings.Repeat("─", 30) + "\x1b[22m"

	if got != want {
		t.Errorf("View on 16 colors = %q; want %q", got, want)
	}
}

func FuzzHeader(f *testing.F) {
	f.Add("deploy", "acme", "Roll out a service", 40)
	f.Add("日本語", "\x1b[31mred\x1b[0m\t", "x\ny", 3)
	f.Add("", "", "", 0)

	f.Fuzz(func(t *testing.T, title, badge, description string, width int) {
		width = min(max(width, 0), 120)

		got := NewHeader(title).WithBadge(badge).WithDescription(description).View(Canvas{}.WithWidth(width))
		vttest.NoEscapes(t, got)

		noControls(t, "fuzz", got)
		fits(t, got, width)
	})
}
