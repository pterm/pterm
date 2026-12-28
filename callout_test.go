package pterm

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"testing"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/vttest"
)

func TestCalloutSnapshots(t *testing.T) {
	snapshot(t, "tones", func(out *Output) {
		out.Println(NewCallout("Migrations run before the new version receives traffic.").WithTitle("Note"))
		out.Println()
		out.Println(NewCallout("This removes 3 caches and cannot be undone.").WithTitle("Heads up").WithTone(ToneWarning).
			WithHint("Run acme clean --dry-run to see what goes"))
		out.Println()
		out.Println(NewCallout("All 5 replicas are healthy. The previous version stays available for a rollback until tomorrow.").
			WithTitle("Done").WithTone(ToneSuccess))
		out.Println()
		out.Println(NewCallout("The rollout stopped after 2 of 5 replicas.").WithTitle("Deploy failed").WithTone(ToneDanger))
		out.Println()
		out.Println(NewCallout("A callout without a title.").WithTone(ToneAccent))
	})

	snapshot(t, "content", func(out *Output) {
		out.Println(NewCallout(
			"Two replicas did not become ready.",
			NewTable([][]string{{"Name", "Status"}, {"api-7d9f8", "ready"}, {"api-2xk4p", "crash loop"}}).WithHeader(true),
			Success.WithOutput(out).Sprint("The previous version still serves traffic"),
		).WithTitle("Rollout paused").WithTone(ToneWarning))
	})

	snapshot(t, "error", func(out *Output) {
		cause := &fs.PathError{Op: "open", Path: "/etc/acme/config.yaml", Err: fs.ErrPermission}
		err := fmt.Errorf("could not read config.yaml: %w", cause)

		out.Println(NewCalloutFromError(ErrorWithHint(err, "Run acme doctor to see where acme looks for it")))
		out.Println()
		out.Println(NewSection("Startup", NewCalloutFromError(err).WithTitle("Config").WithHint("Run the command again with sudo")))
	})
}

func TestCalloutLayout(t *testing.T) {
	tests := []struct {
		name    string
		callout Callout
		width   int
		want    string
	}{
		{"a body", NewCallout("text"), 80, "┃ text"},
		{"a title with the mark of the tone", NewCallout("text").WithTitle("Note"), 80, "┃ ● Note\n┃ text"},
		{"success", NewCallout().WithTitle("Done").WithTone(ToneSuccess), 80, "┃ ✓ Done"},
		{"warning", NewCallout().WithTitle("Heads up").WithTone(ToneWarning), 80, "┃ ▲ Heads up"},
		{"danger", NewCallout().WithTitle("Failed").WithTone(ToneDanger), 80, "┃ ✗ Failed"},
		{"another tone has no mark", NewCallout().WithTitle("Tip").WithTone(ToneAccent), 80, "┃ Tip"},
		{"a hint below the body", NewCallout("text").WithHint("do this"), 80, "┃ text\n┃ → do this"},
		{"a hint wraps under its text", NewCallout().WithHint("one two three"), 11, "┃ → one two\n┃   three"},
		{"operands on lines of their own", NewCallout("a", 42, NewChip("c")), 80, "┃ a\n┃ 42\n┃ [c]"},
		{"paragraph breaks are kept", NewCallout("a\n\nb"), 80, "┃ a\n┃\n┃ b"},
		{"the body wraps at the reading width", NewCallout(strings.Repeat("word ", 20)), 200,
			"┃ " + strings.TrimSpace(strings.Repeat("word ", 15)) + "\n┃ " + strings.TrimSpace(strings.Repeat("word ", 5))},
		{"the body wraps at a narrower width", NewCallout("one two three"), 9, "┃ one two\n┃ three"},
		{"a Viewer gets the room right of the bar", NewCallout(fillViewer{}), 8, "┃ ######"},
		{"a Viewer gets an unknown width", NewCallout(fillViewer{}), 0, "┃ unknown"},
		{"a Viewer gets no more than the reading width", NewCallout(fillViewer{}), 200, "┃ " + strings.Repeat("#", 78)},
		{"an unknown width wraps nothing", NewCallout(strings.Repeat("w ", 50)).WithHint(strings.Repeat("h ", 50)), 0,
			"┃ " + strings.TrimSpace(strings.Repeat("w ", 50)) + "\n┃ → " + strings.TrimSpace(strings.Repeat("h ", 50))},
		{"a long title wraps", NewCallout().WithTitle("one two three"), 11, "┃ ● one two\n┃ three"},
		{"width 1", NewCallout("x").WithTitle("t"), 1, "┃\n┃\n┃"},
		{"text is cleaned", NewCallout("a\tb").WithTitle("c\nd").WithHint("e\x1b[2K"), 80, "┃ ● c d\n┃ a       b\n┃ → e"},
		{"no line ends in the space behind the bar", NewCallout("ab"), 2, "┃\n┃"},
		{"line breaks at the end of the hint go", NewCallout("a").WithHint("h\n"), 80, "┃ a\n┃ → h"},
		{"a hint of control characters is none", NewCallout("a").WithHint("\a"), 80, "┃ a"},
		{"no line of an error ends in the space behind the bar", NewCalloutFromError(errors.New("ab")), 2, "┃\n┃\n┃\n┃\n┃\n┃\n┃\n┃"},
		{"a nil pointer error is an empty callout", NewCalloutFromError((*messageError)(nil)), 80, "┃"},
		{"the zero Callout", Callout{}, 80, "┃"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := pinned(io.Discard).WithWidth(tt.width).Canvas()

			if got := tt.callout.View(c); got != tt.want {
				t.Errorf("View at width %d = %q; want %q", tt.width, got, tt.want)
			}
		})
	}
}

func TestCalloutTones(t *testing.T) {
	c := pinned(io.Discard).WithColorLevel(color.Level16).Canvas()

	tests := []struct {
		name    string
		callout Callout
		want    string
	}{
		{"bar and mark in the tone, the title bold", NewCallout().WithTitle("t").WithTone(ToneWarning), "\x1b[33m┃\x1b[39m \x1b[0m\x1b[1m\x1b[33m▲\x1b[22;39m \x1b[1mt\x1b[22m\x1b[0m"},
		{"the title of a danger callout in the tone", NewCallout().WithTitle("t").WithTone(ToneDanger), "\x1b[91m┃\x1b[39m \x1b[0m\x1b[1m\x1b[91m✗\x1b[22;39m \x1b[1;91mt\x1b[22;39m\x1b[0m"},
		{"the arrow of the hint", NewCallout().WithHint("h"), "\x1b[96m┃\x1b[39m \x1b[0m\x1b[95m→\x1b[39m \x1b[0mh"},
	}

	for _, tt := range tests {
		if got := tt.callout.View(c); got != tt.want {
			t.Errorf("%s: View on 16 colors = %q; want %q", tt.name, got, tt.want)
		}
	}
}

// messageError is an error whose Error method dereferences its receiver.
type messageError struct{ message string }

func (e *messageError) Error() string { return e.message }

func TestCalloutCleansCallerText(t *testing.T) {
	tests := map[string]Callout{
		"title, body and hint": NewCallout(hostile, errors.New(hostile)).WithTitle(hostile).WithHint(hostile),
		"an error":             NewCalloutFromError(ErrorWithHint(fmt.Errorf("%s: %w", hostile, errors.New(hostile)), hostile)).WithTitle(hostile),
	}

	for name, co := range tests {
		noControls(t, name, co.View(Canvas{}))
		noControls(t, name+" at width 20", co.View(Canvas{}.WithWidth(20)))
	}
}

// An error reads the same in a callout and in the block that Error prints.
func TestCalloutFromErrorIsTheErrorBlock(t *testing.T) {
	cause := &fs.PathError{Op: "open", Path: "config.yaml", Err: fs.ErrNotExist}
	joined := errors.Join(errors.New("first"), fmt.Errorf("second: %w", io.ErrUnexpectedEOF))

	tests := []struct {
		name    string
		callout Callout
		print   func(out *Output)
	}{
		{
			"causes", NewCalloutFromError(fmt.Errorf("load: %w", cause)),
			func(o *Output) { Error.WithOutput(o).Println(fmt.Errorf("load: %w", cause)) },
		},
		{
			"the hint of the error", NewCalloutFromError(ErrorWithHint(cause, "Run acme init")),
			func(o *Output) { Error.WithOutput(o).Println(ErrorWithHint(cause, "Run acme init")) },
		},
		{
			"a hint and a title of the print site", NewCalloutFromError(ErrorWithHint(cause, "there")).WithHint("here").WithTitle("Config"),
			func(o *Output) {
				Error.WithOutput(o).WithHint("here").WithTitle("Config").Println(ErrorWithHint(cause, "there"))
			},
		},
		{
			"joined errors", NewCalloutFromError(joined),
			func(o *Output) { Error.WithOutput(o).Println(joined) },
		},
		{
			"a tone", NewCalloutFromError(cause).WithTone(ToneWarning),
			func(o *Output) { Error.WithOutput(o).WithTone(ToneWarning).Println(cause) },
		},
		{
			"a long message", NewCalloutFromError(errors.New(strings.Repeat("word ", 30))),
			func(o *Output) { Error.WithOutput(o).Println(errors.New(strings.Repeat("word ", 30))) },
		},
	}

	for _, tt := range tests {
		for _, v := range vttest.Variants() {
			var printed strings.Builder

			out := variantOutput(&printed, v)
			tt.print(out)

			if got := tt.callout.View(out.Canvas()) + "\n"; got != printed.String() {
				t.Errorf("%s, %s: View = %q; want what Error prints, %q", tt.name, v.Name, got, printed.String())
			}
		}
	}

	if got, want := NewCalloutFromError(nil), (Callout{}); got.View(Canvas{}) != want.View(Canvas{}) {
		t.Errorf("NewCalloutFromError(nil).View = %q; want the empty callout, %q", got.View(Canvas{}), want.View(Canvas{}))
	}
}

func FuzzCallout(f *testing.F) {
	f.Add("Heads up", "This removes 3 caches.", "Run it", 40)
	f.Add("日本語", "\x1b[31mred\x1b[0m\t", "x\ny", 3)
	f.Add("", "", "", 0)

	f.Fuzz(func(t *testing.T, title, body, hint string, width int) {
		width = min(max(width, 0), 120)
		c := Canvas{}.WithWidth(width)

		got := NewCallout(body, NewParagraph(body)).WithTitle(title).WithHint(hint).WithTone(ToneDanger).View(c) +
			"\n" + NewCalloutFromError(errors.New(body)).WithTitle(title).WithHint(hint).View(c)
		vttest.NoEscapes(t, got)

		noControls(t, "fuzz", got)
		fits(t, got, width)
	})
}
