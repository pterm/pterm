package pterm_test

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/pterm/pterm"
)

func ExampleConfirm() {
	// With a default the prompt also answers where nobody can: in a pipe,
	// in CI and under a coding agent Show returns false at once.
	ok, err := pterm.NewConfirm("Delete 3 files?").WithDefault(false).Show()
	switch {
	case errors.Is(err, pterm.ErrCanceled), errors.Is(err, pterm.ErrInterrupted):
		return // the person left; the prompt printed its canceled line
	case err != nil:
		pterm.Error.Println(err)
		return
	}

	if ok {
		pterm.Success.Println("Deleted")
	}

	// Output:
	// ✓ Delete 3 files?  no  default
}

func ExampleConfirm_WithAnswers() {
	overwrite, err := pterm.NewConfirm("acme.toml exists").
		WithAnswers("overwrite", "keep").
		WithDefault(false).
		Show()
	if err != nil {
		return
	}

	if !overwrite {
		pterm.Info.Println("Kept the existing acme.toml")

		return
	}

	pterm.Success.Println("Wrote a fresh acme.toml")

	// Output:
	// ✓ acme.toml exists  keep  default
	// ● Kept the existing acme.toml
}

func ExampleConfirm_ShowContext() {
	// Go on with "yes" when nobody answers within ten seconds. The prompt
	// then leaves the line "▲ Continue?  timed out".
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	ok, err := pterm.NewConfirm("Continue?").WithDefault(true).ShowContext(ctx)
	if errors.Is(err, context.DeadlineExceeded) {
		ok, err = true, nil
	}

	if err != nil {
		return
	}

	if ok {
		pterm.Info.Println("Continuing")
	}

	// Output:
	// ✓ Continue?  yes  default
	// ● Continuing
}

func ExampleContinue() {
	pterm.Info.Println("Insert the second disk")

	// The pause leaves no line behind. In a pipe it does not wait.
	if err := pterm.NewContinue().Show(); err != nil {
		return
	}

	pterm.Success.Println("Reading the second disk")

	// Output:
	// ● Insert the second disk
	// ✓ Reading the second disk
}

func ExampleContinue_WithAnyKey() {
	pterm.Info.Println("The release notes are in your browser")

	// "Press any key to continue". Esc and Ctrl+C still cancel.
	if err := pterm.NewContinue().WithAnyKey(true).Show(); err != nil {
		return
	}

	pterm.Success.Println("Upgraded to 1.4.2")

	// Output:
	// ● The release notes are in your browser
	// ✓ Upgraded to 1.4.2
}

func ExampleInput() {
	name, err := pterm.NewInput("Project name").
		WithPlaceholder("my-app").
		WithValidate(func(text string) error {
			if strings.ContainsAny(text, " /") {
				return errors.New("no spaces or slashes")
			}

			return nil
		}).
		Show()
	if err != nil {
		return
	}

	pterm.Info.Println("Creating", name)
}

func ExampleInput_secret() {
	// A password field: the text is masked while typing and in the
	// answered line.
	token, err := pterm.NewInput("API token").WithSecret(true).Show()
	if err != nil {
		return
	}

	if token == "" {
		pterm.Warning.Println("No token given, requests stay anonymous")

		return
	}

	pterm.Success.Println("Saved the token to the keychain")
}

func ExampleInput_WithDefault() {
	// With a default the prompt also answers where nobody can type: in a
	// pipe, in CI and under a coding agent it prints its line and goes on.
	name, err := pterm.NewInput("Project name").WithDefault("acme-api").Show()
	if err != nil {
		return
	}

	pterm.Info.Println("Creating", name)

	// Output:
	// ✓ Project name  acme-api  default
	// ● Creating acme-api
}

func ExampleInput_multiline() {
	// Enter starts a new line and ctrl+d finishes; the prompt says so.
	notes, err := pterm.NewInput("Release notes").WithMultiline(true).Show()
	if err != nil {
		return
	}

	pterm.Info.Println("Wrote", strings.Count(notes, "\n")+1, "lines to CHANGELOG.md")
}

func ExampleInput_WithInitial() {
	// The field starts with the current value, ready to be edited.
	name, err := pterm.NewInput("Rename the project").WithInitial("acme-api").Show()
	if err != nil {
		return
	}

	pterm.Success.Println("Renamed the project to", name)
}

func ExampleNumberInput() {
	port, err := pterm.NewNumberInput[int]("Port").WithDefault(8080).WithRange(1, 65535).Show()
	if err != nil {
		return
	}

	ratio, err := pterm.NewNumberInput[float64]("Sample ratio").WithDefault(0.5).WithStep(0.05).Show()
	if err != nil {
		return
	}

	pterm.Info.Println("Port", port, "ratio", ratio)

	// Output:
	// ✓ Port  8080  default
	// ✓ Sample ratio  0.5  default
	// ● Port 8080 ratio 0.5
}

func ExampleKeyMap() {
	old := pterm.Default()
	defer pterm.SetDefault(old)

	vim := pterm.NewKeyMap().
		WithBinding(pterm.ActionUp, "up", "k").
		WithBinding(pterm.ActionDown, "down", "j")

	// For every prompt of the program.
	pterm.SetDefault(pterm.Default().WithKeyMap(vim))
}
