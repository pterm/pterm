// Command demo shows a spinner and the lines it can leave behind.
package main

import (
	"errors"
	"time"

	"github.com/pterm/pterm"
)

func main() {
	// The short form: Run shows the spinner while the function runs. The
	// function cannot fail, so Run returns an error only when a signal
	// ended the spinner (ErrInterrupted).
	err := pterm.NewSpinner("Installing dependencies").
		WithSuccessText("Installed 214 packages").
		Run(func() error {
			time.Sleep(time.Second)

			return nil
		})
	if err != nil {
		return
	}

	// The long form: a handle to update and to end. End every handle with
	// Success, Fail, Warning or Stop, or its line keeps spinning.
	connect := pterm.NewSpinner("Connecting").Start()

	time.Sleep(time.Second)
	connect.Update("Authenticating")
	connect.SetHint("token from keychain")
	time.Sleep(time.Second)
	connect.Success("Connected to ", pterm.Accent("eu-west-1"))

	// Run ends with the failure line and returns the error to print.
	err = pterm.NewSpinner("Running the migrations").
		WithFailText("Migration 0042 failed").
		Run(func() error {
			time.Sleep(time.Second)

			return errors.New(`relation "orders" does not exist`)
		})
	if err != nil {
		pterm.Error.Println(err)
	}

	compile := pterm.NewSpinner("Compiling").Start()

	time.Sleep(time.Second)
	compile.Warning("Compiled with 2 warnings")

	// Stop ends without a verdict, for work that has no outcome.
	watch := pterm.NewSpinner("Watching for changes").Start()

	time.Sleep(time.Second)
	watch.Stop()
}
