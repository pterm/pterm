//go:build unix

package screen

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"
)

// atStop replaces the function that stops the process with one that calls
// stopped in its place.
func atStop(t *testing.T, stopped func()) {
	t.Helper()

	old := stopSelf
	stopSelf = stopped

	t.Cleanup(func() { stopSelf = old })
}

// suspend hands the signal of Ctrl+Z to the handler, as the os/signal
// package does.
func suspend(t *testing.T) *watcher {
	t.Helper()

	watch.Lock()
	w := watch.w
	watch.Unlock()

	if w == nil {
		t.Fatal("no signal handler is installed")
	}

	w.suspend <- syscall.SIGTSTP

	return w
}

// Ctrl+Z gives the terminal back to the shell before the process stops, and
// the regions come back on a clean row when the process runs again.
func TestSuspend(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var e echo

		v := newVT(40, 10)
		cfg := v.config()
		cfg.DisableEcho = e.disable
		w := NewWriter(v, cfg)

		fmt.Fprintln(w, "log")

		bar := w.Open(Options{})
		bar.Set(Text("progress bar"))

		prompt := w.Open(Options{})
		prompt.Set(Content{Text: "? Name\n> Ada", Cursor: &Cell{Line: 1, Col: 5}})
		synctest.Sleep(DefaultFrameInterval)

		stops := 0

		atStop(t, func() {
			stops++

			if got, want := v.text(), "log"; got != want {
				t.Errorf("text when the process stops = %q; want %q", got, want)
			}

			if x, y := v.cursor(); x != 0 || y != 1 || v.cursorHidden() {
				t.Errorf("cursor when the process stops = (%d,%d), hidden %v; want (0,1), hidden false", x, y, v.cursorHidden())
			}

			e.want(t, "when the process stops", 1, 1)

			// What the shell prints while the process is stopped.
			fmt.Fprint(v, "\n[1]+  Stopped\n$ fg\n")
		})

		handler := suspend(t)

		synctest.Wait()

		if stops != 1 {
			t.Fatalf("stops of the process after SIGTSTP = %d; want 1", stops)
		}

		// Nothing is drawn before the process is told that it runs again.
		bar.Set(Text("progress bar 2"))
		fmt.Fprintln(w, "written while stopped")
		synctest.Sleep(resumeGrace / 2)

		if got, want := v.text(), "log\n\n[1]+  Stopped\n$ fg"; got != want {
			t.Errorf("text before SIGCONT = %q; want %q", got, want)
		}

		handler.resume <- syscall.SIGCONT

		synctest.Wait()

		want := "log\n\n[1]+  Stopped\n$ fg\nwritten while stopped\nprogress bar 2\n? Name\n> Ada"
		if got := v.text(); got != want {
			t.Errorf("text after SIGCONT = %q; want %q", got, want)
		}

		wantCursor(t, v, "after SIGCONT", 5, 7)
		e.want(t, "after SIGCONT", 2, 1)

		// The rows are known again.
		prompt.Erase()
		synctest.Sleep(resumeGrace)
		bar.Set(Text("bar"))
		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "log\n\n[1]+  Stopped\n$ fg\nwritten while stopped\nbar"; got != want {
			t.Errorf("text after an update behind SIGCONT = %q; want %q", got, want)
		}

		if !v.cursorHidden() {
			t.Error("cursor is visible after the prompt closed; want hidden")
		}

		bar.Erase()
		e.want(t, "after the last region closed", 2, 2)
	})
}

// Where the process cannot be stopped, the regions come back by themselves.
func TestSuspendWithoutStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		w := NewWriter(v, v.config())

		r := w.Open(Options{})
		r.Set(Text("spin"))

		atStop(t, func() {})

		suspend(t)
		synctest.Wait()

		if got, want := v.text(), ""; got != want || v.cursorHidden() {
			t.Errorf("after SIGTSTP: text = %q, cursor hidden = %v; want %q, false", got, v.cursorHidden(), want)
		}

		synctest.Sleep(resumeGrace)

		if got, want := v.text(), "spin"; got != want || !v.cursorHidden() {
			t.Errorf("after the wait for SIGCONT: text = %q, cursor hidden = %v; want %q, true", got, v.cursorHidden(), want)
		}

		// A region that closes while the regions are off the terminal still
		// prints its final content, and the last one ends the live phase.
		// It closes on its own goroutine: closing the last region waits
		// for the handler.
		var stopped atomic.Int32

		atStop(t, func() {
			stopped.Store(int32(v.writeCount())) //nolint:gosec // a handful of writes

			go r.Finish(Text("done"))
		})

		suspend(t)
		synctest.Wait()

		if got, want := v.text(), "done"; got != want || v.cursorHidden() {
			t.Errorf("after Finish during SIGTSTP: text = %q, cursor hidden = %v; want %q, false", got, v.cursorHidden(), want)
		}

		// The cursor shows since the stop. Nothing has to show it again.
		if got, want := string(bytes.Join(v.writes[stopped.Load():], nil)), "\x1b[?2026hdone\r\n\x1b[J\x1b[?2026l"; got != want {
			t.Errorf("bytes written by Finish during SIGTSTP = %q; want %q", got, want)
		}

		if watching() || openScreens() != 0 {
			t.Errorf("after Finish during SIGTSTP: handler installed = %v, screens with regions = %d; want false, 0", watching(), openScreens())
		}
	})
}

// A process that was stopped from outside finds its terminal in a state it
// does not know, and starts over as well.
func TestContinueWithoutSuspend(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var e echo

		v := newVT(40, 10)
		cfg := v.config()
		cfg.DisableEcho = e.disable
		w := NewWriter(v, cfg)

		r := w.Open(Options{})
		r.Set(Text("spin"))

		watch.Lock()
		handler := watch.w
		watch.Unlock()

		// Nobody touched the terminal in between: the cursor is still
		// behind the region, which is drawn again in its place.
		handler.resume <- syscall.SIGCONT

		synctest.Wait()

		if got, want := v.text(), "spin"; got != want {
			t.Errorf("text after SIGCONT on an untouched terminal = %q; want %q", got, want)
		}

		// The shell reported the stop behind the region, went on below, and
		// left the cursor showing.
		fmt.Fprint(v, "\n[1]+  Stopped\n$ fg\n\x1b[?25h")

		handler.resume <- syscall.SIGCONT

		synctest.Wait()

		if got, want := v.text(), "spin\n[1]+  Stopped\n$ fg\nspin"; got != want {
			t.Errorf("text after SIGCONT = %q; want %q", got, want)
		}

		if !v.cursorHidden() {
			t.Error("cursor is visible after SIGCONT; want hidden")
		}

		// The echo was off all along and is turned on once, at the end.
		e.want(t, "after SIGCONT", 1, 0)

		r.Set(Text("spun"))
		synctest.Sleep(DefaultFrameInterval)
		r.Erase()

		if got, want := v.text(), "spin\n[1]+  Stopped\n$ fg"; got != want {
			t.Errorf("text after Erase = %q; want %q", got, want)
		}

		e.want(t, "after the region closed", 1, 1)
	})
}

// The terminal may have another size when the process runs again, and
// nothing but the frame after the stop says so. The views run for it.
func TestResizeWhileStopped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		cfg := v.config()
		cfg.WatchSize = nil
		w := NewWriter(v, cfg)

		r := w.Open(Options{})
		defer r.Erase()

		r.SetFunc(func(size Size) Content { return Text(fmt.Sprintf("%d columns", size.Cols)) })
		synctest.Sleep(DefaultFrameInterval)

		atStop(t, func() { v.resize(20, 10) })

		handler := suspend(t)

		synctest.Wait()

		handler.resume <- syscall.SIGCONT

		synctest.Sleep(DefaultFrameInterval)

		if got, want := v.text(), "20 columns"; got != want {
			t.Errorf("text after the terminal was resized during the stop = %q; want %q", got, want)
		}
	})
}

// The frame that puts the cursor into a region may have failed. The shell
// gets a cursor that shows all the same.
func TestSuspendAfterFailedFrame(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		dest := &faulty{vt: v}
		w := NewWriter(dest, v.config())

		r := w.Open(Options{})
		defer r.Erase()

		synctest.Sleep(DefaultFrameInterval)

		dest.failWith(errors.New("write failed"))
		r.Set(Content{Text: "> name", Cursor: &Cell{Col: 2}})

		stops := 0

		atStop(t, func() {
			stops++

			if v.cursorHidden() {
				t.Error("cursor is hidden when the process stops; want visible")
			}
		})

		handler := suspend(t)

		synctest.Wait()

		if stops != 1 {
			t.Fatalf("stops of the process after SIGTSTP = %d; want 1", stops)
		}

		handler.resume <- syscall.SIGCONT

		synctest.Wait()
	})
}

// A signal may arrive while the handler is on its way out, because the last
// region just closed. If that region belonged to a writer with NoReraise,
// the signal is not sent again, whether the handler notices the signal
// first or its own end.
func TestNoReraiseDuringHandlerRemoval(t *testing.T) {
	raised := recordRaise(t)

	for range 50 {
		synctest.Test(t, func(t *testing.T) {
			v := newVT(40, 10)
			cfg := v.config()
			cfg.NoReraise = true
			w := NewWriter(v, cfg)

			r := w.Open(Options{})
			r.Set(Text("spin"))

			// The handler is busy with a stop while the signal arrives and
			// the region closes.
			stopped, proceed := make(chan struct{}), make(chan struct{})

			atStop(t, func() {
				close(stopped)
				<-proceed
			})

			handler := suspend(t)

			<-stopped

			handler.ch <- os.Interrupt

			closed := make(chan struct{})

			go func() {
				defer close(closed)

				r.Erase()
			}()

			synctest.Wait()
			close(proceed)

			<-closed
		})
	}

	if got := raised(); len(got) != 0 {
		t.Errorf("signals sent again for a writer with NoReraise = %v; want none", got)
	}
}

// stoppedBy reports whether status is that of a process stopped by sig. It
// reads the bits as the C macros WIFSTOPPED and WSTOPSIG do, the same on Linux,
// macOS and the BSDs. On macOS and the BSDs WaitStatus.Stopped is false for a
// stop by SIGSTOP, which it reports as Continued.
func stoppedBy(status syscall.WaitStatus, sig syscall.Signal) bool {
	return status&0xff == 0x7f && syscall.Signal(status>>8&0xff) == sig
}

// TestStopSignal stops a real process with SIGTSTP and continues it.
func TestStopSignal(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), os.Args[0]) //nolint:gosec // the test binary runs itself

	cmd.Env = append(os.Environ(), signalHelperEnv+"=suspend", "GORACE=atexit_sleep_ms=0")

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

	if err = cmd.Process.Signal(syscall.SIGTSTP); err != nil {
		t.Fatal(err)
	}

	// The child is not reaped by this: it is stopped, not gone.
	var status syscall.WaitStatus
	if _, err = syscall.Wait4(cmd.Process.Pid, &status, syscall.WUNTRACED, nil); err != nil {
		t.Fatal(err)
	}

	if !stoppedBy(status, syscall.SIGSTOP) {
		t.Errorf("child after SIGTSTP: status %#x; want it stopped by SIGSTOP", status)
	}

	if err = cmd.Process.Signal(syscall.SIGCONT); err != nil {
		t.Fatal(err)
	}

	// The end of its input tells the child to finish.
	if err = stdin.Close(); err != nil {
		t.Fatal(err)
	}

	output, err := io.ReadAll(stdout)
	if err != nil {
		t.Fatal(err)
	}

	if err = cmd.Wait(); err != nil {
		t.Errorf("child ended with %v; want a clean exit", err)
	}

	// The regions go away and the cursor shows before the stop, and both
	// come back after it.
	if shows, hides := bytes.Count(output, []byte(seqShowCursor)), bytes.Count(output, []byte(seqHideCursor)); shows != 2 || hides != 2 {
		t.Errorf("child showed the cursor %d times and hid it %d times; want 2 and 2", shows, hides)
	}

	v := newVT(40, 10)
	if _, err = v.Write(output); err != nil {
		t.Fatal(err)
	}

	if got, want := v.text(), "log\nspinner frame\nprompt?\n> answer"; got != want {
		t.Errorf("terminal of the child = %q; want %q", got, want)
	}

	if v.cursorHidden() {
		t.Error("cursor of the child's terminal is hidden; want visible")
	}
}
