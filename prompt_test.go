package pterm

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/pterm/pterm/internal/input"
	"github.com/pterm/pterm/internal/screen"
	"github.com/pterm/pterm/internal/vttest"
)

// escKey is the Escape key as a script writes it when more keys may follow.
const escKey vttest.Keys = "\x1b[27u"

// promptOutput returns an interactive output on a virtual terminal of the
// given size that reads its keys from the terminal.
func promptOutput(t *testing.T, cols, rows int) (*Output, *vttest.Terminal) {
	t.Helper()

	out, vt := liveOutput(t, cols, rows)

	return out.WithStdin(vt), vt
}

// scripted runs show on a prompt output of 40 columns with the keys
// queued and the input closed behind them, and returns the screen.
func scripted(t *testing.T, keys []vttest.Keys, show func(out *Output)) string {
	t.Helper()

	out, vt := promptOutput(t, 40, 10)

	vt.Queue(keys...)
	vt.CloseInput()

	show(out)

	return strings.TrimRight(vt.Screen(), "\n")
}

// frame waits until the prompt has handled what it was sent and the screen
// has drawn it, and returns the screen.
func frame(vt *vttest.Terminal) string {
	synctest.Wait()
	synctest.Sleep(screen.DefaultFrameInterval)

	return strings.TrimRight(vt.Screen(), "\n")
}

// errText returns the text of err, or "<nil>".
func errText(err error) string {
	if err == nil {
		return "<nil>"
	}

	return err.Error()
}

func TestActionString(t *testing.T) {
	tests := []struct {
		a    Action
		want string
	}{
		{ActionSubmit, "submit"},
		{ActionCancel, "cancel"},
		{ActionPageDown, "page_down"},
		{ActionSelectNone, "select_none"},
		{ActionNewline, "newline"},
		{0, "Action(0)"},
		{42, "Action(42)"},
	}

	for _, tt := range tests {
		if got := tt.a.String(); got != tt.want {
			t.Errorf("Action(%d).String() = %q; want %q", int(tt.a), got, tt.want)
		}
	}
}

func TestKeyMap(t *testing.T) {
	vim := NewKeyMap().WithBinding(ActionUp, "up", "k").WithBinding(ActionDown)

	tests := []struct {
		name   string
		keys   KeyMap
		action Action
		key    input.Key
		want   bool
	}{
		{"default submit", KeyMap{}, ActionSubmit, input.Key{Name: "enter"}, true},
		{"default submit with ctrl+d", KeyMap{}, ActionSubmit, input.Key{Name: "ctrl+d"}, true},
		{"default cancel", KeyMap{}, ActionCancel, input.Key{Name: "esc"}, true},
		{"bound character", vim, ActionUp, input.Key{Name: "k", Text: "k"}, true},
		{"bound key kept", vim, ActionUp, input.Key{Name: "up"}, true},
		{"action without keys", vim, ActionDown, input.Key{Name: "down"}, false},
		{"other actions keep their defaults", vim, ActionSubmit, input.Key{Name: "enter"}, true},
		{"a paste triggers nothing", vim, ActionUp, input.Key{Text: "k", Paste: true}, false},
		{"ctrl+m is enter", NewKeyMap().WithBinding(ActionSubmit, "ctrl+m"), ActionSubmit, input.Key{Name: "enter"}, true},
		{"ctrl+j is enter", KeyMap{}, ActionSubmit, input.Key{Name: "ctrl+j"}, true},
		{"ctrl+i is tab", NewKeyMap().WithBinding(ActionToggle, "tab"), ActionToggle, input.Key{Name: "ctrl+i"}, true},
		{"alt+ctrl+m is alt+enter", NewKeyMap().WithBinding(ActionNewline, "alt+ctrl+m"), ActionNewline, input.Key{Name: "alt+enter"}, true},
		{"case matters", NewKeyMap().WithBinding(ActionUp, "K"), ActionUp, input.Key{Name: "k", Text: "k"}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.keys.is(tt.action, tt.key); got != tt.want {
				t.Errorf("is(%v, %+v) = %t; want %t", tt.action, tt.key, got, tt.want)
			}
		})
	}
}

func TestKeyMapWithBindingCopies(t *testing.T) {
	keys := []string{"k"}
	base := NewKeyMap().WithBinding(ActionUp, keys...)
	keys[0] = "x"

	derived := base.WithBinding(ActionDown, "j")

	if got := base.keys(ActionUp); len(got) != 1 || got[0] != "k" {
		t.Errorf("keys of up after the caller changed its slice = %q; want [k]", got)
	}

	if got := base.keys(ActionDown); len(got) != 1 || got[0] != "down" {
		t.Errorf("WithBinding changed the receiver: down = %q; want [down]", got)
	}

	if got := derived.keys(ActionDown); len(got) != 1 || got[0] != "j" {
		t.Errorf("derived down = %q; want [j]", got)
	}

	for _, a := range []Action{0, -1, actionCount} {
		if got := base.WithBinding(a, "x"); len(got.bindings) != len(base.bindings) {
			t.Errorf("WithBinding(%v) added a binding", a)
		}
	}
}

func TestKeyMapCheck(t *testing.T) {
	tests := []struct {
		name string
		keys KeyMap
		want string
	}{
		{"zero", KeyMap{}, "<nil>"},
		{"valid", NewKeyMap().WithBinding(ActionUp, "k", "ctrl+p", "alt+up", "f5"), "<nil>"},
		{"ctrl+[ is esc", NewKeyMap().WithBinding(ActionCancel, "ctrl+["), "<nil>"},
		{"unknown name", NewKeyMap().WithBinding(ActionCancel, "escape"), `pterm: unknown key "escape" in key map`},
		{"upper case name", NewKeyMap().WithBinding(ActionSubmit, "Enter"), `pterm: unknown key "Enter" in key map`},
		{"ctrl+c", NewKeyMap().WithBinding(ActionSubmit, "enter", "ctrl+c"), `pterm: key "ctrl+c" in key map cannot be bound, it always interrupts`},
	}

	for _, tt := range tests {
		if got := errText(tt.keys.check()); got != tt.want {
			t.Errorf("%s: check() = %s; want %s", tt.name, got, tt.want)
		}
	}
}

func TestPromptUnknownKey(t *testing.T) {
	bad := NewKeyMap().WithBinding(ActionCancel, "escape")

	for _, out := range []*Output{pinned(&strings.Builder{}), pinned(&strings.Builder{}).WithKeyMap(bad)} {
		show := map[string]func() error{
			"Confirm": func() error {
				_, err := NewConfirm("Q").WithDefault(true).WithKeyMap(bad).WithOutput(out).Show()
				return err
			},
			"Continue": func() error { return NewContinue().WithKeyMap(bad).WithOutput(out).Show() },
			"Input": func() error {
				_, err := NewInput("Q").WithDefault("a").WithKeyMap(bad).WithOutput(out).Show()
				return err
			},
			"NumberInput": func() error {
				_, err := NewNumberInput[int]("Q").WithDefault(1).WithKeyMap(bad).WithOutput(out).Show()
				return err
			},
		}

		for name, f := range show {
			if err := f(); errText(err) != `pterm: unknown key "escape" in key map` {
				t.Errorf("%s with an unknown key: Show error = %v; want the unknown key", name, err)
			}
		}
	}
}

func TestPromptNotInteractive(t *testing.T) {
	var buf strings.Builder

	out := pinned(&buf)

	_, err := NewInput("Project name").WithOutput(out).Show()
	if !errors.Is(err, ErrNotInteractive) {
		t.Fatalf("Show on a static output = %v; want ErrNotInteractive", err)
	}

	if want := `pterm: not interactive: "Project name" has no default answer, set one with WithDefault`; err.Error() != want {
		t.Errorf("error = %q; want %q", err, want)
	}

	if buf.Len() != 0 {
		t.Errorf("Show without a default printed %q; want nothing", buf.String())
	}
}

func TestPromptNilContext(t *testing.T) {
	var buf strings.Builder

	//nolint:staticcheck // a nil context is what this test passes on purpose
	if _, err := NewConfirm("Q").WithDefault(true).WithOutput(pinned(&buf)).ShowContext(nil); err != nil {
		t.Errorf("ShowContext(nil) = %v; want nil", err)
	}
}

func TestPromptZeroValues(t *testing.T) {
	var buf strings.Builder

	out := pinned(&buf)

	if _, err := (Confirm{}).WithOutput(out).Show(); !errors.Is(err, ErrNotInteractive) {
		t.Errorf("zero Confirm: %v; want ErrNotInteractive", err)
	}

	if err := (Continue{}).WithOutput(out).Show(); err != nil {
		t.Errorf("zero Continue: %v; want nil", err)
	}

	if _, err := (Input{}).WithOutput(out).Show(); !errors.Is(err, ErrNotInteractive) {
		t.Errorf("zero Input: %v; want ErrNotInteractive", err)
	}

	if _, err := (NumberInput[int]{}).WithOutput(out).Show(); !errors.Is(err, ErrNotInteractive) {
		t.Errorf("zero NumberInput: %v; want ErrNotInteractive", err)
	}

	synctest.Test(t, func(t *testing.T) {
		got := scripted(t, []vttest.Keys{"y"}, func(out *Output) {
			if ok, err := (Confirm{}).WithOutput(out).Show(); !ok || err != nil {
				t.Errorf("zero Confirm after y = %t, %v; want true, nil", ok, err)
			}
		})

		if got != "✓ yes" {
			t.Errorf("zero Confirm left %q; want %q", got, "✓ yes")
		}
	})
}

func TestPromptContext(t *testing.T) {
	cause := errors.New("shutting down")

	tests := []struct {
		name       string
		ctx        func() (context.Context, context.CancelFunc)
		wantErr    error
		wantScreen string
	}{
		{
			"deadline",
			func() (context.Context, context.CancelFunc) {
				return context.WithTimeout(context.Background(), 30*time.Second)
			},
			context.DeadlineExceeded, "▲ Restart now?  timed out",
		},
		{
			"canceled with a cause",
			func() (context.Context, context.CancelFunc) {
				ctx, cancel := context.WithCancelCause(context.Background())

				go func() {
					synctest.Sleep(time.Second)
					cancel(cause)
				}()

				return ctx, func() { cancel(nil) }
			},
			cause, "▲ Restart now?  canceled",
		},
		{
			"done before",
			func() (context.Context, context.CancelFunc) {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()

				return ctx, cancel
			},
			context.Canceled, "▲ Restart now?  canceled",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := promptOutput(t, 40, 5)

				ctx, cancel := tt.ctx()
				defer cancel()

				ok, err := NewConfirm("Restart now?").WithDefault(true).WithOutput(out).ShowContext(ctx)
				if !ok || !errors.Is(err, tt.wantErr) {
					t.Errorf("ShowContext = %t, %v; want true (the default), %v", ok, err, tt.wantErr)
				}

				if got := strings.TrimRight(vt.Screen(), "\n"); got != tt.wantScreen {
					t.Errorf("screen:\n%s\nwant:\n%s", got, tt.wantScreen)
				}
			})
		})
	}
}

func TestPromptQuiet(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		got := scripted(t, []vttest.Keys{"y", escKey}, func(out *Output) {
			out = out.WithQuiet(true)

			if ok, err := NewConfirm("Q").WithOutput(out).Show(); !ok || err != nil {
				t.Errorf("quiet Confirm = %t, %v; want true, nil", ok, err)
			}

			if _, err := NewInput("Q").WithOutput(out).Show(); !errors.Is(err, ErrCanceled) {
				t.Errorf("quiet Input = %v; want ErrCanceled", err)
			}
		})

		if got != "" {
			t.Errorf("a quiet output kept %q; want nothing", got)
		}
	})

	var buf strings.Builder

	if got, err := NewInput("Q").WithDefault("a").WithOutput(pinned(&buf).WithQuiet(true)).Show(); got != "a" || err != nil || buf.Len() != 0 {
		t.Errorf("quiet static Input = %q, %v, printed %q; want a, nil and nothing", got, err, buf.String())
	}
}

func TestPromptWhileSpinnerRuns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := promptOutput(t, 40, 6)

		spin := NewSpinner("Syncing").WithOutput(out).Start()

		answer := make(chan bool)

		go func() {
			ok, _ := NewConfirm("Overwrite?").WithOutput(out).Show()
			answer <- ok
		}()

		got := frame(vt)
		if !strings.Contains(got, "Syncing") || !strings.HasSuffix(got, "? Overwrite?  y/n") {
			t.Errorf("spinner and prompt:\n%s\nwant the spinner above the open prompt", got)
		}

		vt.Send("y")

		if ok := <-answer; !ok {
			t.Errorf("answer = false; want true")
		}

		spin.Success("Synced")

		if got, want := frame(vt), "✓ Overwrite?  yes\n✓ Synced"; got != want {
			t.Errorf("screen:\n%s\nwant:\n%s", got, want)
		}
	})
}

func TestPromptKeysGoToTheNextPrompt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		got := scripted(t, []vttest.Keys{"y", "a", "c", "m", "e", vttest.Enter, "4", vttest.Enter}, func(out *Output) {
			ok, err1 := NewConfirm("Create it?").WithOutput(out).Show()
			name, err2 := NewInput("Project name").WithOutput(out).Show()
			n, err3 := NewNumberInput[int]("Replicas").WithOutput(out).Show()

			if !ok || name != "acme" || n != 4 || errors.Join(err1, err2, err3) != nil {
				t.Errorf("answers = %t, %q, %d, %v; want true, acme, 4", ok, name, n, errors.Join(err1, err2, err3))
			}
		})

		want := "✓ Create it?  yes\n✓ Project name  acme\n✓ Replicas  4"
		if got != want {
			t.Errorf("screen:\n%s\nwant:\n%s", got, want)
		}
	})
}

func TestPromptLeavesNoGoroutine(t *testing.T) {
	// synctest.Test fails for a goroutine of the bubble that outlives it.
	for _, keys := range [][]vttest.Keys{{"y"}, {escKey}, {vttest.CtrlC}, nil} {
		synctest.Test(t, func(t *testing.T) {
			scripted(t, keys, func(out *Output) {
				_, _ = NewConfirm("Q").WithOutput(out).Show() // every ending is fine here
			})
		})
	}
}

// promptHostile is caller text that would act on a terminal: a bell, a
// carriage return, a title change, a clear of the screen and a C1 control.
const promptHostile = "a\a\rb\x1b]0;pwn\x07\x1b[2J\u009bc"

// checkClean reports every part of promptHostile that reached the output.
func checkClean(t *testing.T, what, out string) {
	t.Helper()

	for _, bad := range []string{"\a", "\rb", "\x1b]0;pwn", "\x1b[2J", "\u009b"} {
		if strings.Contains(out, bad) {
			t.Errorf("%s: output holds %q: %q", what, bad, out)
		}
	}
}

func TestPromptCursorStaysInTheLine(t *testing.T) {
	var buf strings.Builder

	out := pinned(&buf)
	s := session{t: out.target(streamOut)}
	c := s.t.canvas()

	cfg := NewConfirm("Q").WithAnswers("yes-a-very-long-answer", "no").WithEnterRequired(true)
	m := &confirmModel{cfg: cfg, s: s, c: c, question: "Q", chosen: 1}

	view := m.View(screen.Size{Cols: 20})
	room := 20 - c.Cells(view.Mark)

	if view.Cursor == nil || view.Cursor.Col >= room {
		t.Errorf("cursor %v behind a long answer; want it inside the %d cells behind the mark", view.Cursor, room)
	}
}
