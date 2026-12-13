package term

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	code := m.Run()

	if leaks := leakedGoroutines(); code == 0 && leaks != "" {
		fmt.Fprintf(os.Stderr, "goroutines of package term still running after the tests:\n\n%s\n", leaks)

		code = 1
	}

	os.Exit(code)
}

// leakedGoroutines returns the stacks of goroutines that run code of this
// package, other than the one running TestMain. Stop on a watcher waits for
// its goroutine, so none may be left once the tests return.
func leakedGoroutines() string {
	buf := make([]byte, 1<<20)
	buf = buf[:runtime.Stack(buf, true)]

	var leaks []string

	for stack := range strings.SplitSeq(string(buf), "\n\n") {
		if strings.Contains(stack, "pterm/internal/term.") && !strings.Contains(stack, "term.TestMain") {
			leaks = append(leaks, stack)
		}
	}

	return strings.Join(leaks, "\n\n")
}

// mapEnv returns an Env that reads only m.
func mapEnv(m map[string]string) Env {
	return func(key string) (string, bool) {
		value, ok := m[key]

		return value, ok
	}
}
