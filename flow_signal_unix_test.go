//go:build unix

package pterm

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"testing"
)

// flowSignalChildMode names how the child of TestFlowSignal treats the
// signal. It is a flag and not a variable of the environment, which
// TestMain clears.
var flowSignalChildMode = flag.String("pterm.flow-signal-child", "", "run as the child of TestFlowSignal in this mode")

// TestFlowSignal sends a real SIGINT to a process that shows a spinner in
// a nested flow, and reads what the process left on its terminal: the
// interrupted spinner, then both rails closed below it.
func TestFlowSignal(t *testing.T) {
	if *flowSignalChildMode != "" {
		flowSignalChild(*flowSignalChildMode)

		return
	}

	tests := []struct {
		mode         string
		wantSignaled bool

		// order is what the output shows, in this order. With a handler
		// of the program, the handler and PTerm see the signal at the same
		// time, and either the program's Stop calls or the interrupt close
		// the flows first; then only the closed outer rail is certain.
		order []string
	}{
		{"reraise", true, []string{"│ ▲ Pushing image  interrupted\r\n", "│ └ Interrupted", "└ Interrupted"}},
		{"handler", false, []string{"\n│ └", "\n└", "handled interrupt"}},
	}

	for _, tt := range tests {
		t.Run(tt.mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), liveSignalTimeout)
			defer cancel()

			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestFlowSignal$", "-pterm.flow-signal-child="+tt.mode) //nolint:gosec // the test binary runs itself

			// A child built with the race detector would otherwise sleep a
			// second before it exits.
			cmd.Env = append(os.Environ(), "GORACE=atexit_sleep_ms=0")

			// The child waits on its input. The pipe ends with this test,
			// so a child that missed the signal does not linger.
			stdin, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}

			defer stdin.Close()

			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}

			stderr, err := cmd.StderrPipe()
			if err != nil {
				t.Fatal(err)
			}

			if err = cmd.Start(); err != nil {
				t.Fatal(err)
			}

			ready, err := bufio.NewReader(stderr).ReadString('\n')
			if err != nil || ready != "ready\n" {
				t.Fatalf("first line on the child's stderr = %q, %v; want %q", ready, err, "ready\n")
			}

			if err = cmd.Process.Signal(syscall.SIGINT); err != nil {
				t.Fatal(err)
			}

			output, err := io.ReadAll(stdout)
			if err != nil {
				t.Fatal(err)
			}

			err = cmd.Wait()

			var exit *exec.ExitError

			signaled := errors.As(err, &exit) && exit.Sys().(syscall.WaitStatus).Signaled()
			if signaled != tt.wantSignaled || (!signaled && err != nil) {
				t.Errorf("child ended with %v; want signaled %t", err, tt.wantSignaled)
			}

			got := string(output)

			// The spinner ends first, then the inner rail and the outer one.
			at := 0

			for _, want := range tt.order {
				i := strings.Index(got[at:], want)
				if i < 0 {
					t.Errorf("child output %q does not show %q after what came before", got, want)

					break
				}

				at += i + len(want)
			}

			// The cursor shows again, after the last frame.
			if i, j := strings.LastIndex(got, "\x1b[?25h"), strings.LastIndex(got, "\x1b[?25l"); i < j {
				t.Errorf("child output %q leaves the cursor hidden", got)
			}
		})
	}
}

// flowSignalChild shows a spinner inside two flows on standard output and
// waits for a signal.
func flowSignalChild(mode string) {
	out := New(os.Stdout).WithMode(ModeInteractive).WithWidth(60).WithEnvLook(false)
	handled := make(chan os.Signal, 1)

	if mode == "handler" {
		out = out.WithSignalReraise(false)

		signal.Notify(handled, os.Interrupt)
	}

	outer := NewFlow("Deploy api").WithOutput(out).Start()
	inner := NewFlow("Push").WithOutput(out).Start()
	spinner := NewSpinner("Pushing image").WithTimer(false).WithOutput(out).Start()

	fmt.Fprintln(os.Stderr, "ready")

	if mode == "handler" {
		sig := <-handled

		// The signal closed the flows already, so these do nothing.
		spinner.Stop()
		inner.Stop()
		outer.Stop()
		fmt.Fprintln(os.Stdout, "handled", sig)
		os.Exit(0)
	}

	// The signal ends the process; the end of the input means it did not.
	_, _ = io.Copy(io.Discard, os.Stdin) // the error does not matter, the read only waits

	os.Exit(3)
}
