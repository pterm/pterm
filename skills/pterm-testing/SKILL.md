---
name: pterm-testing
description: Test a Go program that prints with PTerm v0.13, using the ptermtest package for a pinned in-memory terminal, screen assertions, scripted prompt keys, live printers under a fake clock and golden output. Load when writing or fixing tests for code that calls pterm, or when such tests depend on the machine, hang or flake.
---

# Testing code that prints with PTerm

`github.com/pterm/pterm/ptermtest` gives a test a terminal that exists only in memory: an output to print on, keys to answer prompts with, and the screen a person would see. Its package doc (`go doc github.com/pterm/pterm/ptermtest`) is the reference; the `pterm` skill covers the library itself.

## Rules

1. **Hand the output in.** Code under test takes a `*pterm.Output` and prints through it: `out.Println(table)`, `pterm.Success.WithOutput(out)`, `WithOutput(out)` on live printers and prompts. A nil output means the default output, so production callers pass `nil` or `pterm.Default()`.
2. **One terminal per test.** `ptermtest.New(t)` for code that only prints and for what happens where nobody can answer (pipe, CI, agent). `ptermtest.NewInteractive(t)` when prompts must read keys or live printers must redraw.
3. **Compare the whole screen with `==`.** `term.Screen()` is plain text: the final state of everything printed, lines joined by `"\n"`, no trailing spaces, no trailing empty lines. Call it when the code under test is done.
4. **Nothing depends on the machine.** Both terminals are pinned: 80 columns, 24 rows, no colors, Unicode glyphs, the dark theme, no environment variable has a say. Change a setting on the output with the same methods a program uses: `term.Output().WithWidth(40)`.
5. **Code that prints on the default output** gets the terminal with `pterm.SetDefault(term.Output())` and the old default back in `t.Cleanup`. Such a test changes package state: never mark it `t.Parallel()`.

## Printing

```go
package report_test

import (
	"testing"

	"github.com/pterm/pterm"
	"github.com/pterm/pterm/ptermtest"
)

// Report is the code under test.
func Report(out *pterm.Output, rows [][]string) {
	out.Println(pterm.NewTable(rows).WithHeader(true))
	pterm.Warning.WithOutput(out).Println("disk almost full")
}

func TestReport(t *testing.T) {
	term := ptermtest.New(t)

	Report(term.Output(), [][]string{{"Name", "Status"}, {"api", "running"}})

	want := "NAME   STATUS\n" +
		"──────────────\n" +
		"api    running\n" +
		"▲ disk almost full"
	if got := term.Screen(); got != want {
		t.Errorf("Report printed:\n%s\nwant:\n%s", got, want)
	}
}
```

Warnings and errors go to the stderr writer of the output; the terminal shows both streams, in order.

To check colors and attributes, raise the color level and read `term.StyledScreen()`, which marks each styled run as `‹fg=#6edf87 bold›✓‹›`. Check styles only where the style is the point; the plain screen is the sturdier assertion. Inline styles such as `pterm.Accent(s)`, `Tone.Sprint` and `FixedTone(c).Sprint` resolve against the default output, not the one they are printed on: to test them, make the terminal's output the default (rule 5).

## Prompts

Script the keys before the code asks. Prompts take them in order, one prompt after the other.

```go
package setup_test

import (
	"errors"
	"testing"

	"github.com/pterm/pterm"
	"github.com/pterm/pterm/ptermtest"
)

func TestSetup(t *testing.T) {
	term := ptermtest.NewInteractive(t)
	term.Type("acme") // Type presses no Enter
	term.Press("enter")
	term.Press("down", "enter") // the second region
	term.Press("y")

	out := term.Output()

	name, err := pterm.NewInput("Project name").WithOutput(out).Show()
	if err != nil {
		t.Fatal(err)
	}

	region, err := pterm.NewSelect("Region", []string{"eu-central-1", "eu-west-1"}).WithOutput(out).Show()
	if err != nil {
		t.Fatal(err)
	}

	ok, err := pterm.NewConfirm("Create it?").WithOutput(out).Show()
	if err != nil || !ok {
		t.Fatalf("Confirm = %t, %v; want true, nil", ok, err)
	}

	want := "✓ Project name  acme\n" +
		"✓ Region  eu-west-1\n" +
		"✓ Create it?  yes"
	if got := term.Screen(); got != want || name != "acme" || region != "eu-west-1" {
		t.Errorf("screen:\n%s\nwant:\n%s", got, want)
	}
}

func TestSetupWithoutTerminal(t *testing.T) {
	term := ptermtest.New(t) // static: prompts answer with their default

	_, err := pterm.NewInput("Project name").WithOutput(term.Output()).Show()
	if !errors.Is(err, pterm.ErrNotInteractive) {
		t.Errorf("Show() error = %v; want ErrNotInteractive", err)
	}
}
```

- Keys are named as in `pterm.KeyMap.WithBinding`: `"enter"`, `"esc"`, `"space"`, `"tab"`, `"up"`, `"down"`, `"backspace"`, a character such as `"y"`, or a combination such as `"ctrl+d"`. `term.Paste(text)` scripts a paste, which never submits or answers.
- Too few keys: the waiting prompt returns `pterm.ErrInputClosed`, so the test fails instead of hanging. Keys nobody read fail the test when it ends.
- `"esc"` makes the prompt return `pterm.ErrCanceled` and leave `▲ question  canceled`. `"ctrl+c"` returns `pterm.ErrInterrupted`; the test process stays alive.
- An `"esc"` that a character or a `ctrl+` key follows reads as one Alt chord with it: after `term.Press("esc", "y")` the first prompt is canceled and the `y` never reaches the next one, and `"esc", "ctrl+c"` reads as an interrupt. Script the Escape as the last key of a test, or give the cancel a test of its own.
- `term.Press` on a terminal from `ptermtest.New` fails the test: a static terminal reads no keys.

## Live printers and time

On a static terminal a spinner or a progress bar prints its start line and its final line, and the screen holds both:

```
○ Building
✓ Building  3.0s
```

Elapsed times appear only for runs of a second or more, so quick code leaves none on the screen. For code that waits, or to see a live printer while it runs, run the test in a `testing/synctest` bubble: time is fake there and moves only when the code sleeps, so every time on the screen is exact.

```go
package build_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/pterm/pterm"
	"github.com/pterm/pterm/ptermtest"
)

func TestBuild(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		term := ptermtest.New(t)

		err := pterm.NewSpinner("Building").WithOutput(term.Output()).Run(func() error {
			time.Sleep(3 * time.Second) // the build
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}

		if got, want := term.Screen(), "○ Building\n✓ Building  3.0s"; got != want {
			t.Errorf("screen:\n%s\nwant:\n%s", got, want)
		}
	})
}
```

With `ptermtest.NewInteractive` inside the bubble, `term.Screen()` while the printer runs returns the frame drawn at that moment; call `synctest.Wait()` first so the printer has drawn. Never `time.Sleep` outside a bubble to wait for a frame.

## Golden output

For long output, keep the expected screen in a file under `testdata/` and compare with `==`. A flag rewrites the files after an intended change (`go test -update-golden`); read the diff before committing it. Do not name the flag `update`: importing `ptermtest` already defines a test flag of that name, and a second definition panics when the test binary starts.

```go
package report_test

import (
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/pterm/pterm"
	"github.com/pterm/pterm/ptermtest"
)

var update = flag.Bool("update-golden", false, "rewrite the golden files")

func TestReportGolden(t *testing.T) {
	term := ptermtest.New(t)
	term.Output().Println(pterm.NewTree([]pterm.Node{{Text: "api", Children: []pterm.Node{{Text: "cmd"}}}}))

	path := filepath.Join("testdata", t.Name()+".golden")
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(term.Screen()), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if got := term.Screen(); got != string(want) {
		t.Errorf("screen:\n%s\nwant:\n%s", got, want)
	}
}
```

## Fatal

`pterm.Fatal` on a terminal's output prints its block and returns instead of ending the test process. `term.ExitCode()` reports whether it was called and with which code.

## Without ptermtest

Print into a buffer through an output pinned by hand; the "Testing" section of `go doc github.com/pterm/pterm.Output` lists every setting to pin (`WithColorLevel`, `WithTheme`, `WithGlyphs`, `WithEnvLook(false)`, `WithWidth`, `WithHeight`, `WithMode`, `WithStdin`). Leave one out and the result depends on the machine that runs the test.
