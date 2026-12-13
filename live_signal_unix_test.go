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
	"time"
)

// liveSignalChildMode names the live printer that the test binary shows
// when it runs as the child of TestLiveSignal, and how it treats the
// signal. It is a flag and not a variable of the environment, which
// TestMain clears: a child that lost its mode would run the test again and
// start a child of its own.
var liveSignalChildMode = flag.String("pterm.live-signal-child", "", "run as the child of TestLiveSignal in this mode")

// liveSignalTimeout is the longest a child of TestLiveSignal may run. It
// ends a child that missed the signal.
const liveSignalTimeout = 30 * time.Second

// TestLiveSignal sends a real SIGINT to a process that shows a live printer
// and reads what the process left on its terminal and how it ended: with
// the signal, or, with WithSignalReraise(false), through its own handler.
func TestLiveSignal(t *testing.T) {
	if *liveSignalChildMode != "" {
		liveSignalChild(*liveSignalChildMode)

		return
	}

	tests := []struct {
		mode         string
		wantSignaled bool

		// final is the line the printer leaves. With a handler of the
		// program, the handler and PTerm see the signal at the same time,
		// and either the program's Stop or the interrupt ends the printer
		// first; finalOr is the line of the other.
		final, finalOr string
		want           []string
	}{
		{"progress", true, "▲ Uploading  interrupted", "", []string{taskbarClear}},
		{"progress-handler", false, "▲ Uploading  interrupted", "○ Uploading  stopped at 3 of 10", []string{taskbarClear, "handled interrupt"}},

		// An area keeps its last frame, and a fullscreen area leaves the
		// alternate screen.
		{"area", true, "CPU   42%", "", nil},
		{"area-handler", false, "CPU   42%", "", []string{"handled interrupt"}},
		{"fullscreen", true, "", "", []string{altScreenEnter, altScreenLeave}},
		{"fullscreen-handler", false, "", "", []string{altScreenLeave + "handled interrupt"}},

		// The program stops the printer the moment the signal closed it,
		// and its main returns: the signal still ends the process.
		{"spinner-returns", true, "▲ Working  interrupted", "", nil},
		{"area-returns", true, "CPU   42%", "", nil},

		// A prompt that SIGTERM ends while its validator runs, and one
		// whose Show returns to a main that exits with status 0.
		{"input-checks", true, "▲ Name  canceled", "", nil},
		{"input-returns", true, "▲ Name  canceled", "", nil},
	}

	for _, tt := range tests {
		t.Run(tt.mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), liveSignalTimeout)
			defer cancel()

			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestLiveSignal$", "-pterm.live-signal-child="+tt.mode) //nolint:gosec // the test binary runs itself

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

			if strings.HasPrefix(tt.mode, "input-") {
				// The answer that runs the validator.
				if _, err = io.WriteString(stdin, "a\r"); err != nil {
					t.Fatal(err)
				}
			}

			ready, err := bufio.NewReader(stderr).ReadString('\n')
			if err != nil || ready != "ready\n" {
				t.Fatalf("first line on the child's stderr = %q, %v; want %q", ready, err, "ready\n")
			}

			sig := syscall.SIGINT
			if strings.HasPrefix(tt.mode, "input-") {
				sig = syscall.SIGTERM
			}

			if err = cmd.Process.Signal(sig); err != nil {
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

			if tt.final != "" && !strings.Contains(got, tt.final+"\r\n") && (tt.finalOr == "" || !strings.Contains(got, tt.finalOr+"\r\n")) {
				t.Errorf("child output %q does not end the printer with %q", got, tt.final)
			}

			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("child output %q does not contain %q", got, want)
				}
			}

			// The cursor shows again, after the last frame.
			if i, j := strings.LastIndex(got, "\x1b[?25h"), strings.LastIndex(got, "\x1b[?25l"); i < j {
				t.Errorf("child output %q leaves the cursor hidden", got)
			}
		})
	}
}

// liveSignalChild shows the live printer of mode on standard output and
// waits for a signal.
func liveSignalChild(mode string) {
	printer, handler := strings.CutSuffix(mode, "-handler")

	// TestMain cleared the environment. The child stands in for Windows
	// Terminal, which shows the progress on its tab.
	_ = os.Setenv("WT_SESSION", "1") // setting a variable of the own process does not fail on unix

	out := New(os.Stdout).WithMode(ModeInteractive).WithWidth(60).WithEnvLook(false)
	handled := make(chan os.Signal, 1)

	if handler {
		out = out.WithSignalReraise(false)

		signal.Notify(handled, os.Interrupt)
	}

	var stop func()

	switch printer {
	case "spinner-returns":
		sp := NewSpinner("Working").WithOutput(out).Start()

		fmt.Fprintln(os.Stderr, "ready")

		<-sp.line.region.Done()
		sp.Success()
		os.Exit(0)

	case "area-returns":
		area := NewArea().WithOutput(out).Start()
		area.Update("CPU   42%")
		fmt.Fprintln(os.Stderr, "ready")

		<-area.area.region.Done()
		area.Stop()
		os.Exit(0)

	case "input-checks", "input-returns":
		_, _ = NewInput("Name").WithValidate(func(string) error {
			fmt.Fprintln(os.Stderr, "ready")

			if printer == "input-checks" {
				select {}
			}

			return errors.New("try again")
		}).WithOutput(out).Show() // the error is the interrupt, which ends the process

		os.Exit(0)

	case "progress":
		bar := NewProgress("Uploading", 10).WithOutput(out).Start()
		bar.Add(3)

		stop = bar.Stop

	case "area", "fullscreen":
		area := NewArea().WithFullscreen(printer == "fullscreen").WithOutput(out).Start()
		area.Update("CPU   42%")

		stop = area.Stop
	}

	fmt.Fprintln(os.Stderr, "ready")

	if handler {
		sig := <-handled

		stop()
		fmt.Fprintln(os.Stdout, "handled", sig)
		os.Exit(0)
	}

	// The signal ends the process; the end of the input means it did not.
	_, _ = io.Copy(io.Discard, os.Stdin) // the error does not matter, the read only waits

	os.Exit(3)
}
