// Command demo shows a spinner and the lines it can leave behind.
package main

import (
	"errors"
	"time"

	"github.com/pterm/pterm"
)

func main() {
	// The short form: Run shows the spinner while the function runs.
	_ = pterm.NewSpinner("Installing dependencies").
		WithSuccessText("Installed 214 packages").
		Run(func() error {
			time.Sleep(2200 * time.Millisecond)

			return nil
		})

	// The long form: a handle to update and to end.
	s := pterm.NewSpinner("Connecting").Start()

	time.Sleep(1200 * time.Millisecond)
	s.Update("Authenticating")
	s.SetHint("token from keychain")
	time.Sleep(1200 * time.Millisecond)
	s.Success("Connected to ", pterm.Accent("eu-west-1"))

	// Run ends with the failure line and returns the error to print.
	err := pterm.NewSpinner("Running the migrations").
		WithFailText("Migration 0042 failed").
		Run(func() error {
			time.Sleep(1400 * time.Millisecond)

			return errors.New(`relation "orders" does not exist`)
		})
	if err != nil {
		pterm.Error.Println(err)
	}

	w := pterm.NewSpinner("Compiling").Start()

	time.Sleep(1100 * time.Millisecond)
	w.Warning("Compiled with 2 warnings")

	t := pterm.NewSpinner("Watching for changes").Start()

	time.Sleep(1300 * time.Millisecond)
	t.Stop()
}
