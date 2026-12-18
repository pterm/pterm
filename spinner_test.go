package pterm

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/screen"
	"github.com/pterm/pterm/internal/vttest"
)

// liveOutput returns an interactive output on a virtual terminal of the
// given size: no colors, Unicode glyphs, nothing detected.
func liveOutput(t *testing.T, cols, rows int) (*Output, *vttest.Terminal) {
	t.Helper()

	vt := vttest.NewTerminal(t, cols, rows)

	return pinned(vt).WithWidth(0).WithMode(ModeInteractive).WithSignalReraise(false), vt
}

// screenIs fails the test unless the terminal shows want.
func screenIs(t *testing.T, vt *vttest.Terminal, when, want string) {
	t.Helper()

	synctest.Wait()

	if got := vt.Screen(); got != want {
		t.Errorf("screen %s:\n%s\nwant:\n%s", when, got, want)
	}
}

// lastLineIs fails the test unless the last line of the terminal is want.
func lastLineIs(t *testing.T, vt *vttest.Terminal, when, want string) {
	t.Helper()

	synctest.Wait()

	got := vt.Screen()
	if last := got[strings.LastIndex(got, "\n")+1:]; last != want {
		t.Errorf("last line %s = %q; want %q, the screen is:\n%s", when, last, want, got)
	}
}

func TestSpinnerFrames(t *testing.T) {
	for _, v := range []vttest.Variant{
		{Name: "truecolor-dark", Colors: vttest.TrueColor},
		{Name: "16color", Colors: vttest.Colors16},
		{Name: "ascii", ASCII: true},
	} {
		t.Run(v.Name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				vt := vttest.NewTerminal(t, 40, 6)
				out := variantOutput(vt, v).WithWidth(0).WithMode(ModeInteractive).WithSignalReraise(false)

				s := NewSpinner("Installing dependencies").WithOutput(out).WithTail(2).Start()

				synctest.Wait()
				vt.Frame("start")

				// One turn through the whole set, back to the first frame.
				set := braille.unicode
				if v.ASCII {
					set = braille.ascii
				}

				for i := range set.frames {
					synctest.Sleep(set.interval)
					vt.Frame(fmt.Sprintf("frame %d", i+1))
				}

				fmt.Fprint(s, "resolve acme/api\nfetch 214 packages\nlink")
				synctest.Sleep(time.Second)
				vt.Frame("with a tail, a second later")

				s.Success("Installed 214 packages")
				vt.Frame("success")

				if got := vt.StyledScreen(); v.Colors == vttest.TrueColor && !strings.HasPrefix(got, "‹fg=#6edf87 bold›✓‹›") {
					t.Errorf("styled final line = %q; want a bold success mark", got)
				}

				vttest.Golden(t, "frames", vt.Frames())
			})
		})
	}
}

// Each glyph form turns at its own speed: the braille frames every 80ms,
// the ASCII ones every 130ms. WithInterval sets one speed for both.
func TestSpinnerIntervals(t *testing.T) {
	tests := []struct {
		name    string
		ascii   bool
		every   time.Duration
		spinner Spinner
		want    []string
	}{
		{"braille", false, 80 * time.Millisecond, NewSpinner("Working"), []string{"⠋", "⠙", "⠹", "⠸"}},
		{"ascii", true, 130 * time.Millisecond, NewSpinner("Working"), []string{"|", "/", "-", "\\"}},
		{"braille with an interval", false, 50 * time.Millisecond, NewSpinner("Working").WithInterval(50 * time.Millisecond), []string{"⠋", "⠙", "⠹", "⠸"}},
		{"ascii with an interval", true, 50 * time.Millisecond, NewSpinner("Working").WithInterval(50 * time.Millisecond), []string{"|", "/", "-", "\\"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				vt := vttest.NewTerminal(t, 40, 4)
				out := variantOutput(vt, vttest.Variant{ASCII: tt.ascii}).WithWidth(0).WithMode(ModeInteractive).WithSignalReraise(false)

				s := tt.spinner.WithOutput(out).WithTimer(false).Start()
				defer s.Stop()

				for i, mark := range tt.want {
					if i > 0 {
						// Just before the next tick the frame still stands.
						synctest.Sleep(tt.every - time.Millisecond)
						screenIs(t, vt, fmt.Sprintf("before tick %d", i), tt.want[i-1]+" Working")
						synctest.Sleep(time.Millisecond)
					}

					screenIs(t, vt, fmt.Sprintf("at tick %d", i), mark+" Working")
				}
			})
		})
	}
}

func TestSpinnerEndings(t *testing.T) {
	tests := []struct {
		name string
		cfg  Spinner
		end  func(s *RunningSpinner)
		want string
	}{
		{"Success", NewSpinner("Installing"), func(s *RunningSpinner) { s.Success() }, "✓ Installing  4.1s"},
		{"Success with operands", NewSpinner("Installing"), func(s *RunningSpinner) { s.Success("Installed ", 214, " packages") }, "✓ Installed 214 packages  4.1s"},
		{"Success with a success text", NewSpinner("Installing").WithSuccessText("Installed"), func(s *RunningSpinner) { s.Success() }, "✓ Installed  4.1s"},
		{"operands win over the success text", NewSpinner("Installing").WithSuccessText("Installed"), func(s *RunningSpinner) { s.Success("Done") }, "✓ Done  4.1s"},
		{"Success with a hint", NewSpinner("Installing").WithHint("214 packages"), func(s *RunningSpinner) { s.Success() }, "✓ Installing  214 packages, 4.1s"},
		{"Success without the timer", NewSpinner("Installing").WithTimer(false), func(s *RunningSpinner) { s.Success("Built") }, "✓ Built"},
		{"Fail", NewSpinner("Installing"), func(s *RunningSpinner) { s.Fail() }, "✗ Installing  4.1s"},
		{"Fail with a fail text", NewSpinner("Installing").WithFailText("Install failed"), func(s *RunningSpinner) { s.Fail() }, "✗ Install failed  4.1s"},
		{"Fail with operands", NewSpinner("Installing").WithFailText("Install failed"), func(s *RunningSpinner) { s.Fail("No network") }, "✗ No network  4.1s"},
		{"Warning", NewSpinner("Installing"), func(s *RunningSpinner) { s.Warning() }, "▲ Installing  4.1s"},
		{"Warning with operands", NewSpinner("Installing"), func(s *RunningSpinner) { s.Warning("Installed with 2 peer warnings") }, "▲ Installed with 2 peer warnings  4.1s"},
		{"Stop", NewSpinner("Installing"), func(s *RunningSpinner) { s.Stop() }, "○ Installing  stopped after 4.1s"},
		{"Stop without the timer", NewSpinner("Installing").WithTimer(false), func(s *RunningSpinner) { s.Stop() }, "○ Installing  stopped"},
		{"Stop with a hint", NewSpinner("Installing").WithHint("3 of 9"), func(s *RunningSpinner) { s.Stop() }, "○ Installing  3 of 9, stopped after 4.1s"},
		{"transient Success leaves nothing", NewSpinner("Checking").WithTransient(true), func(s *RunningSpinner) { s.Success() }, ""},
		{"transient Stop leaves nothing", NewSpinner("Checking").WithTransient(true), func(s *RunningSpinner) { s.Stop() }, ""},
		{"transient Fail stays", NewSpinner("Checking").WithTransient(true), func(s *RunningSpinner) { s.Fail() }, "✗ Checking  4.1s"},
		{"transient Warning stays", NewSpinner("Checking").WithTransient(true), func(s *RunningSpinner) { s.Warning() }, "▲ Checking  4.1s"},
		{"the first ending counts", NewSpinner("Installing"), func(s *RunningSpinner) {
			s.Fail()
			s.Success()
			s.Stop()
			s.Update("late")
			s.SetHint("late")
		}, "✗ Installing  4.1s"},
		{"updates before the end", NewSpinner("Connecting"), func(s *RunningSpinner) {
			s.Update("Authenticating as ", "ada")
			s.SetHint("eu-west-1")
			s.Success()
		}, "✓ Authenticating as ada  eu-west-1, 4.1s"},
		{"an empty hint removes it", NewSpinner("Connecting").WithHint("slow"), func(s *RunningSpinner) {
			s.SetHint("")
			s.Success()
		}, "✓ Connecting  4.1s"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := liveOutput(t, 60, 6)

				s := tt.cfg.WithOutput(out).Start()

				synctest.Sleep(4100 * time.Millisecond)
				tt.end(s)

				screenIs(t, vt, "after the ending", tt.want)

				if c := vt.Cursor(); !c.Visible {
					t.Errorf("cursor after the ending is hidden")
				}
			})
		})
	}
}

// The time shows from one second on, in the forms of the style guide.
func TestSpinnerElapsed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 40, 4)

		s := NewSpinner("Syncing").WithOutput(out).WithInterval(100 * time.Millisecond).Start()
		defer s.Stop()

		for _, step := range []struct {
			sleep time.Duration
			want  string
		}{
			{900 * time.Millisecond, "⠏ Syncing"},
			{100 * time.Millisecond, "⠋ Syncing  1.0s"},
			{2200 * time.Millisecond, "⠹ Syncing  3.2s"},
			{6800 * time.Millisecond, "⠋ Syncing  10s"},
			{62 * time.Second, "⠋ Syncing  1m 12s"},
			{63 * time.Minute, "⠋ Syncing  1h 4m"},
		} {
			synctest.Sleep(step.sleep)
			screenIs(t, vt, "after "+step.sleep.String(), step.want)
		}
	})

	for d, want := range map[time.Duration]string{
		850 * time.Millisecond:   "850ms",
		3290 * time.Millisecond:  "3.2s",
		9999 * time.Millisecond:  "9.9s",
		42900 * time.Millisecond: "42s",
		72 * time.Second:         "1m 12s",
		3840 * time.Second:       "1h 4m",
	} {
		if got := durationText(d); got != want {
			t.Errorf("durationText(%v) = %q; want %q", d, got, want)
		}
	}
}

func TestSpinnerRun(t *testing.T) {
	boom := errors.New("exit status 1")

	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 60, 8)
		build := NewSpinner("Building").WithOutput(out).WithSuccessText("Built 12 packages").WithFailText("Build failed")

		slow := func() error {
			synctest.Sleep(1500 * time.Millisecond)

			return nil
		}

		if err := build.Run(slow); err != nil {
			t.Errorf("Run(fn that returns nil) = %v; want nil", err)
		}

		if err := build.Run(func() error { return boom }); !errors.Is(err, boom) {
			t.Errorf("Run(fn that fails) = %v; want its error", err)
		}

		if err := build.Run(nil); err != nil {
			t.Errorf("Run(nil) = %v; want nil", err)
		}

		// Run does not print the error, and a panic goes on after the
		// failure line.
		func() {
			defer func() {
				if r := recover(); r != "kaboom" {
					t.Errorf("recovered %v; want the panic of fn", r)
				}
			}()

			_ = build.Run(func() error { panic("kaboom") })
		}()

		screenIs(t, vt, "after four runs", "✓ Built 12 packages  1.5s\n✗ Build failed\n✓ Built 12 packages\n✗ Build failed")

		if c := vt.Cursor(); !c.Visible {
			t.Errorf("cursor after a panic in Run is hidden")
		}
	})
}

func TestSpinnerContext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 60, 8)
		wait := NewSpinner("Waiting for the database").WithOutput(out)

		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()

		err := wait.RunContext(ctx, func(ctx context.Context) error {
			<-ctx.Done()

			return ctx.Err()
		})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("RunContext past its deadline = %v; want context.DeadlineExceeded", err)
		}

		canceled, stop := context.WithCancel(t.Context())
		s := wait.StartContext(canceled)

		synctest.Sleep(2 * time.Second)
		stop()
		synctest.Wait()

		// The handle of a spinner that the context ended does nothing more.
		s.Success("too late")

		// RunContext waits for its function also when the context is done
		// first, and the line does not change with what the function returns.
		done, stopDone := context.WithCancel(t.Context())
		stopDone()

		if err := wait.RunContext(done, func(context.Context) error { return nil }); err != nil {
			t.Errorf("RunContext(done context, fn that returns nil) = %v; want nil", err)
		}

		// A context that outlives the spinner changes nothing later.
		live, stopLive := context.WithCancel(t.Context())
		wait.StartContext(live).Success("Connected")
		stopLive()

		if err := wait.RunContext(nil, nil); err != nil { //nolint:staticcheck // a nil context must not panic
			t.Errorf("RunContext(nil, nil) = %v; want nil", err)
		}

		screenIs(t, vt, "after the contexts ended", strings.Join([]string{
			"▲ Waiting for the database  timed out",
			"▲ Waiting for the database  canceled",
			"▲ Waiting for the database  canceled",
			"✓ Connected",
			"✓ Waiting for the database",
		}, "\n"))
	})
}

// A signal ends the spinner with the interrupted line. The screen runs the
// callback of the region and closes what is left.
// gateWriter holds back the write that contains gate until release is
// closed, and says on entered that a write is waiting.
type gateWriter struct {
	buf     bytes.Buffer
	gate    string
	entered chan struct{}
	release chan struct{}
}

func (w *gateWriter) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte(w.gate)) {
		close(w.entered)
		<-w.release
	}

	return w.buf.Write(p)
}

// An ending that a goroutine of the spinner started is out before a verb of
// the handle returns: whoever comes second waits for the final line.
func TestSpinnerEndingWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := &gateWriter{gate: "canceled", entered: make(chan struct{}), release: make(chan struct{})}
		ctx, cancel := context.WithCancel(t.Context())

		s := NewSpinner("Waiting for the database").WithOutput(pinned(w)).StartContext(ctx)

		// The watcher of the context ends the line and is held in the
		// write of its final line.
		cancel()
		<-w.entered

		stopped := make(chan struct{})

		go func() {
			s.Stop()
			close(stopped)
		}()

		synctest.Wait()

		select {
		case <-stopped:
			t.Error("Stop returned while the final line of the context was still being written")
		default:
		}

		close(w.release)
		<-stopped

		if got, want := w.buf.String(), "○ Waiting for the database\n▲ Waiting for the database  canceled\n"; got != want {
			t.Errorf("output = %q; want %q", got, want)
		}
	})
}

func TestSpinnerInterrupted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 60, 6)

		first := NewSpinner("Uploading").WithOutput(out).Start()
		second := NewSpinner("Indexing").WithOutput(out).WithTransient(true).Start()

		synctest.Sleep(2 * time.Second)

		// What the screen does when SIGINT arrives, without the signal.
		first.line.finish(endInterrupted, nil)
		second.line.finish(endInterrupted, nil)

		first.Success()
		second.Stop()

		screenIs(t, vt, "after the interrupt", "▲ Uploading  interrupted\n▲ Indexing  interrupted")
	})

	// The region asks the screen for the callback.
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 60, 6)

		s := NewSpinner("Uploading").WithOutput(out).Start()

		synctest.Sleep(1360 * time.Millisecond)
		screen.Restore()
		synctest.Wait()

		// Restore closes the region with what it showed. The handle still
		// ends, and its goroutine is gone.
		s.Stop()
		screenIs(t, vt, "after the screen closed the region", "⠧ Uploading  1.3s")
	})
}

func TestSpinnerStack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 60, 10)

		pull := NewSpinner("Pulling postgres:17").WithOutput(out).Start()
		build := NewSpinner("Building api").WithOutput(out).Start()
		wait := NewSpinner("Waiting for worker").WithOutput(out).WithHint("queued").Start()

		// The three tick at the same time, and the screen draws the second
		// and the third refresh with its next frame.
		synctest.Sleep(1360*time.Millisecond + screen.DefaultFrameInterval)
		screenIs(t, vt, "with three spinners", "⠧ Pulling postgres:17  1.3s\n⠧ Building api  1.3s\n⠧ Waiting for worker  queued, 1.3s")

		// Output of other code appears above the spinners, on both streams.
		out.Println("Using the cache of yesterday")
		Warning.WithOutput(out).Println("The registry is slow")
		fmt.Fprintln(build, "compiled 12 packages")

		// Each collapses where it stands.
		build.Success("Built api")
		synctest.Sleep(700 * time.Millisecond)

		screenIs(t, vt, "after the middle one ended", strings.Join([]string{
			"Using the cache of yesterday",
			"▲ The registry is slow",
			"compiled 12 packages",
			"✓ Built api  1.3s",
			"⠴ Pulling postgres:17  2.0s",
			"⠴ Waiting for worker  queued, 2.0s",
		}, "\n"))

		pull.Success("Pulled postgres:17")
		wait.Stop()

		screenIs(t, vt, "at the end", strings.Join([]string{
			"Using the cache of yesterday",
			"▲ The registry is slow",
			"compiled 12 packages",
			"✓ Built api  1.3s",
			"✓ Pulled postgres:17  2.0s",
			"○ Waiting for worker  queued, stopped after 2.0s",
		}, "\n"))
	})
}

func TestSpinnerTail(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 40, 16)

		s := NewSpinner("Installing").WithOutput(out).WithTail(3).WithTimer(false).Start()

		for i := range 14 {
			fmt.Fprintf(s, "fetch package %d\r\n", i+1)
		}

		fmt.Fprint(s, "a line that is not finished and much too long for the terminal")
		synctest.Sleep(braille.unicode.interval)

		// The unfinished line shows as the newest one.
		screenIs(t, vt, "while it runs", "⠙ Installing\n    fetch package 13\n    fetch package 14\n    a line that is not finished and muc…")

		fmt.Fprint(s, " yet\nlinking\twith a tab\n")
		synctest.Sleep(braille.unicode.interval)

		screenIs(t, vt, "with a long line", strings.Join([]string{
			"⠹ Installing",
			"    fetch package 14",
			"    a line that is not finished and muc…",
			"    linking with a tab",
		}, "\n"))

		// A failure keeps the last 10 lines, whatever number was showing.
		s.Fail()

		want := []string{"✗ Installing"}
		for i := 7; i < 15; i++ {
			want = append(want, fmt.Sprintf("    fetch package %d", i))
		}

		// A line that is too long wraps under its indent.
		want = append(want, "    a line that is not finished and much", "    too long for the terminal yet", "    linking with a tab")
		screenIs(t, vt, "after the failure", strings.Join(want, "\n"))
	})

	// The tail goes when the spinner succeeds.
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 40, 8)

		s := NewSpinner("Installing").WithOutput(out).WithTail(3).WithTail(-1).WithTail(2).Start()
		fmt.Fprintln(s, "one\ntwo\nthree")
		synctest.Sleep(braille.unicode.interval)
		screenIs(t, vt, "while it runs", "⠙ Installing\n    two\n    three")

		s.Success()
		screenIs(t, vt, "after the success", "✓ Installing")
	})
}

// A live line never wraps: the hint goes first, then the text is cut.
func TestSpinnerFitsTheTerminal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 40, 6)

		s := NewSpinner("Installing the dependencies").WithOutput(out).WithHint("214 packages").Start()
		defer s.Stop()

		// Text and hint take 41 of the 38 columns behind the mark.
		synctest.Sleep(braille.unicode.interval)
		screenIs(t, vt, "at 40 columns", "⠙ Installing the dependencies")

		vt.Resize(60, 6)
		synctest.Sleep(braille.unicode.interval)
		lastLineIs(t, vt, "at 60 columns", "⠹ Installing the dependencies  214 packages")

		// The line that was drawn for 60 columns takes two rows at 22, so
		// the screen leaves it and draws below. What counts is the new line.
		vt.Resize(22, 6)
		synctest.Sleep(braille.unicode.interval)
		lastLineIs(t, vt, "at 22 columns", "⠸ Installing the depe…")

		// A pinned layout width below the terminal still limits the line.
		pinnedOut := out.WithWidth(20)
		short := NewSpinner("Compiling the whole workspace").WithOutput(pinnedOut).Start()

		defer short.Stop()

		// Both spinners tick at the same time, and the screen draws the
		// second refresh with its next frame.
		synctest.Sleep(braille.unicode.interval + screen.DefaultFrameInterval)

		lastLineIs(t, vt, "with a layout width of 20", "⠙ Compiling the who…")
	})

	// At 40 columns with wide characters: the hint goes when the text
	// alone still fits, and the text is cut on a cell boundary.
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 40, 4)

		fits := NewSpinner("依存関係をインストールしています").WithOutput(out).WithHint("214 個").Start()
		defer fits.Stop()

		cut := NewSpinner("プロジェクトの依存関係をすべてインストールしています").WithOutput(out).WithHint("214 個").Start()
		defer cut.Stop()

		synctest.Sleep(braille.unicode.interval + screen.DefaultFrameInterval)
		screenIs(t, vt, "at 40 columns", "⠙ 依存関係をインストールしています\n⠙ プロジェクトの依存関係をすべてインス…")
	})
}

func TestSpinnerOptions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 40, 4)

		frames := []string{"a", "b", "c"}
		s := NewSpinner("Working").WithOutput(out.WithColorLevel(color.Level16)).
			WithFrames(frames, []string{"|", "/"}).
			WithInterval(time.Second).WithInterval(-1).WithInterval(50 * time.Millisecond).
			WithTone(ToneWarning).WithTimer(false).
			Start()

		defer s.Stop()

		// The spinner holds its own copy of the frames.
		frames[0] = "X"

		seen := make([]string, 0, 4)

		for range 4 {
			synctest.Wait()

			seen = append(seen, vt.StyledScreen())

			synctest.Sleep(50 * time.Millisecond)
		}

		want := "‹fg=yellow bold›a‹› Working|‹fg=yellow bold›b‹› Working|‹fg=yellow bold›c‹› Working|‹fg=yellow bold›a‹› Working"
		if got := strings.Join(seen, "|"); got != want {
			t.Errorf("frames at 50ms = %q; want %q", got, want)
		}
	})
}

// A static output prints the start line and the final line, and nothing in
// between.
func TestSpinnerStatic(t *testing.T) {
	snapshot(t, "static", func(out *Output) {
		synctest.Test(t, func(*testing.T) {
			s := NewSpinner("Installing dependencies").WithOutput(out).WithTail(2).Start()

			s.Update("Linking")
			fmt.Fprintln(s, "resolve acme/api\nfetch 214 packages\nlink")
			synctest.Sleep(4100 * time.Millisecond)
			s.Success("Installed 214 packages")

			failing := NewSpinner("Running the migrations").WithOutput(out).WithTail(1).Start()
			fmt.Fprintln(failing, "apply 0041\napply 0042: relation \"orders\" does not exist")
			failing.Fail()

			NewSpinner("Checking for updates").WithOutput(out).WithTransient(true).Start().Success()
			NewSpinner("Waiting").WithOutput(out).Start().Stop()

			plain := NewSpinner("Compiling").WithOutput(out).Start()
			fmt.Fprintln(plain, "main.go:12: unused variable")
			plain.Warning("Compiled with 1 warning")
		})
	})
}

// Every ending leaves no goroutine behind, which the leak check of the
// package verifies, and Stop returns when the animation has stopped.
func TestSpinnerLeavesNoGoroutine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, _ := liveOutput(t, 40, 6)

		for _, end := range []func(*RunningSpinner){
			(*RunningSpinner).Stop,
			func(s *RunningSpinner) { s.Success() },
			func(s *RunningSpinner) { s.Fail() },
			func(s *RunningSpinner) { s.Warning() },
		} {
			s := NewSpinner("Working").WithOutput(out).Start()

			synctest.Sleep(300 * time.Millisecond)
			end(s)

			select {
			case <-s.line.gone:
			default:
				t.Errorf("the animation goroutine still runs after the ending returned")
			}
		}
	})
}

func TestSpinnerQuiet(t *testing.T) {
	var buf bytes.Buffer

	out := pinned(&buf).WithQuiet(true)
	ran := false

	err := NewSpinner("Building").WithOutput(out).Run(func() error {
		ran = true

		return nil
	})
	if err != nil || !ran {
		t.Errorf("Run on a quiet output = %v, ran %t; want nil and the function called", err, ran)
	}

	s := NewSpinner("Building").WithOutput(out).WithTail(2).Start()
	fmt.Fprintln(s, "log line")
	s.Fail()

	if buf.Len() != 0 {
		t.Errorf("a quiet output got %q from spinners; want nothing", buf.String())
	}
}

// A live line that does not fit drops its hint first and cuts its text
// only when the text alone is too wide.
func TestFitLive(t *testing.T) {
	c := Canvas{}

	tests := []struct {
		text, hint string
		room       int
		want       string
	}{
		{"Installing", "3.2s", 0, "Installing  3.2s"},
		{"Installing", "", 0, "Installing"},
		{"Installing", "3.2s", 17, "Installing  3.2s"},
		{"Installing", "3.2s", 16, "Installing  3.2s"},
		{"Installing", "3.2s", 15, "Installing"},
		{"Installing", "3.2s", 11, "Installing"},
		{"Installing", "3.2s", 10, "Installing"},
		{"Installing", "3.2s", 9, "Installi…"},
		{"Installing", "", 9, "Installi…"},
		{"Installing", "3.2s", 1, "…"},
		{"Up", "a long hint", 15, "Up  a long hint"},
		{"Up", "a long hint", 14, "Up"},
		{"日本語テキスト", "1.2s", 20, "日本語テキスト  1.2s"},
		{"日本語テキスト", "1.2s", 19, "日本語テキスト"},
		{"日本語テキスト", "1.2s", 14, "日本語テキスト"},
		{"日本語テキスト", "1.2s", 13, "日本語テキス…"},
		{"日本語テキスト", "1.2s", 12, "日本語テキ…"},
		{"Build 日本", "日本語", 18, "Build 日本  日本語"},
		{"Build 日本", "日本語", 17, "Build 日本"},
		{"Build 日本", "日本語", 10, "Build 日本"},
		{"Build 日本", "日本語", 9, "Build 日…"},
	}

	for _, tt := range tests {
		got := fitLive(c, tt.text, tt.hint, tt.room)
		if got != tt.want {
			t.Errorf("fitLive(%q, %q, %d) = %q; want %q", tt.text, tt.hint, tt.room, got, tt.want)
		}

		if w := c.Cells(got); tt.room > 0 && w > tt.room {
			t.Errorf("fitLive(%q, %q, %d) is %d cells wide; want at most %d", tt.text, tt.hint, tt.room, w, tt.room)
		}
	}
}

// Every text a caller hands to a spinner is cleaned: no control character
// or escape sequence of it reaches the terminal.
func TestSpinnerCleansCallerText(t *testing.T) {
	// run starts a spinner of s, lets it turn, calls during and ends it
	// with end.
	run := func(s Spinner, during func(rs *RunningSpinner), end func(rs *RunningSpinner)) {
		rs := s.Start()

		synctest.Sleep(300 * time.Millisecond)

		if during != nil {
			during(rs)
			synctest.Sleep(300 * time.Millisecond)
		}

		end(rs)
	}

	stop := (*RunningSpinner).Stop
	fail := func(rs *RunningSpinner) { rs.Fail() }

	checkCleaned(t, []cleanCase{
		{"text", true, func(out *Output, h string) { run(NewSpinner(h).WithOutput(out), nil, stop) }},
		{"hint", true, func(out *Output, h string) { run(NewSpinner("Work").WithHint(h).WithOutput(out), nil, stop) }},
		{"frames", true, func(out *Output, h string) {
			run(NewSpinner("Work").WithFrames([]string{h, "x"}, []string{h, "x"}).WithOutput(out), nil, stop)
		}},
		{"Update", true, func(out *Output, h string) {
			run(NewSpinner("Work").WithOutput(out), func(rs *RunningSpinner) { rs.Update(h) }, stop)
		}},
		{"SetHint", true, func(out *Output, h string) {
			run(NewSpinner("Work").WithOutput(out), func(rs *RunningSpinner) { rs.SetHint(h) }, stop)
		}},
		{"Write", false, func(out *Output, h string) {
			run(NewSpinner("Work").WithOutput(out), func(rs *RunningSpinner) { fmt.Fprintln(rs, h) }, stop)
		}},
		{"Write unfinished", false, func(out *Output, h string) {
			run(NewSpinner("Work").WithOutput(out), func(rs *RunningSpinner) { fmt.Fprint(rs, h) }, stop)
		}},
		{"Write with a tail", false, func(out *Output, h string) {
			run(NewSpinner("Work").WithTail(3).WithOutput(out), func(rs *RunningSpinner) { fmt.Fprintln(rs, h) }, fail)
		}},
		{"Write unfinished with a tail", false, func(out *Output, h string) {
			run(NewSpinner("Work").WithTail(3).WithOutput(out), func(rs *RunningSpinner) { fmt.Fprint(rs, h) }, fail)
		}},
		{"Success", true, func(out *Output, h string) {
			run(NewSpinner("Work").WithOutput(out), nil, func(rs *RunningSpinner) { rs.Success(h) })
		}},
		{"Fail", true, func(out *Output, h string) {
			run(NewSpinner("Work").WithOutput(out), nil, func(rs *RunningSpinner) { rs.Fail(h) })
		}},
		{"Warning", true, func(out *Output, h string) {
			run(NewSpinner("Work").WithOutput(out), nil, func(rs *RunningSpinner) { rs.Warning(h) })
		}},
		{"success text", true, func(out *Output, h string) {
			run(NewSpinner("Work").WithSuccessText(h).WithOutput(out), nil, func(rs *RunningSpinner) { rs.Success() })
		}},
		{"fail text", true, func(out *Output, h string) { run(NewSpinner("Work").WithFailText(h).WithOutput(out), nil, fail) }},
	})
}

// A carriage return in the output of a command starts a new version of
// its line, as on a terminal: the tail shows the newest, also while the
// line is not finished.
func TestSpinnerTailVersions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 40, 8)

		s := NewSpinner("Downloading").WithTail(2).WithTimer(false).WithOutput(out).Start()

		fmt.Fprint(s, "fetch index\r\n")
		fmt.Fprint(s, "  10% of 4 MB\r")
		fmt.Fprint(s, "  50% of 4 MB\r")
		synctest.Sleep(braille.unicode.interval)

		screenIs(t, vt, "while the line is redrawn", "⠙ Downloading\n    fetch index\n      50% of 4 MB")

		fmt.Fprint(s, " 100% of 4 MB\n")
		s.Fail()

		screenIs(t, vt, "after the failure", "✗ Downloading\n    fetch index\n     100% of 4 MB")
	})

	// An unfinished line does not grow without bound.
	synctest.Test(t, func(t *testing.T) {
		out, _ := liveOutput(t, 40, 8)

		s := NewSpinner("Downloading").WithTail(2).WithOutput(out).Start()
		defer s.Stop()

		chunk := strings.Repeat("x", 4096)
		for range 40 {
			fmt.Fprint(s, chunk)
		}

		s.line.mu.Lock()
		partial, lines := len(s.line.partial), len(s.line.tail)
		s.line.mu.Unlock()

		if partial > maxPartial || lines == 0 {
			t.Errorf("after 160 KiB without a line break: unfinished line of %d bytes, %d lines; want at most %d bytes and a line", partial, lines, maxPartial)
		}
	})
}

// A spinner without a tail prints what is written to it above itself,
// cleaned and in whole lines.
func TestSpinnerWriteAbove(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 40, 8)

		out.Println("line one")
		out.Println("line two")

		s := NewSpinner("Work").WithTimer(false).WithOutput(out).Start()
		fmt.Fprint(s, "\x1b[1A\x1b[2Kprogress 10%\r\x1b[1A\x1b[2Kgone\n")
		fmt.Fprint(s, "half")
		synctest.Sleep(braille.unicode.interval)

		screenIs(t, vt, "after the writes", "line one\nline two\ngone\n⠙ Work")

		s.Stop()
		screenIs(t, vt, "after Stop", "line one\nline two\ngone\nhalf\n○ Work  stopped")
	})
}

// The final line is laid out for the terminal as it is when the line ends.
func TestSpinnerFinalAfterResize(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 80, 8)

		s := NewSpinner("Verifying signatures of everything").WithHint("gpg").WithTimer(false).WithOutput(out).Start()

		synctest.Sleep(braille.unicode.interval)

		vt.Resize(30, 8)
		synctest.Sleep(time.Second)

		s.Fail()

		lastLineIs(t, vt, "after the resize", "  everything  gpg")
	})
}

// At three and four columns a live line drops its tail instead of
// wrapping it, and at two only the mark is left.
func TestSpinnerNarrowTail(t *testing.T) {
	for _, tt := range []struct {
		cols int
		want string
	}{
		{2, "⠙"},
		{3, "⠙ …"},
		{4, "⠙ W…"},
		{5, "⠙ Wo…\n    …"},
	} {
		t.Run(fmt.Sprint(tt.cols), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := liveOutput(t, tt.cols, 6)

				s := NewSpinner("Working").WithTail(1).WithTimer(false).WithOutput(out).Start()
				defer s.Stop()

				fmt.Fprintln(s, "compile")
				synctest.Sleep(braille.unicode.interval)

				screenIs(t, vt, fmt.Sprintf("at %d columns", tt.cols), tt.want)
			})
		})
	}
}

// The start line on a static output is printed whole, as one line, also
// where the width is pinned.
func TestSpinnerStaticStartLine(t *testing.T) {
	var b bytes.Buffer

	out := variantOutput(&b, vttest.Variant{Width: 30})

	s := NewSpinner("Installing dependencies for the whole wide world").WithTimer(false).WithOutput(out).Start()
	s.Success()

	want := "○ Installing dependencies for the whole wide world\n✓ Installing dependencies for\n  the whole wide world\n"
	if got := b.String(); got != want {
		t.Errorf("static output = %q; want %q", got, want)
	}
}

// A failure keeps the last 10 lines of a tail that shows more.
func TestSpinnerFailKeepsTen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 40, 30)

		s := NewSpinner("Testing").WithTail(15).WithTimer(false).WithOutput(out).Start()

		for i := range 20 {
			fmt.Fprintf(s, "case %d\n", i+1)
		}

		s.Fail()

		want := []string{"✗ Testing"}
		for i := 11; i <= 20; i++ {
			want = append(want, fmt.Sprintf("    case %d", i))
		}

		screenIs(t, vt, "after the failure", strings.Join(want, "\n"))
	})
}

// An ending returns only when the animation goroutine has returned, also
// while another live line keeps the screen busy.
func TestSpinnerEndingWaitsForAnimation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, _ := liveOutput(t, 40, 6)

		other := NewSpinner("Other").WithOutput(out).Start()
		defer other.Stop()

		s := NewSpinner("Working").WithOutput(out).Start()

		synctest.Sleep(300 * time.Millisecond)
		s.Stop()

		select {
		case <-s.line.gone:
		default:
			t.Errorf("the animation goroutine still runs after Stop returned")
		}
	})
}

// A context that ends while the function returns nil decides the line.
func TestSpinnerContextWins(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 60, 4)

		ctx, cancel := context.WithCancel(t.Context())

		err := NewSpinner("Waiting").WithTimer(false).WithOutput(out).RunContext(ctx, func(context.Context) error {
			cancel()

			return nil
		})
		if err != nil {
			t.Errorf("RunContext(fn that cancels and returns nil) = %v; want nil", err)
		}

		screenIs(t, vt, "after RunContext", "▲ Waiting  canceled")
	})
}

// Run returns ErrInterrupted when a signal ended the spinner and its
// function returned nil, and what the function returned otherwise.
func TestSpinnerRunInterrupted(t *testing.T) {
	boom := errors.New("upload failed")

	for _, tt := range []struct {
		name    string
		returns error
		want    error
	}{
		{"nil", nil, ErrInterrupted},
		{"an error", boom, boom},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := liveOutput(t, 60, 4)

				rs := NewSpinner("Uploading").WithTimer(false).WithOutput(out).Start()

				// What the screen does when SIGINT arrives while fn runs.
				err := rs.run(func() error {
					rs.line.interrupted()

					return tt.returns
				})
				if !errors.Is(err, tt.want) {
					t.Errorf("run(fn that returns %v) after an interrupt = %v; want %v", tt.returns, err, tt.want)
				}

				screenIs(t, vt, "after the interrupt", "▲ Uploading  interrupted")
			})
		})
	}
}
