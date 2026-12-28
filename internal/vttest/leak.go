package vttest

import (
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"testing"
	"time"
)

// leakTimeout is how long goroutines get to finish after the tests ended.
// Goroutines that are stopping, such as a live printer that was just told to
// stop, need a moment to return. It is a variable for the harness's own test.
var leakTimeout = 2 * time.Second

// ignoredGoroutines are functions of goroutines that outlive tests by
// design. A goroutine is ignored when any frame of its stack is one of them.
var ignoredGoroutines = []string{
	"os/signal.signal_recv",
	"os/signal.loop",
	"testing.(*M).Run",
	"testing.(*M).startAlarm",
	"testing.runExample",
	"testing.tRunner",
	"testing.runFuzzing",
	"runtime.ensureSigM",
	"runtime/trace.Start",
}

// VerifyNoLeaks runs the tests of m and returns the exit code for the test
// binary: the code of m.Run, or 1 when the tests passed but goroutines they
// started are still running. It prints the stacks of those goroutines to
// stderr. Call it from TestMain:
//
//	func TestMain(m *testing.M) {
//		os.Exit(vttest.VerifyNoLeaks(m))
//	}
//
// Goroutines get two seconds to exit after the last test before they count
// as leaked. When the tests fail, the check is skipped.
//
// It also makes tests that install signal handlers safe to run in a synctest
// bubble, see startSignalLoop, and defines the -update flag that [Golden]
// reads.
func VerifyNoLeaks(m *testing.M) int {
	startSignalLoop()
	defineUpdateFlag()

	if code := m.Run(); code != 0 {
		return code
	}

	leaked := waitForLeaks(leakTimeout)
	if len(leaked) == 0 {
		return 0
	}

	fmt.Fprintf(os.Stderr, "vttest: goroutines still running after the tests: %d\n\n%s\n", len(leaked), strings.Join(leaked, "\n\n"))

	return 1
}

// waitForLeaks returns the stacks of leaked goroutines, polling until there
// are none or the timeout has passed.
func waitForLeaks(timeout time.Duration) []string {
	deadline := time.Now().Add(timeout)
	pause := time.Millisecond

	for {
		leaked := leakedGoroutines()
		if len(leaked) == 0 || time.Now().After(deadline) {
			return leaked
		}

		runtime.Gosched()
		time.Sleep(pause)
		pause = min(2*pause, 100*time.Millisecond)
	}
}

// leakedGoroutines returns the stacks of all goroutines except the calling
// one and those in ignoredGoroutines.
func leakedGoroutines() []string {
	buf := make([]byte, 64<<10)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			buf = buf[:n]
			break
		}

		buf = make([]byte, 2*len(buf))
	}

	// The first stack in the dump is the calling goroutine.
	stacks := strings.Split(strings.TrimSpace(string(buf)), "\n\n")

	var leaked []string

	for _, s := range stacks[1:] {
		if !ignored(s) {
			leaked = append(leaked, s)
		}
	}

	return leaked
}

func ignored(stack string) bool {
	for line := range strings.SplitSeq(stack, "\n") {
		for _, fn := range ignoredGoroutines {
			if strings.HasPrefix(line, fn+"(") {
				return true
			}
		}
	}

	return false
}

// startSignalLoop makes the runtime start its signal goroutine now. The
// first signal.Notify of a process starts it, and started inside a synctest
// bubble it brings the process down with "select on synctest channel from
// outside bubble".
func startSignalLoop() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt)
	signal.Stop(ch)
}
