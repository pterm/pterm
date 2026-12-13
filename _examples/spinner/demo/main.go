// Command demo shows a spinner and the lines it can leave behind.
package main

import (
	"errors"
	"time"

	"github.com/pterm/pterm"
)

func main() {
	// The short form: Run shows the spinner while the function runs. The
	// function cannot fail, so Run returns nil unless a signal ended the
	// spinner, and then the program ends with the signal anyway.
	err := pterm.NewSpinner("Installing dependencies").
		WithSuccessText("Installed 214 packages").
		Run(func() error {
			time.Sleep(2200 * time.Millisecond)

			return nil
		})
	if err != nil {
		return
	}

	// The long form: a handle to update and to end.
	connect := pterm.NewSpinner("Connecting").Start()

	time.Sleep(1200 * time.Millisecond)
	connect.Update("Authenticating")
	connect.SetHint("token from keychain")
	time.Sleep(1200 * time.Millisecond)
	connect.Success("Connected to ", pterm.Accent("eu-west-1"))

	// Run ends with the failure line and returns the error to print.
	err = pterm.NewSpinner("Running the migrations").
		WithFailText("Migration 0042 failed").
		Run(func() error {
			time.Sleep(1400 * time.Millisecond)

			return errors.New(`relation "orders" does not exist`)
		})
	if err != nil {
		pterm.Error.Println(err)
	}

	compile := pterm.NewSpinner("Compiling").Start()

	time.Sleep(1100 * time.Millisecond)
	compile.Warning("Compiled with 2 warnings")

	watch := pterm.NewSpinner("Watching for changes").Start()

	time.Sleep(1300 * time.Millisecond)
	watch.Stop()
}
