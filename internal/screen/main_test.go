package screen

import (
	"os"
	"testing"

	"github.com/pterm/pterm/internal/vttest"
)

func TestMain(m *testing.M) {
	// A child of a signal test is no test run. It has to start with the
	// signal dispositions it inherited, which the leak check changes.
	if mode := os.Getenv(signalHelperEnv); mode != "" {
		signalHelper(mode)

		return
	}

	os.Exit(vttest.VerifyNoLeaks(m))
}

// signalHelperEnv selects what the test binary does when it runs as the
// child of a signal test.
const signalHelperEnv = "PTERM_SCREEN_SIGNAL_HELPER"
