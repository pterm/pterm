// Command failure shows a deploy that fails: the failed step keeps its
// log, the error stands behind the rail, a rollback follows, and the end
// line says what state things are in. Like a real deploy tool, it exits
// with status 1.
//
//example:exit 1
package main

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/pterm/pterm"
)

func main() {
	// The error is on the screen already, behind the rail.
	if err := deploy(); err != nil {
		os.Exit(1)
	}
}

// deploy rolls out the new version, which fails, and rolls back.
func deploy() error {
	// Start gives a handle, so the error block can stand behind the rail
	// before the flow closes, and the end line can say what is running.
	flow := pterm.NewFlow("Deploy api").WithHint("production").Start()
	defer flow.Stop()

	pterm.Success.WithHint("21.8s").Println("Applied 2 migrations")

	rollout := pterm.NewSpinner("Rolling out").WithTail(3).Start()

	for _, line := range []string{"api-7d9f8 ready", "api-2xk4p ready", "api-9wq1z readiness probe failed: HTTP 503"} {
		time.Sleep(700 * time.Millisecond)
		fmt.Fprintln(rollout, line)
	}

	// A failed step keeps the last lines of its log.
	rollout.Fail()

	err := fmt.Errorf("replica api-9wq1z did not become ready: %w", errors.New("readiness probe failed: HTTP 503"))
	pterm.Error.Println(pterm.ErrorWithHint(err, "Run acme logs api-9wq1z to see why"))

	// Steps that still run after the failure are ordinary steps.
	rollback := pterm.NewSpinner("Rolling back to 1.4.1").
		WithSuccessText("Rolled back to 1.4.1").
		Run(func() error {
			time.Sleep(1200 * time.Millisecond)

			return nil
		})
	if rollback != nil {
		pterm.Error.Println(rollback)
		flow.SetHint("production state unknown")
		flow.Fail("Rollback failed")

		return rollback
	}

	flow.SetHint("production still runs 1.4.1")
	flow.Fail("Deploy failed")

	return err
}
