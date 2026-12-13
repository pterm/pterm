//go:build unix

package pterm

import (
	"bufio"
	"bytes"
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

// flowSignalChildMode names what the child of TestFlowSignal shows inside
// its flows and how it treats the signal. It is a flag and not a variable
// of the environment, which TestMain clears.
var flowSignalChildMode = flag.String("pterm.flow-signal-child", "", "run as the child of TestFlowSignal in this mode")

// ctrlC stands for the key Ctrl+C in the tests of TestFlowSignal, which
// the parent types into the input of the child instead of sending a
// signal.
const ctrlC = syscall.Signal(0)

// TestFlowSignal ends a process that shows two nested flows, with a real
// signal or with Ctrl+C typed into a prompt, and reads what the process
// left on its terminal: the lines of what ran, then both rails closed
// below them.
func TestFlowSignal(t *testing.T) {
	if *flowSignalChildMode != "" {
		flowSignalChild(*flowSignalChildMode)

		return
	}

	interrupted := []string{"│ └ Interrupted", "└ Interrupted"}

	tests := []struct {
		mode         string
		sig          syscall.Signal
		wantSignaled bool

		// ready is what the child shows before the parent ends it, and
		// order what its output shows, in this order. With a handler of
		// the program, the handler and PTerm see the signal at the same
		// time, and either the program's Stop calls or the interrupt
		// close the flows first; then only the closed outer rail is
		// certain.
		ready string
		order []string
	}{
		{"spinner", syscall.SIGINT, true, "Pushing image", append([]string{"│ ▲ Pushing image  interrupted\r\n"}, interrupted...)},
		{"handler", syscall.SIGINT, false, "Pushing image", []string{"\n│ └", "\n└", "handled interrupt"}},
		{"plain", syscall.SIGINT, true, "step", append([]string{"│ ● step\n"}, interrupted...)},
		{"plain", syscall.SIGTERM, true, "step", append([]string{"│ ● step\n"}, interrupted...)},
		{"prompt", syscall.SIGINT, true, "Go on?", append([]string{"│ ▲ Go on?  canceled"}, interrupted...)},
		{"prompt", ctrlC, true, "Go on?", append([]string{"│ ▲ Go on?  canceled"}, interrupted...)},
		{"prompt-spinner", syscall.SIGINT, true, "Go on?", append([]string{"│ ▲ Background  interrupted"}, interrupted...)},
		{"prompt-spinner", ctrlC, true, "Go on?", append([]string{"│ ▲ Go on?  canceled", "│ ▲ Background  interrupted"}, interrupted...)},
		{"prompt-handler", ctrlC, false, "Go on?", []string{"│ ▲ Go on?  canceled", "│ └ Canceled", "└ Canceled", "returned pterm: interrupted"}},
	}

	for _, tt := range tests {
		name := tt.mode + "/" + tt.sig.String()
		if tt.sig == ctrlC {
			name = tt.mode + "/ctrl+c"
		}

		t.Run(name, func(t *testing.T) {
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

			if err = cmd.Start(); err != nil {
				t.Fatal(err)
			}

			// The child is ready once its output shows what the test ends.
			var output bytes.Buffer

			r := bufio.NewReader(stdout)

			for !strings.Contains(output.String(), tt.ready) {
				b, readErr := r.ReadByte()
				if readErr != nil {
					t.Fatalf("child output %q ends before it shows %q: %v", output.String(), tt.ready, readErr)
				}

				output.WriteByte(b)
			}

			if tt.sig == ctrlC {
				_, err = io.WriteString(stdin, "\x03")
			} else {
				err = cmd.Process.Signal(tt.sig)
			}

			if err != nil {
				t.Fatal(err)
			}

			if _, err = io.Copy(&output, r); err != nil {
				t.Fatal(err)
			}

			err = cmd.Wait()

			var exit *exec.ExitError

			signaled := errors.As(err, &exit) && exit.Sys().(syscall.WaitStatus).Signaled()
			if signaled != tt.wantSignaled || (!signaled && err != nil) {
				t.Errorf("child ended with %v; want signaled %t", err, tt.wantSignaled)
			}

			got := output.String()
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

// flowSignalChild shows what mode names inside two flows on standard
// output and waits for a signal or for Ctrl+C.
func flowSignalChild(mode string) {
	out := New(os.Stdout).WithMode(ModeInteractive).WithWidth(60).WithEnvLook(false)
	handled := make(chan os.Signal, 1)

	if strings.HasSuffix(mode, "handler") {
		out = out.WithSignalReraise(false)

		signal.Notify(handled, os.Interrupt)
	}

	switch mode {
	case "spinner", "handler":
		outer := NewFlow("Deploy api").WithOutput(out).Start()
		inner := NewFlow("Push").WithOutput(out).Start()
		spinner := NewSpinner("Pushing image").WithTimer(false).WithOutput(out).Start()

		if mode == "handler" {
			sig := <-handled

			// The program closes the flows, or the signal did already.
			spinner.Stop()
			inner.Stop()
			outer.Stop()
			fmt.Fprintln(os.Stdout, "handled", sig)
			os.Exit(0)
		}

	case "plain":
		NewFlow("Deploy api").WithOutput(out).Start()
		NewFlow("Push").WithOutput(out).Start()
		Info.WithOutput(out).Println("step")

	case "prompt", "prompt-spinner", "prompt-handler":
		err := NewFlow("Deploy api").WithOutput(out).Run(func() error {
			return NewFlow("Push").WithOutput(out).Run(func() error {
				if mode == "prompt-spinner" {
					NewSpinner("Background").WithTimer(false).WithOutput(out).Start()
				}

				_, err := NewConfirm("Go on?").WithOutput(out).Show()

				return err
			})
		})

		fmt.Fprintln(os.Stdout, "returned", err)
		os.Exit(0)
	}

	// The signal ends the process; the end of the input means it did not.
	_, _ = io.Copy(io.Discard, os.Stdin) // the error does not matter, the read only waits

	os.Exit(3)
}
