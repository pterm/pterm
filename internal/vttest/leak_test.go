package vttest

import (
	"bytes"
	"errors"
	"flag"
	"os"
	"os/exec"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestMain(m *testing.M) {
	if os.Getenv("VTTEST_FLAG_DEMO") == "1" {
		// A test binary that imports ptermtest and defines -update itself
		// reaches this point with its own flag only.
		if flag.Lookup("update") != nil {
			os.Exit(3)
		}

		os.Exit(0)
	}

	if os.Getenv("VTTEST_LEAK_DEMO") == "1" {
		block := make(chan struct{})

		go leakyWorker(block)

		leakTimeout = 0
	}

	os.Exit(VerifyNoLeaks(m))
}

// leakyWorker blocks until block is closed. Its name marks its goroutine in
// stack dumps.
func leakyWorker(block chan struct{}) {
	<-block
}

func hasWorker(stacks []string) bool {
	for _, s := range stacks {
		if strings.Contains(s, "vttest.leakyWorker") {
			return true
		}
	}

	return false
}

func TestLeakedGoroutines(t *testing.T) {
	// The bubble makes the polling in waitForLeaks use fake time, and Wait
	// makes sure the worker runs before the check.
	synctest.Test(t, func(t *testing.T) {
		if hasWorker(leakedGoroutines()) {
			t.Fatal("leakedGoroutines() reports a worker before it was started")
		}

		block := make(chan struct{})

		go leakyWorker(block)

		synctest.Wait()

		if !hasWorker(leakedGoroutines()) {
			t.Error("leakedGoroutines() misses a goroutine blocked on a channel")
		}

		close(block)

		if hasWorker(waitForLeaks(time.Second)) {
			t.Error("waitForLeaks(1s) reports a goroutine that has returned")
		}
	})
}

func TestIgnoredGoroutines(t *testing.T) {
	stack := "goroutine 7 [chan receive]:\nos/signal.signal_recv()\n\t/go/src/runtime/sigqueue.go:152 +0x29"
	if !ignored(stack) {
		t.Errorf("ignored(%q) = false; want true", stack)
	}

	stack = "goroutine 9 [chan receive]:\nexample.com/spinner.(*Spinner).loop(0xc000010000)\n\t/src/spinner.go:10 +0x29"
	if ignored(stack) {
		t.Errorf("ignored(%q) = true; want false", stack)
	}
}

func TestVerifyNoLeaksExits(t *testing.T) {
	// The leak only exists in a child process, where TestMain starts a
	// goroutine that never returns and runs no tests.
	cmd := exec.Command(os.Args[0], "-test.run=^$") //nolint:gosec // re-runs this test binary

	cmd.Env = append(os.Environ(), "VTTEST_LEAK_DEMO=1")

	var stderr bytes.Buffer

	cmd.Stderr = &stderr

	err := cmd.Run()

	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Fatalf("test binary with a leaked goroutine exited with %v; want exit status 1", err)
	}

	if got := stderr.String(); !strings.Contains(got, "goroutines still running after the tests: 1") || !strings.Contains(got, "created by github.com/pterm/pterm/internal/vttest.TestMain") {
		// The worker may not have run yet, so its stack is matched by the
		// line that names where it was started.
		t.Errorf("stderr of the test binary = %q; want a report naming TestMain as its creator", got)
	}
}

func TestUpdateFlagDefinedByVerifyNoLeaks(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^$") //nolint:gosec // re-runs this test binary

	cmd.Env = append(os.Environ(), "VTTEST_FLAG_DEMO=1")

	if err := cmd.Run(); err != nil {
		t.Errorf("test binary that checks -update before VerifyNoLeaks exited with %v; want no -update defined at init", err)
	}

	if flag.Lookup("update") == nil {
		t.Error("flag.Lookup(\"update\") after VerifyNoLeaks = nil; want the -update flag")
	}
}
