//go:build unix

package screen

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
)

// TestSignal sends a real signal to a process with open regions and looks at
// what that process left on its terminal and how it ended.
func TestSignal(t *testing.T) {
	tests := []struct {
		name string
		mode string
		sig  syscall.Signal

		// ignored starts the child with the signal ignored, as a shell does
		// for a command behind "trap '' INT".
		ignored bool

		// wantSignaled says that the signal ends the child, as its default
		// action does. wantCode is the exit status of a child that the
		// signal ends with a status instead, as Go does for SIGQUIT.
		wantSignaled bool
		wantCode     int
		wantText     string
	}{
		{
			name:         "SIGINT ends the process",
			mode:         "default",
			sig:          syscall.SIGINT,
			wantSignaled: true,
			wantText:     "log\nprompt interrupted\nspinner frame",
		},
		{
			name:         "SIGTERM ends the process",
			mode:         "default",
			sig:          syscall.SIGTERM,
			wantSignaled: true,
			wantText:     "log\nprompt interrupted\nspinner frame",
		},
		{
			// A supervisor sends it to a program whose terminal lives on.
			name:         "SIGHUP ends the process",
			mode:         "default",
			sig:          syscall.SIGHUP,
			wantSignaled: true,
			wantText:     "log\nprompt interrupted\nspinner frame",
		},
		{
			// Go ends the program with a dump of its goroutines on
			// standard error and the status 2.
			name:     "SIGQUIT ends the process",
			mode:     "default",
			sig:      syscall.SIGQUIT,
			wantCode: 2,
			wantText: "log\nprompt interrupted\nspinner frame",
		},
		{
			// Go hands the signal to the program's handler and to the
			// screen. The screen sends it once more.
			name:     "SIGINT with a handler of the program",
			mode:     "handler",
			sig:      syscall.SIGINT,
			wantText: "log\nprompt interrupted\nspinner frame\nhandled interrupt, raised 1",
		},
		{
			name:     "SIGINT with a handler of the program and NoReraise",
			mode:     "handler-noreraise",
			sig:      syscall.SIGINT,
			wantText: "log\nprompt interrupted\nspinner frame\nhandled interrupt, raised 0",
		},
		{
			name:     "SIGTERM with a handler of the program and NoReraise",
			mode:     "handler-noreraise",
			sig:      syscall.SIGTERM,
			wantText: "log\nprompt interrupted\nspinner frame\nhandled terminated, raised 0",
		},
		{
			// The program asked for the signal to do nothing, and nothing
			// is what the screen does about it.
			name:     "SIGINT that the program ignores",
			mode:     "ignore",
			sig:      syscall.SIGINT,
			wantText: "log\nspinner frame\nprompt?\n> answer\nignored true, raised 0",
		},
		{
			name:     "SIGINT that the program was started to ignore",
			mode:     "inherit",
			sig:      syscall.SIGINT,
			ignored:  true,
			wantText: "log\nspinner frame\nprompt?\n> answer\nignored true, raised 0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), os.Args[0]) //nolint:gosec // the test binary runs itself
			if tt.ignored {
				cmd = exec.CommandContext(t.Context(), "sh", "-c", `trap '' INT; exec "$0"`, os.Args[0]) //nolint:gosec // the test binary runs itself
			}

			// A child built with the race detector would otherwise sleep a
			// second before it exits.
			cmd.Env = append(os.Environ(), signalHelperEnv+"="+tt.mode, "GORACE=atexit_sleep_ms=0")

			// The child reads its input to stay alive. The pipe ends with
			// this test, so a child that missed the signal does not linger.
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

			// The child says "ready" once its regions are drawn.
			ready, err := bufio.NewReader(stderr).ReadString('\n')
			if err != nil || ready != "ready\n" {
				t.Fatalf("first line on the child's stderr = %q, %v; want %q", ready, err, "ready\n")
			}

			if err = cmd.Process.Signal(tt.sig); err != nil {
				t.Fatal(err)
			}

			if tt.mode == "ignore" || tt.mode == "inherit" {
				// Nothing ends this child but the end of its input.
				if err = stdin.Close(); err != nil {
					t.Fatal(err)
				}
			}

			output, err := io.ReadAll(stdout)
			if err != nil {
				t.Fatal(err)
			}

			err = cmd.Wait()

			var (
				exit     *exec.ExitError
				signaled bool
			)

			if errors.As(err, &exit) {
				status, _ := exit.Sys().(syscall.WaitStatus)
				signaled = status.Signaled() && status.Signal() == tt.sig
			}

			switch {
			case tt.wantSignaled && !signaled:
				t.Errorf("child ended with %v; want it killed by %v", err, tt.sig)
			case tt.wantCode != 0 && (exit == nil || exit.ExitCode() != tt.wantCode):
				t.Errorf("child ended with %v; want exit status %d", err, tt.wantCode)
			case !tt.wantSignaled && tt.wantCode == 0 && err != nil:
				t.Errorf("child ended with %v; want a clean exit", err)
			}

			v := newVT(40, 10)
			if _, err = v.Write(output); err != nil {
				t.Fatal(err)
			}

			if got := v.text(); got != tt.wantText {
				t.Errorf("terminal of the child after %v = %q; want %q", tt.sig, got, tt.wantText)
			}

			if v.cursorHidden() {
				t.Errorf("cursor of the child's terminal is hidden after %v; want visible", tt.sig)
			}

			if states := v.taskbarStates(); len(states) == 0 || states[len(states)-1] != "0;0" {
				t.Errorf("taskbar states of the child after %v = %v; want them to end with 0;0", tt.sig, states)
			}

			if x, _ := v.cursor(); x != 0 {
				t.Errorf("cursor column of the child's terminal after %v = %d; want 0", tt.sig, x)
			}
		})
	}
}

// tap is the standard output of the child. It tells when the screen writes
// to it for the first time after the process continued, which is the frame
// that draws the regions again.
type tap struct {
	continued chan struct{} // closed when the process runs again after a stop
	redrawn   chan struct{} // closed by the first write after that
	once      sync.Once
}

func (t *tap) Write(p []byte) (int, error) {
	n, err := os.Stdout.Write(p)

	select {
	case <-t.continued:
		t.once.Do(func() { close(t.redrawn) })
	default:
	}

	return n, err
}

// signalHelper is the child of TestSignal: it opens regions on its standard
// output and waits for the signal.
func signalHelper(mode string) {
	handler := mode == "handler" || mode == "handler-noreraise"

	if mode == "ignore" {
		signal.Ignore(os.Interrupt)
	}

	handled := make(chan os.Signal, 8)
	if handler {
		signal.Notify(handled, os.Interrupt, syscall.SIGTERM)
	}

	var raised atomic.Int32

	raise = func(sig os.Signal) {
		raised.Add(1)
		raiseSignal(sig)
	}

	out := &tap{continued: make(chan struct{}), redrawn: make(chan struct{})}

	stopSelf = func() {
		stopProcess()
		close(out.continued)
	}

	w := NewWriter(out, Config{
		Live:      true,
		Size:      func() (int, int) { return 40, 10 },
		Rows:      testRows,
		NoReraise: mode == "handler-noreraise",
	})

	fmt.Fprintln(w, "log")

	spinner := w.Open(Options{})
	spinner.Set(Text("spinner frame"))
	spinner.SetProgress(40)

	var prompt *Region

	prompt = w.Open(Options{OnInterrupt: func() { prompt.Finish(Text("prompt interrupted")) }})
	prompt.Set(Text("prompt?\n> answer"))

	watch.Lock()
	watcher := watch.w
	watch.Unlock()

	fmt.Fprintln(os.Stderr, "ready")

	if handler {
		sig := <-handled

		<-watcher.done
		fmt.Fprintf(w, "handled %v, raised %d\n", sig, raised.Load())

		// Leaving through the test framework would print its verdict
		// into the output that the parent reads.
		os.Exit(0)
	}

	// The default action of the signal ends the process while it reads. If
	// the read returns instead, the parent has given up, or the signal was
	// one that the program ignores.
	_, _ = io.Copy(io.Discard, os.Stdin)

	if mode == "suspend" {
		// The process was stopped and continued in between. The parent
		// expects the regions back on the terminal before they finish.
		<-out.redrawn

		spinner.Finish(Text("spinner frame"))
		prompt.Finish(Text("prompt?\n> answer"))

		os.Exit(0)
	}

	if mode == "ignore" || mode == "inherit" {
		spinner.Finish(Text("spinner frame"))
		prompt.Finish(Text("prompt?\n> answer"))

		// A handler for the signal would have ended the ignoring.
		fmt.Fprintf(w, "ignored %v, raised %d\n", signal.Ignored(os.Interrupt), raised.Load())

		os.Exit(0)
	}

	os.Exit(3)
}

// TestNotIgnoredKeepsItsInput checks that leaving out an ignored signal does
// not write into the list it got, which is a list of the package.
func TestNotIgnoredKeepsItsInput(t *testing.T) {
	signal.Ignore(syscall.SIGUSR1)
	t.Cleanup(func() { signal.Reset(syscall.SIGUSR1) })

	sigs := []os.Signal{syscall.SIGUSR1, syscall.SIGUSR2}

	got := notIgnored(sigs...)

	if len(got) != 1 || got[0] != syscall.SIGUSR2 {
		t.Errorf("notIgnored(SIGUSR1, SIGUSR2) = %v; want [SIGUSR2]", got)
	}

	if sigs[0] != syscall.SIGUSR1 || sigs[1] != syscall.SIGUSR2 {
		t.Errorf("notIgnored(SIGUSR1, SIGUSR2) left its input as %v; want it unchanged", sigs)
	}
}
