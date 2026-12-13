package ptermtest_test

import (
	"errors"
	"testing"

	"atomicgo.dev/color"
	"github.com/pterm/pterm"
	"github.com/pterm/pterm/ptermtest"
)

// report is the code under test: it prints through the output it is given.
func report(out *pterm.Output, rows int) {
	pterm.Success.WithOutput(out).Println(rows, "rows written")
}

func ExampleNew() {
	var t *testing.T // the t of your test function

	term := ptermtest.New(t)
	report(term.Output(), 3)

	if got, want := term.Screen(), "✓ 3 rows written"; got != want {
		t.Errorf("report printed:\n%s\nwant:\n%s", got, want)
	}
}

func ExampleNew_default() {
	var t *testing.T // the t of your test function

	// On a static terminal a prompt answers with its default.
	term := ptermtest.New(t)

	ok, err := pterm.NewConfirm("Deploy?").WithDefault(true).WithOutput(term.Output()).Show()
	if err != nil || !ok {
		t.Errorf("Show() = %t, %v; want true, nil", ok, err)
	}

	// Without a default it cannot ask.
	_, err = pterm.NewInput("Project name").WithOutput(term.Output()).Show()
	if !errors.Is(err, pterm.ErrNotInteractive) {
		t.Errorf("Show() error = %v; want ErrNotInteractive", err)
	}
}

func ExampleNewInteractive() {
	var t *testing.T // the t of your test function

	term := ptermtest.NewInteractive(t)
	term.Type("acme")
	term.Press("enter")

	name, err := pterm.NewInput("Project name").WithOutput(term.Output()).Show()
	if err != nil || name != "acme" {
		t.Errorf("Show() = %q, %v; want acme, nil", name, err)
	}

	if got, want := term.Screen(), "✓ Project name  acme"; got != want {
		t.Errorf("screen:\n%s\nwant:\n%s", got, want)
	}
}

func ExampleTerminal_Press() {
	var t *testing.T // the t of your test function

	term := ptermtest.NewInteractive(t)
	term.Press("down", "enter") // pick the second option

	env, err := pterm.NewSelect("Deploy to", []string{"staging", "production"}).
		WithOutput(term.Output()).
		Show()
	if err != nil || env != "production" {
		t.Errorf("Show() = %q, %v; want production, nil", env, err)
	}
}

func ExampleTerminal_Press_cancel() {
	var t *testing.T // the t of your test function

	term := ptermtest.NewInteractive(t)
	term.Press("esc")

	_, err := pterm.NewConfirm("Deploy?").WithOutput(term.Output()).Show()
	if !errors.Is(err, pterm.ErrCanceled) {
		t.Errorf("Show() error = %v; want ErrCanceled", err)
	}

	if got, want := term.Screen(), "▲ Deploy?  canceled"; got != want {
		t.Errorf("screen:\n%s\nwant:\n%s", got, want)
	}
}

func ExampleTerminal_StyledScreen() {
	var t *testing.T // the t of your test function

	term := ptermtest.New(t)
	out := term.Output().WithColorLevel(color.LevelTrueColor)

	pterm.Success.WithOutput(out).Println("Saved")

	t.Log(term.StyledScreen()) // ‹fg=#7ee08a bold›✓‹› Saved
}

func ExampleTerminal_ExitCode() {
	var t *testing.T // the t of your test function

	term := ptermtest.New(t)
	pterm.Fatal.WithOutput(term.Output()).Println("no database configured")

	if code, exited := term.ExitCode(); !exited || code != 1 {
		t.Errorf("exit = %d, %t; want 1, true", code, exited)
	}
}
