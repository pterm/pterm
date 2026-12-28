// Command tail shows the last lines of a log under a spinner. Pick it for a
// command whose output helps while it runs and matters when it fails.
package main

import (
	"fmt"
	"time"

	"github.com/pterm/pterm"
)

func main() {
	// The handle is an io.Writer: the output of a command goes into it.
	install := pterm.NewSpinner("Installing dependencies").WithTail(3).Start()

	for i, pkg := range []string{"acme/api", "acme/store", "acme/queue", "acme/auth", "acme/mail", "acme/cli"} {
		fmt.Fprintf(install, "fetch %s@v1.%d.0\n", pkg, i+2)
		time.Sleep(450 * time.Millisecond)
	}

	// The tail goes when the spinner succeeds.
	install.Success("Installed 6 packages")

	// When it fails, the last lines stay.
	migrate := pterm.NewSpinner("Running the migrations").WithTail(3).Start()

	for _, line := range []string{"apply 0040_add_index", "apply 0041_backfill", `apply 0042_orders: relation "orders" does not exist`} {
		fmt.Fprintln(migrate, line)
		time.Sleep(600 * time.Millisecond)
	}

	migrate.Fail("Migration 0042 failed")
}
