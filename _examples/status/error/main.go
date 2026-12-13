// Command error shows the error block, with a hint and the errors it wraps.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/pterm/pterm"
)

func main() {
	// An error is always a block: title, message, hint and what it wraps.
	_, err := os.Open("/etc/acme/config.yaml")
	if err != nil {
		err = fmt.Errorf("could not read config.yaml: %w", err)
		pterm.Error.WithHint("Run acme doctor to see where acme looks for it").Println(err)
	}

	pterm.Println()

	// The hint can travel with the error from where the cause is known.
	err = pterm.ErrorWithHint(errors.New("port 8080 is already in use"), "Stop the other process or pass --port")
	pterm.Error.WithTitle("Could not start").Println(err)

	pterm.Println()

	// Text of several lines turns a status into a block as well.
	pterm.Warning.Println("Disk almost full\n/var is at 96%. Builds start to fail when it runs out of space.")
}
