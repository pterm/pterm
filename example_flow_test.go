package pterm_test

import (
	"errors"
	"os"

	"github.com/pterm/pterm"
)

func ExampleFlow() {
	build := func() error { return nil }
	plan := [][]string{
		{"Change", "From", "To"},
		{"version", "1.4.1", "1.4.2"},
		{"replicas", "3", "5"},
	}

	// Everything printed inside Run joins the rail of the flow. The spinner,
	// the section, the table and the prompt are the same calls as outside a
	// flow.
	flow := pterm.NewFlow("Deploy api").
		WithHint("production").
		WithSuccessText("Deployed api 1.4.2")

	err := flow.Run(func() error {
		if err := pterm.NewSpinner("Building image").Run(build); err != nil {
			return err
		}

		pterm.NewSection("Plan", pterm.NewTable(plan).WithHeader(true)).Render()

		ok, err := pterm.NewConfirm("Deploy api to production?").Show()
		if err != nil {
			return err // Esc ends the flow as canceled, Ctrl+C ends the program
		}

		if !ok {
			return pterm.ErrCanceled // and so does a "no"
		}

		pterm.Success.WithHint("5 of 5 replicas").Println("Rolled out")

		return nil
	})
	if err != nil {
		// Run closed the flow with its failure line or its canceled line
		// and printed no error. A cancel needs no error block.
		if !errors.Is(err, pterm.ErrCanceled) && !errors.Is(err, pterm.ErrInterrupted) {
			pterm.Error.Println(err)
		}

		os.Exit(1)
	}
}

func ExampleFlow_Start() {
	flow := pterm.NewFlow("Deploy api").WithHint("production").Start()
	defer flow.Stop()

	pterm.Success.WithHint("42s").Println("Built image")

	if err := errors.New("readiness probe failed: HTTP 503"); err != nil {
		// The error block stands behind the rail, the end line names the
		// failure and says what state things are in.
		pterm.Error.Println(err)
		flow.SetHint("production still runs 1.4.1")
		flow.Fail("Deploy failed")

		return
	}

	flow.Success("Deployed api 1.4.2")
	// Output:
	// ┌ Deploy api  production
	// │
	// ✓ Built image  42s
	// │
	// │ ┃ ✗ Error
	// │ ┃ readiness probe failed: HTTP 503
	// │
	// └ Deploy failed  production still runs 1.4.1
}

func ExampleFlow_Run() {
	install := func() error { return errors.New("checksum mismatch") }

	// Run prints no error. The flow ends with its failure line, and the
	// caller prints the error below it.
	err := pterm.NewFlow("Install acme").
		WithFailText("Install failed").
		Run(func() error {
			pterm.Success.Println("Downloaded acme 1.4.2")

			return install()
		})
	if err != nil {
		pterm.Error.Println(err)
	}
	// Output:
	// ┌ Install acme
	// │
	// ✓ Downloaded acme 1.4.2
	// │
	// └ Install failed
	// ┃ ✗ Error
	// ┃ checksum mismatch
}

func ExampleFlow_nested() {
	_ = pterm.NewFlow("Release").Run(func() error {
		pterm.Success.Println("Tagged v1.4.2")

		// A flow inside a flow draws its rail behind the outer one.
		return pterm.NewFlow("Publish").WithSuccessText("Published 3 packages").Run(func() error {
			pterm.Success.Println("api")
			pterm.Success.Println("worker")
			pterm.Success.Println("cli")

			return nil
		})
	})
	// Output:
	// ┌ Release
	// │
	// ✓ Tagged v1.4.2
	// │
	// │ ┌ Publish
	// │ │
	// │ ✓ api
	// │ ✓ worker
	// │ ✓ cli
	// │ │
	// │ └ Published 3 packages
	// │
	// └ Release done
}

func ExampleRunningFlow_Cancel() {
	flow := pterm.NewFlow("Clean caches").Start()
	defer flow.Stop()

	pterm.NewStatus(pterm.GlyphSkipped).WithHint("in use").Println("docker")

	flow.SetHint("nothing was changed")
	flow.Cancel()
	// Output:
	// ┌ Clean caches
	// │
	// – docker  in use
	// │
	// └ Canceled  nothing was changed
}
