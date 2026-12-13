package ptermtest

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"atomicgo.dev/color"
	"github.com/pterm/pterm"
	"github.com/pterm/pterm/internal/vttest"
)

// recorder is a testing.TB that keeps the failures of the code under test
// and runs its cleanups on demand.
type recorder struct {
	testing.TB

	failures []string
	cleanups []func()
}

func (r *recorder) Helper() {}

func (r *recorder) Errorf(format string, args ...any) {
	r.failures = append(r.failures, fmt.Sprintf(format, args...))
}

func (r *recorder) Cleanup(f func()) { r.cleanups = append(r.cleanups, f) }

func (r *recorder) end() {
	for _, f := range r.cleanups {
		f()
	}
}

func TestStaticTerminal(t *testing.T) {
	term := New(t)
	out := term.Output()

	if out.Width() != 80 || out.Height() != 24 || out.Interactive() || out.ColorLevel() != color.LevelNone {
		t.Errorf("pinned output = %dx%d, interactive %t, level %v; want 80x24, static, no colors",
			out.Width(), out.Height(), out.Interactive(), out.ColorLevel())
	}

	pterm.Success.WithOutput(out).Println(3, "rows written")
	out.Println(pterm.NewTable([][]string{{"name", "state"}, {"api", "ready"}}).WithHeader(true))

	err := pterm.NewSpinner("Building").WithOutput(out).Run(func() error { return errors.New("exit status 1") })
	pterm.Error.WithOutput(out).Println(err)

	want := strings.Join([]string{
		"✓ 3 rows written",
		"NAME   STATE",
		"────────────",
		"api    ready",
		"○ Building",
		"✗ Building",
		"┃ ✗ Error",
		"┃ exit status 1",
	}, "\n")

	if got := term.Screen(); got != want {
		t.Errorf("screen:\n%s\nwant:\n%s", got, want)
	}
}

// The environment of the test run does not reach the pinned output.
func TestPinnedAgainstTheEnvironment(t *testing.T) {
	for key, value := range map[string]string{
		"FORCE_COLOR": "3", "PTERM_GLYPHS": "ascii", "PTERM_THEME": "light", "PTERM_WIDTH": "20", "PTERM_MODE": "interactive",
	} {
		t.Setenv(key, value)
	}

	term := New(t)

	pterm.Success.WithOutput(term.Output()).Println("Saved")

	if got, want := term.StyledScreen(), "✓ Saved"; got != want {
		t.Errorf("styled screen = %q; want %q", got, want)
	}

	if out := term.Output(); out.Width() != 80 || out.Interactive() {
		t.Errorf("output = %d columns, interactive %t; want 80, static", out.Width(), out.Interactive())
	}
}

// Outputs derived from the output of a terminal print on its screen.
func TestDerivedOutputs(t *testing.T) {
	term := New(t)

	narrow := term.Output().WithWidth(12).WithGlyphs(pterm.GlyphsASCII())
	pterm.Info.WithOutput(narrow).Println("one two three four")

	colored := term.Output().WithColorLevel(color.LevelTrueColor)
	pterm.Success.WithOutput(colored).WithHint("2 files").Println("Saved")

	if got, want := term.Screen(), "* one two\n  three four\n✓ Saved  2 files"; got != want {
		t.Errorf("screen:\n%s\nwant:\n%s", got, want)
	}

	want := "* one two\n  three four\n‹fg=#6edf87 bold›✓‹› Saved  ‹fg=#93959a›2‹› ‹fg=#93959a›files‹›"
	if got := term.StyledScreen(); got != want {
		t.Errorf("styled screen:\n%s\nwant:\n%s", got, want)
	}
}

// What scrolled off the top of the terminal is still on the screen of the
// test.
func TestScreenKeepsWhatScrolledAway(t *testing.T) {
	term := New(t)

	want := make([]string, 0, 40)

	for i := range 40 {
		line := fmt.Sprint("line ", i+1)
		term.Output().Println(line)

		want = append(want, line)
	}

	if got := term.Screen(); got != strings.Join(want, "\n") {
		t.Errorf("screen after 40 lines on 24 rows has %d lines; want all 40:\n%s", strings.Count(got, "\n")+1, got)
	}
}

func TestExitCode(t *testing.T) {
	term := New(t)

	if code, exited := term.ExitCode(); exited || code != 0 {
		t.Errorf("ExitCode() before Fatal = %d, %t; want 0, false", code, exited)
	}

	pterm.Fatal.WithOutput(term.Output()).Println("no database configured")

	if code, exited := term.ExitCode(); !exited || code != 1 {
		t.Errorf("ExitCode() after Fatal = %d, %t; want 1, true", code, exited)
	}

	if got, want := term.Screen(), "┃ ✗ Fatal\n┃ no database configured"; got != want {
		t.Errorf("screen:\n%s\nwant:\n%s", got, want)
	}
}

func TestInteractiveTerminal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		term := NewInteractive(t)
		out := term.Output()

		if !out.Interactive() {
			t.Fatalf("Interactive() = false; want true")
		}

		check := pterm.NewSpinner("Checking for updates").WithOutput(out).WithTransient(true).Start()
		install := pterm.NewSpinner("Installing dependencies").WithOutput(out).Start()

		synctest.Sleep(3200*time.Millisecond + 20*time.Millisecond)

		// While a live printer runs, the screen is the frame that is drawn.
		if got, want := term.Screen(), "⠋ Checking for updates  3.2s\n⠋ Installing dependencies  3.2s"; got != want {
			t.Errorf("screen while two spinners run:\n%s\nwant:\n%s", got, want)
		}

		check.Success()
		synctest.Sleep(900*time.Millisecond - 20*time.Millisecond)
		install.Success("Installed 214 packages")

		if got, want := term.Screen(), "✓ Installed 214 packages  4.1s"; got != want {
			t.Errorf("screen at the end:\n%s\nwant:\n%s", got, want)
		}
	})
}

func TestScriptedKeys(t *testing.T) {
	rec := &recorder{TB: t}
	term := NewInteractive(rec)

	term.Type("ab")
	term.Press("enter", "down", "ctrl+d", "alt+x", "y")
	term.Paste("pasted\ntext")

	in := input{term}

	// A buffer smaller than the paste reads it in parts.
	buf := make([]byte, 16)

	var got []string

	for {
		n, err := in.Read(buf)
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			t.Fatalf("Read error = %v; want keys, then io.EOF", err)
		}

		if len(got) > 0 && strings.HasPrefix(got[len(got)-1], "\x1b[200~") && !strings.HasSuffix(got[len(got)-1], "\x1b[201~") {
			got[len(got)-1] += string(buf[:n])

			continue
		}

		got = append(got, string(buf[:n]))
	}

	want := []string{"a", "b", "\r", "\x1b[B", "\x04", "\x1bx", "y", "\x1b[200~pasted\ntext\x1b[201~"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("keys read = %q; want %q", got, want)
	}

	rec.end()

	if len(rec.failures) != 0 {
		t.Errorf("a terminal whose keys were all read failed the test: %q", rec.failures)
	}
}

func TestKeysNobodyRead(t *testing.T) {
	rec := &recorder{TB: t}
	term := NewInteractive(rec)

	term.Press("enter", "y")
	term.Press("escape")
	rec.end()

	want := []string{
		`ptermtest: Press("escape"): not the name of a key`,
		"ptermtest: 2 scripted key presses were never read",
	}

	if strings.Join(rec.failures, "|") != strings.Join(want, "|") {
		t.Errorf("failures = %q; want %q", rec.failures, want)
	}
}

func TestKeysOnAStaticTerminal(t *testing.T) {
	rec := &recorder{TB: t}
	term := New(rec)

	term.Press("enter")
	term.Type("a")
	term.Paste("b")
	rec.end()

	if len(rec.failures) != 3 || !strings.Contains(rec.failures[0], "Press on a terminal made with New") {
		t.Errorf("failures = %q; want one for each of Press, Type and Paste", rec.failures)
	}

	if n, err := (input{term}).Read(make([]byte, 1)); n != 0 || !errors.Is(err, io.EOF) {
		t.Errorf("Read on a static terminal = %d, %v; want 0, io.EOF", n, err)
	}
}

func TestKeyNamed(t *testing.T) {
	tests := []struct {
		name string
		want vttest.Keys
		ok   bool
	}{
		{"enter", vttest.Enter, true},
		{"esc", "\x1b[27u", true},
		{"f1", "\x1bOP", true},
		{"f12", "\x1b[24~", true},
		{"f20", "\x1b[19;2~", true},
		{"shift+up", "\x1b[1;2A", true},
		{"ctrl+left", "\x1b[1;5D", true},
		{"ctrl+shift+right", "\x1b[1;6C", true},
		{"f21", "", false},
		{"space", vttest.Space, true},
		{"shift+tab", vttest.ShiftTab, true},
		{"pgdown", vttest.PageDown, true},
		{"y", "y", true},
		{"ä", "ä", true},
		{"ctrl+c", vttest.CtrlC, true},
		{"ctrl+D", vttest.CtrlD, true},
		{"alt+enter", vttest.Alt(vttest.Enter), true},
		{"alt+ctrl+a", vttest.Alt(vttest.Ctrl('a')), true},
		{"escape", "", false},
		{"ctrl+", "", false},
		{"ctrl+1", "", false},
		{"ctrl+ab", "", false},
		{"alt+", "", false},
		{"", "", false},
	}

	for _, tt := range tests {
		if got, ok := keyNamed(tt.name); ok != tt.ok || (ok && got != tt.want) {
			t.Errorf("keyNamed(%q) = %q, %t; want %q, %t", tt.name, got, ok, tt.want, tt.ok)
		}
	}
}

func TestNilTerminal(t *testing.T) {
	for name, term := range map[string]*Terminal{"nil": nil, "zero": {}} {
		term.Output().Println("printed nowhere")
		term.Press("enter")
		term.Type("a")
		term.Paste("b")

		if term.Screen() != "" || term.StyledScreen() != "" {
			t.Errorf("%s terminal has a screen: %q", name, term.Screen())
		}

		if code, exited := term.ExitCode(); code != 0 || exited {
			t.Errorf("%s terminal: ExitCode() = %d, %t; want 0, false", name, code, exited)
		}
	}
}

func TestAnswersPrompts(t *testing.T) {
	term := NewInteractive(t)

	term.Paste("y")
	term.Press("n")
	term.Type("acme")
	term.Paste("-api\x1b")
	term.Press("left", "backspace", "enter")
	term.Press("up", "up", "esc")

	out := term.Output()

	ok, err := pterm.NewConfirm("Create it?").WithOutput(out).Show()
	if ok || err != nil {
		t.Errorf("Confirm after a pasted y and n = %t, %v; want false, nil", ok, err)
	}

	name, err := pterm.NewInput("Project name").WithOutput(out).Show()
	if name != "acme-ap\x1b" || err != nil {
		t.Errorf("Input = %q, %v; want %q, nil", name, err, "acme-ap\x1b")
	}

	n, err := pterm.NewNumberInput[int]("Replicas").WithDefault(3).WithOutput(out).Show()
	if n != 3 || !errors.Is(err, pterm.ErrCanceled) {
		t.Errorf("NumberInput = %d, %v; want 3, ErrCanceled", n, err)
	}

	want := "✓ Create it?  no\n✓ Project name  acme-ap^[\n▲ Replicas  canceled"
	if got := term.Screen(); got != want {
		t.Errorf("screen:\n%s\nwant:\n%s", got, want)
	}
}

func TestEscapeThatMoreKeysFollow(t *testing.T) {
	term := NewInteractive(t)

	term.Press("esc", "ctrl+c")

	out := term.Output()

	_, err := pterm.NewInput("First").WithOutput(out).Show()
	if !errors.Is(err, pterm.ErrCanceled) {
		t.Errorf("Input after esc = %v; want ErrCanceled", err)
	}

	_, err = pterm.NewInput("Second").WithOutput(out).Show()
	if !errors.Is(err, pterm.ErrInterrupted) {
		t.Errorf("Input after ctrl+c = %v; want ErrInterrupted", err)
	}
}
