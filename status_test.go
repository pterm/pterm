package pterm

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"testing"
	"time"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/layout"
	"github.com/pterm/pterm/internal/vttest"
)

func TestStatusSnapshots(t *testing.T) {
	snapshot(t, "lines", func(out *Output) {
		Info.WithOutput(out).WithHint("pid 4821").Println("Listening on :8080")
		Success.WithOutput(out).WithHint("1m 12s").Println("Deployed api to production")
		Warning.WithOutput(out).WithHint("api.acme.dev").Printf("Certificate expires in %d days", 6)
		Debug.WithOutput(out).WithHint("key=build/3f9a2c1 age=41s").Print("Cache hit")
		NewStatus(GlyphPending).WithOutput(out).Println("Deploy")
		NewStatus(GlyphSkipped).WithOutput(out).WithHint("skipped").Println("Smoke tests")
		NewStatus(GlyphError).WithOutput(out).WithHint("2 of 86 failed").Println("Integration tests")
		NewStatus(GlyphInfo).WithOutput(out).WithMark("★", "*").WithTone(ToneAccent).Println("Pinned to the dashboard")
		Status{}.WithOutput(out).Println("A status without a mark")
		Success.WithOutput(out).WithHint("12 files").
			Println("Copied the build output of every package to the release directory on the server")
	})

	snapshot(t, "callout", func(out *Output) {
		Warning.WithOutput(out).Println("Disk almost full\n/var is at 96%. Builds start to fail when it runs out of space, so clean up soon.")
		Info.WithOutput(out).WithTitle("Note").WithHint("docs").Println("Migrations run before the new version\nreceives traffic.")
		Debug.WithOutput(out).Println("Request\nGET /healthz")
	})

	snapshot(t, "error", func(out *Output) {
		cause := &fs.PathError{Op: "open", Path: "/etc/acme/config.yaml", Err: fs.ErrPermission}
		err := fmt.Errorf("could not read config.yaml: %w", cause)

		Error.WithOutput(out).Println(ErrorWithHint(err, "Run acme doctor to see where acme looks for it"))
		Fatal.WithOutput(out.WithExit(func(int) {})).WithHint("Stop the other process or pass --port").Println("Port 8080 is already in use")
		Error.WithOutput(out).WithTitle("Deploy failed").Println(
			"The rollout stopped after 2 of 5 replicas because the health check of the new version did not pass in time.")
	})
}

func TestStatusForms(t *testing.T) {
	joined := errors.Join(errors.New("first"), fmt.Errorf("second: %w", io.ErrUnexpectedEOF))

	tests := []struct {
		name  string
		print func(out *Output)
		want  string
	}{
		{"Print adds the newline", func(o *Output) { Info.WithOutput(o).Print("a") }, "● a\n"},
		{"Printf adds the newline", func(o *Output) { Info.WithOutput(o).Printf("%d", 1) }, "● 1\n"},
		{"Printf keeps one newline", func(o *Output) { Info.WithOutput(o).Printf("%d\n", 1) }, "● 1\n"},
		{"Println spaces operands", func(o *Output) { Info.WithOutput(o).Println("a", 1, true) }, "● a 1 true\n"},
		{"a Viewer operand is rendered", func(o *Output) { Info.WithOutput(o).Println("got", fixedViewer("<v>")) }, "● got <v>\n"},
		{"Debug is off by default", func(o *Output) { Debug.WithOutput(o.WithDebug(false)).Println("a") }, ""},
		{"empty text", func(o *Output) { Success.WithOutput(o).Println() }, "✓\n"},
		{"the hint is one line", func(o *Output) { Info.WithOutput(o).WithHint("a\nb").Println("x") }, "● x  a b\n"},
		{"control characters go", func(o *Output) { Info.WithOutput(o).Println("a\tb\x1b[2Kc\rd\x07") }, "● a       bcd\n"},
		{
			"text wraps under the text", func(o *Output) { Info.WithOutput(o.WithWidth(12)).Println("one two three four") },
			"● one two\n  three four\n",
		},
		{
			"an unknown width wraps nothing", func(o *Output) { Info.WithOutput(o.WithWidth(0)).Println(strings.Repeat("word ", 30)) },
			"● " + strings.Repeat("word ", 30) + "\n",
		},
		{
			"a block of unknown width wraps nothing", func(o *Output) {
				Warning.WithOutput(o.WithWidth(0)).Println("Disk almost full\n" + strings.Repeat("word ", 30))
			},
			"┃ ▲ Disk almost full\n┃ " + strings.TrimSpace(strings.Repeat("word ", 30)) + "\n",
		},
		{
			"a block wraps at the reading width", func(o *Output) {
				Warning.WithOutput(o.WithWidth(200)).Println("Title\n" + strings.Repeat("word ", 20))
			},
			"┃ ▲ Title\n┃ " + strings.TrimSpace(strings.Repeat("word ", 15)) + "\n┃ " + strings.TrimSpace(strings.Repeat("word ", 5)) + "\n",
		},
		{
			"several lines without a mark", func(o *Output) { Status{}.WithOutput(o).Println("one\ntwo") },
			"one\ntwo\n",
		},
		{
			"a custom tone", func(o *Output) {
				Success.WithOutput(o.WithColorLevel(color.Level16)).WithTone(ToneAccent).Println("x")
			},
			"\x1b[1;36m✓\x1b[22;39m x\n",
		},
		{
			"an error lists what it wraps", func(o *Output) {
				Error.WithOutput(o).Println(fmt.Errorf("load: %w", fmt.Errorf("parse line 3: %w", io.ErrUnexpectedEOF)))
			},
			"┃ ✗ Error\n┃ load\n┃ caused by: parse line 3\n┃ caused by: unexpected EOF\n",
		},
		{
			"an error among other operands", func(o *Output) {
				Error.WithOutput(o).Println("Deploy failed:", fmt.Errorf("push image: %w", io.ErrClosedPipe))
			},
			"┃ ✗ Error\n┃ Deploy failed: push image\n┃ caused by: io: read/write on closed pipe\n",
		},
		{
			"an error under Printf", func(o *Output) {
				Error.WithOutput(o).Printf("step %d: %v", 2, fmt.Errorf("push image: %w", io.ErrClosedPipe))
			},
			"┃ ✗ Error\n┃ step 2: push image\n┃ caused by: io: read/write on closed pipe\n",
		},
		{
			"joined errors", func(o *Output) { Error.WithOutput(o).Println(joined) },
			"┃ ✗ Error\n┃ first\n┃ second: unexpected EOF\n┃ caused by: first\n┃ caused by: second\n┃ caused by: unexpected EOF\n",
		},
		{
			"the hint of the print site wins", func(o *Output) {
				Error.WithOutput(o).WithHint("here").Println(ErrorWithHint(errors.New("x"), "there"))
			},
			"┃ ✗ Error\n┃ x\n┃ → here\n",
		},
		{
			"a hint deep in the chain", func(o *Output) {
				Error.WithOutput(o).Println(fmt.Errorf("outer: %w", ErrorWithHint(errors.New("inner"), "try again")))
			},
			"┃ ✗ Error\n┃ outer\n┃ → try again\n┃ caused by: inner\n",
		},
		{
			"an error block without text", func(o *Output) { Error.WithOutput(o).Print() },
			"┃ ✗ Error\n",
		},
		{
			"a nil error operand", func(o *Output) { Error.WithOutput(o).Println(error(nil)) },
			"┃ ✗ Error\n┃ <nil>\n",
		},
		{
			"an error block of unknown width", func(o *Output) {
				Error.WithOutput(o.WithWidth(0)).WithHint(strings.Repeat("h ", 60)).Println(strings.Repeat("m ", 60))
			},
			"┃ ✗ Error\n┃ " + strings.TrimSpace(strings.Repeat("m ", 60)) + "\n┃ → " + strings.TrimSpace(strings.Repeat("h ", 60)) + "\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer

			tt.print(pinned(&buf))

			if got := buf.String(); got != tt.want {
				t.Errorf("printed %q; want %q", got, tt.want)
			}
		})
	}
}

func TestStatusSprint(t *testing.T) {
	out := pinned(io.Discard).WithWidth(14)

	tests := []struct {
		name, got, want string
	}{
		{"one line", Success.WithOutput(out).Sprint("ok ", 1), "✓ ok 1"},
		{"Sprintf", Success.WithOutput(out).Sprintf("%d of %d", 1, 2), "✓ 1 of 2"},
		{"wrapped lines stand under the text", Info.WithOutput(out).Sprint("one two three four"), "● one two\n  three four"},
		{"a block", Error.WithOutput(out).Sprint("bad"), "┃ ✗ Error\n┃ bad"},
		{"debug formats also when it would not print", Debug.WithOutput(out.WithDebug(false)).Sprint("d"), "○ d"},
	}

	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%s: Sprint = %q; want %q", tt.name, tt.got, tt.want)
		}
	}
}

// A status hands its mark to the screen apart from the text, which is what
// lets a rail take the mark. A block has no mark of that kind.
func TestStatusComposesMarkAndText(t *testing.T) {
	c := pinned(io.Discard).Canvas()

	line := Success.WithHint("4.1s").compose(c, "Installed", nil)
	if line.Mark != "✓ " || line.Text != "Installed  4.1s" {
		t.Errorf("compose of a line = mark %q, text %q; want %q, %q", line.Mark, line.Text, "✓ ", "Installed  4.1s")
	}

	for name, block := range map[string]Status{"error block": Error, "callout": Warning} {
		if got := block.compose(c, "one\ntwo", nil); got.Mark != "" {
			t.Errorf("compose of a %s has the mark %q; want none, a block stands behind the rail", name, got.Mark)
		}
	}
}

func TestChainOf(t *testing.T) {
	leaf := errors.New("leaf")
	hint := ErrorWithHint(leaf, "hint")

	tests := []struct {
		name string
		err  error
		want []string
	}{
		{"no chain", leaf, nil},
		{"a wrapper without text is no cause", hint, nil},
		{"one cause", fmt.Errorf("a: %w", leaf), []string{"leaf"}},
		{"through a hint", fmt.Errorf("a: %w", hint), []string{"leaf"}},
		{"two causes", fmt.Errorf("a: %w", fmt.Errorf("b: %w", leaf)), []string{"b", "leaf"}},
		{"text that does not end in the cause", fmt.Errorf("a (%w) b", leaf), []string{"leaf"}},
		{"a path error", &fs.PathError{Op: "open", Path: "x", Err: fs.ErrNotExist}, []string{"file does not exist"}},
	}

	for _, tt := range tests {
		var got []string
		for _, c := range chainOf(tt.err) {
			got = append(got, c.head)
		}

		if strings.Join(got, "|") != strings.Join(tt.want, "|") {
			t.Errorf("%s: chainOf heads = %q; want %q", tt.name, got, tt.want)
		}
	}

	// An error that wraps itself does not print forever.
	if got := len(chainOf(loop{})); got != maxCauses {
		t.Errorf("chainOf(error that wraps itself) has %d causes; want the limit of %d", got, maxCauses)
	}
}

// loop is an error that wraps an error like itself, forever.
type loop struct{ n int }

func (l loop) Error() string { return fmt.Sprint("loop ", l.n) }

func (l loop) Unwrap() error { return loop{l.n + 1} }

// self is an error that wraps itself.
type self struct{}

func (self) Error() string { return "self" }

func (e self) Unwrap() error { return e }

// pair is one of two errors that wrap each other.
type pair struct{ other *pair }

func (p *pair) Error() string { return "pair" }

func (p *pair) Unwrap() error { return p.other }

func TestErrorChainThatWrapsItself(t *testing.T) {
	a := &pair{}
	a.other = &pair{other: a}

	for _, err := range []error{self{}, a, fmt.Errorf("outer: %w", self{})} {
		done := make(chan string, 1)

		go func() {
			out := pinned(io.Discard)
			done <- Error.WithOutput(out).Sprint(err) + NewCalloutFromError(err).View(Canvas{}) + inspection{v: err}.View(Canvas{})
		}()

		// The deadline turns a hang into a failure instead of a test that
		// runs until the binary times out.
		select {
		case got := <-done:
			if !strings.Contains(got, "self") && !strings.Contains(got, "pair") {
				t.Errorf("%q: the error block lost the message: %q", err, got)
			}

		case <-time.After(10 * time.Second):
			t.Fatalf("%q: printing an error that wraps itself did not return", err)
		}

		if got := hintOf(err); got != "" {
			t.Errorf("hintOf(%q) = %q; want nothing", err, got)
		}
	}
}

// deref is an error whose methods dereference their receiver.
type deref struct{ inner error }

func (d *deref) Error() string { return "deref: " + d.inner.Error() }

func (d *deref) Unwrap() error { return d.inner }

func (d *deref) Hint() string { return d.inner.Error() }

func TestErrorBlockOfANilPointer(t *testing.T) {
	var err *deref

	if got, want := Error.WithOutput(pinned(io.Discard)).Sprint("failed", err), "┃ ✗ Error\n┃ failed<nil>"; got != want {
		t.Errorf("Sprint(text, nil *deref) = %q; want %q", got, want)
	}
}

func FuzzStatus(f *testing.F) {
	f.Add("Listening on :8080", "pid 4821", 40)
	f.Add("one\ntwo\nthree", "", 12)
	f.Add("tab\tand \x1b[31mred\x1b[0m and \x1b[2K", "h\x00int", 9)
	f.Add("日本語のテキストが長い", "ヒント", 7)
	f.Add("", "", 0)

	f.Fuzz(func(t *testing.T, text, hint string, width int) {
		width = min(max(width, 0), 200)

		var buf bytes.Buffer

		out := pinned(&buf).WithWidth(width)

		for _, s := range []Status{Info, Warning, Error, Debug, {}, NewStatus(GlyphSkipped)} {
			s.WithOutput(out).WithHint(hint).Println(text)
		}

		got := buf.String()
		vttest.NoEscapes(t, got)

		if width < 8 {
			return
		}

		// A single cluster wider than the room is the one thing that may
		// stick out, so a line may pass the width by one wide cell.
		for line := range strings.SplitSeq(got, "\n") {
			if w := (layout.Ruler{}).Width(line); w > width+1 {
				t.Errorf("a line of %d cells at width %d: %q", w, width, line)
			}
		}
	})
}
