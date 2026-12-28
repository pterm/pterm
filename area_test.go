package pterm

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"runtime/pprof"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/pterm/pterm/internal/screen"
	"github.com/pterm/pterm/internal/vttest"
)

func TestAreaUpdate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 40, 12)

		out.Println("Watching 3 services")

		area := NewArea().WithOutput(out).Start()
		defer area.Stop()

		screenIs(t, vt, "before the first update", "Watching 3 services")

		rows := [][]string{{"Service", "Status"}, {"api", "running"}, {"worker", "starting"}}
		area.Update(NewTable(rows).WithHeader(true), "updated 14:03:12")
		synctest.Sleep(screen.DefaultFrameInterval)
		screenIs(t, vt, "after the first update", strings.Join([]string{
			"Watching 3 services",
			"SERVICE   STATUS",
			"──────────────────",
			"api       running",
			"worker    starting",
			"updated 14:03:12",
		}, "\n"))

		// Other output appears above the area.
		Warning.WithOutput(out).Println("worker is slow to start")

		rows[2][1] = "running"
		area.Update(NewTable(rows).WithHeader(true), fmt.Sprintf("updated %d:%02d:%02d", 14, 3, 13))
		synctest.Sleep(screen.DefaultFrameInterval)
		screenIs(t, vt, "after the second update", strings.Join([]string{
			"Watching 3 services",
			"▲ worker is slow to start",
			"SERVICE   STATUS",
			"─────────────────",
			"api       running",
			"worker    running",
			"updated 14:03:13",
		}, "\n"))

		area.Update()
		synctest.Sleep(screen.DefaultFrameInterval)
		screenIs(t, vt, "after an empty update", "Watching 3 services\n▲ worker is slow to start")

		area.Update("All services are up")
		synctest.Sleep(screen.DefaultFrameInterval)
		area.Stop()
		area.Update("too late")
		area.Stop()

		screenIs(t, vt, "after Stop", "Watching 3 services\n▲ worker is slow to start\nAll services are up")

		if c := vt.Cursor(); !c.Visible {
			t.Errorf("cursor after Stop is hidden")
		}
	})
}

func TestAreaContent(t *testing.T) {
	tests := []struct {
		name    string
		cfg     Area
		content []any
		want    string
	}{
		{"each operand on a line", NewArea(), []any{"one", 2, "three\nfour"}, "one\n2\nthree\nfour"},
		{"long text wraps", NewArea(), []any{"The cache warms up while the first requests come in"}, "The cache warms up while the first\nrequests come in"},
		{"styles and controls are cleaned", NewArea(), []any{"\x1b[1mbold\x1b[0m\ttab\x07"}, "bold    tab"},
		{"a Viewer gets the width", NewArea(), []any{widthViewer{}}, "[40]"},
		{"a printer that is no content", NewArea(), []any{NewSpinner("x")}, "%!v(pterm.Spinner is not a Viewer)"},
		{"a nil pointer to a Viewer", NewArea(), []any{(*Table)(nil)}, "<nil>"},
		{"a View that panics", NewArea(), []any{panicViewer{}, "next"}, "%!v(PANIC=View method: boom)\nnext"},
		{"centered as a block", NewArea().WithCenter(true), []any{"Requests   1,284", "Errors   0.02%"}, "            Requests   1,284\n            Errors   0.02%"},
		{"wide characters", NewArea().WithCenter(true), []any{"日本語のサービス"}, "            日本語のサービス"},
		{"the zero Area", Area{}, []any{"plain"}, "plain"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := liveOutput(t, 40, 8)

				area := tt.cfg.WithOutput(out).Start()
				area.Update(tt.content...)
				synctest.Sleep(screen.DefaultFrameInterval)

				screenIs(t, vt, "while it runs", tt.want)

				area.Stop()
				screenIs(t, vt, "after Stop", tt.want)
			})
		})
	}
}

// Viewers are rendered again for a new width, text is wrapped again, and
// content taller than the terminal shows its first lines while it runs
// and all of them when the area stops.
func TestAreaResize(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 40, 8)

		area := NewArea().WithOutput(out).Start()
		defer area.Stop()

		area.Update(widthViewer{})
		synctest.Sleep(screen.DefaultFrameInterval)
		screenIs(t, vt, "at 40 columns", "[40]")

		// A terminal tells the screen when it was resized. The virtual one
		// does not, so output that brings the next frame stands in.
		vt.Resize(60, 8)
		out.Println("Resized")
		synctest.Sleep(screen.DefaultFrameInterval)
		screenIs(t, vt, "at 60 columns", "Resized\n[60]")

		// A pinned layout width below the terminal still limits the view.
		pinnedArea := NewArea().WithOutput(out.WithWidth(30)).Start()
		pinnedArea.Update(widthViewer{})
		synctest.Sleep(screen.DefaultFrameInterval)
		lastLineIs(t, vt, "with a layout width of 30", "[30]")
		pinnedArea.Stop()
	})

	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 40, 4)

		area := NewArea().WithOutput(out).Start()

		lines := make([]any, 10)
		for i := range lines {
			lines[i] = fmt.Sprint("line ", i+1)
		}

		area.Update(lines...)
		synctest.Sleep(screen.DefaultFrameInterval)
		screenIs(t, vt, "taller than the terminal", "line 1\nline 2\nline 3\n… 7 more")

		area.Stop()

		if got := vt.Scrollback() + "\n" + vt.Screen(); !strings.Contains(got, "line 1\nline 2") || !strings.HasSuffix(got, "line 9\nline 10") {
			t.Errorf("after Stop the terminal holds:\n%s\nwant all 10 lines", got)
		}
	})
}

func TestAreaTransient(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 40, 6)

		out.Println("Starting")

		area := NewArea().WithTransient(true).WithOutput(out).Start()
		area.Update("Waiting for the first request")
		synctest.Sleep(screen.DefaultFrameInterval)
		screenIs(t, vt, "while it runs", "Starting\nWaiting for the first request")

		area.Stop()
		screenIs(t, vt, "after Stop", "Starting")
	})
}

func TestAreaFullscreen(t *testing.T) {
	for _, center := range []bool{false, true} {
		t.Run(fmt.Sprint("center ", center), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := liveOutput(t, 30, 7)

				out.Println("$ acme top")

				area := NewArea().WithFullscreen(true).WithCenter(center).WithOutput(out).Start()
				area.Update("CPU   42%", "Memory   1.2 GB")
				synctest.Sleep(screen.DefaultFrameInterval)

				want := "CPU   42%\nMemory   1.2 GB"
				if center {
					want = "\n\n       CPU   42%\n       Memory   1.2 GB"
				}

				screenIs(t, vt, "on the alternate screen", want)

				area.Stop()
				screenIs(t, vt, "after Stop", "$ acme top")

				if got := vt.Output(); !strings.Contains(got, "\x1b[?1049h") || strings.LastIndex(got, "\x1b[?1049l") < strings.LastIndex(got, "\x1b[?1049h") {
					t.Errorf("output %q does not enter and leave the alternate screen", got)
				}

				if c := vt.Cursor(); !c.Visible || c.Y != 1 {
					t.Errorf("cursor after Stop = %v; want 0,1 visible", c)
				}
			})
		})
	}
}

// Every way an area can end leaves the terminal as it was: the screen
// closing the region, a context, a panic that a deferred Stop sees. A real
// signal is in TestLiveSignal.
func TestAreaEndings(t *testing.T) {
	tests := []struct {
		name       string
		fullscreen bool
		end        func(t *testing.T, ra *RunningArea, cancel context.CancelFunc)
		want       string
	}{
		{"Restore", false, func(*testing.T, *RunningArea, context.CancelFunc) { screen.Restore() }, "$ acme top\nCPU   42%"},
		{"Restore fullscreen", true, func(*testing.T, *RunningArea, context.CancelFunc) { screen.Restore() }, "$ acme top"},
		{"context", false, func(_ *testing.T, _ *RunningArea, cancel context.CancelFunc) { cancel() }, "$ acme top\nCPU   42%"},
		{"context fullscreen", true, func(_ *testing.T, _ *RunningArea, cancel context.CancelFunc) { cancel() }, "$ acme top"},
		{"panic", false, func(t *testing.T, ra *RunningArea, _ context.CancelFunc) {
			defer func() {
				if r := recover(); r != "kaboom" {
					t.Errorf("recovered %v; want the panic", r)
				}
			}()

			defer ra.Stop()

			panic("kaboom")
		}, "$ acme top\nCPU   42%"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := liveOutput(t, 30, 6)

				out.Println("$ acme top")

				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()

				area := NewArea().WithFullscreen(tt.fullscreen).WithOutput(out).StartContext(ctx)
				area.Update("CPU   42%")
				synctest.Sleep(screen.DefaultFrameInterval)
				synctest.Wait()

				tt.end(t, area, cancel)
				synctest.Wait()

				screenIs(t, vt, "after the ending", tt.want)

				// The handle still stops, and nothing is left running.
				area.Stop()

				if c := vt.Cursor(); !c.Visible {
					t.Errorf("cursor after the ending is hidden")
				}

				if tt.fullscreen && !strings.Contains(vt.Output(), "\x1b[?1049l") {
					t.Errorf("output %q never leaves the alternate screen", vt.Output())
				}
			})
		})
	}

	// A context that is done already stops the area at once.
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 30, 6)

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		area := NewArea().WithOutput(out).StartContext(ctx)
		area.Update("too late")

		NewArea().WithOutput(out).StartContext(nil).Stop() //nolint:staticcheck // a nil context must not panic

		screenIs(t, vt, "after a done context", "")
	})
}

// A static output prints the last content once, when the area stops.
func TestAreaStatic(t *testing.T) {
	snapshot(t, "static", func(out *Output) {
		area := NewArea().WithOutput(out).Start()

		for i := range 3 {
			area.Update(NewTable([][]string{{"Requests", fmt.Sprint(1280 + i)}, {"Errors", "0.02%"}}), fmt.Sprintf("refresh %d of 3", i+1))
		}

		area.Stop()

		transient := NewArea().WithTransient(true).WithOutput(out).Start()
		transient.Update("Waiting for the first request")
		transient.Stop()

		full := NewArea().WithFullscreen(true).WithCenter(true).WithOutput(out).Start()
		full.Update("CPU   42%", "Memory   1.2 GB")
		full.Stop()
	})
}

// Every ending leaves no goroutine behind, which the leak check of the
// package verifies, and Stop returns when the region is closed.
func TestAreaLeavesNoGoroutine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, _ := liveOutput(t, 40, 6)

		area := NewArea().WithFullscreen(true).WithOutput(out).Start()
		area.Update("CPU   42%")
		synctest.Sleep(screen.DefaultFrameInterval)
		synctest.Sleep(time.Second)
		area.Stop()

		select {
		case <-area.area.region.Done():
		default:
			t.Errorf("the region of the area is open after Stop")
		}
	})
}

// A fullscreen area beside other live printers and other output: what the
// main screen gets meanwhile waits until the area stops, and nothing of it
// is lost, also when it comes from another output on the same terminal.
func TestAreaFullscreenBesideOthers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 40, 8)

		// A second output on the same terminal, as standard error is.
		other := pinned(vt).WithWidth(0).WithMode(ModeInteractive).WithSignalReraise(false)

		out.Println("before")

		spinner := NewSpinner("Working").WithTimer(false).WithOutput(out).Start()

		synctest.Sleep(300 * time.Millisecond)

		area := NewArea().WithFullscreen(true).WithOutput(out).Start()
		area.Update("dashboard")
		synctest.Sleep(screen.DefaultFrameInterval)

		screenIs(t, vt, "with the area open", "dashboard")

		spinner.Success("Worked")
		Info.WithOutput(other).Println("Cache warmed")
		out.Println("plain line")
		synctest.Sleep(300 * time.Millisecond)

		screenIs(t, vt, "after the spinner ended and lines were printed", "dashboard")

		area.Stop()
		out.Println("after")

		screenIs(t, vt, "after the area stopped", "before\n✓ Worked\n● Cache warmed\nplain line\nafter")

		if c := vt.Cursor(); !c.Visible || c.X != 0 {
			t.Errorf("cursor after the area stopped = %v; want visible in column 0", c)
		}
	})
}

// Many areas one after the other start no more OS threads than a few.
func TestAreaThreads(t *testing.T) {
	threads := pprof.Lookup("threadcreate")
	before := threads.Count()

	synctest.Test(t, func(t *testing.T) {
		out, _ := liveOutput(t, 40, 6)

		for i := range 200 {
			area := NewArea().WithFullscreen(i%2 == 0).WithOutput(out).Start()
			area.Update("CPU   42%")
			synctest.Sleep(screen.DefaultFrameInterval)
			area.Stop()
		}
	})

	if grown := threads.Count() - before; grown > 20 {
		t.Errorf("200 areas created %d OS threads; want at most 20", grown)
	}
}

func TestAreaQuiet(t *testing.T) {
	var buf bytes.Buffer

	area := NewArea().WithOutput(pinned(&buf).WithQuiet(true)).Start()
	area.Update("content")
	area.Stop()

	if buf.Len() != 0 {
		t.Errorf("a quiet output got %q from an area; want nothing", buf.String())
	}
}

// panicTextViewer panics with its text when it is rendered.
type panicTextViewer struct{ text string }

func (p panicTextViewer) View(Canvas) string { panic(p.text) }

// Every text a caller hands to an area is cleaned: no control character or
// escape sequence of it reaches the terminal. A View that panics leaves a
// note with its panic value, cleaned as well.
func TestAreaCleansCallerText(t *testing.T) {
	run := func(out *Output, content ...any) {
		area := NewArea().WithOutput(out).Start()
		area.Update(content...)
		synctest.Sleep(screen.DefaultFrameInterval)
		area.Stop()
	}

	checkCleaned(t, []cleanCase{
		{"Update", false, func(out *Output, h string) { run(out, h) }},
		{"a value", false, func(out *Output, h string) { run(out, errors.New(h)) }},
		{"a panic of a View", false, func(out *Output, h string) { run(out, panicTextViewer{h}) }},
	})
}

// An Update after Stop changes nothing.
func TestAreaUpdateAfterStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, _ := liveOutput(t, 40, 6)

		area := NewArea().WithOutput(out).Start()
		area.Update("last")
		area.Stop()
		area.Update("too late")

		area.area.mu.Lock()
		content := area.area.content
		area.area.mu.Unlock()

		if len(content) != 1 || content[0] != "last" {
			t.Errorf("content after an Update past Stop = %q; want [last]", content)
		}
	})
}

// The last content is printed for the width the area had last, which a
// resize may have changed since the start.
func TestAreaFinalAfterResize(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 60, 8)

		area := NewArea().WithOutput(out).Start()
		area.Update("Deploy of acme/api reached every region of the fleet")
		synctest.Sleep(screen.DefaultFrameInterval)

		vt.Resize(30, 8)
		area.Update("Deploy of acme/api reached every region of the fleet")
		synctest.Sleep(time.Second)

		area.Stop()

		lastLineIs(t, vt, "after the resize", "every region of the fleet")
	})
}

func FuzzArea(f *testing.F) {
	f.Add("Requests   1,284", 40, false)
	f.Add("日本語のサービス\n\x1b[31mred\x1b[0m\ttab", 7, true)
	f.Add("\x1b]8;;http://x\x1b\\link\x1b]8;;\x1b\\ and a long line that wraps", 1, true)
	f.Add("a\x07b\rc\x1b[2J\u009bd\x00e", 12, false)

	f.Fuzz(func(t *testing.T, text string, cols int, center bool) {
		cols = min(max(cols, 1), 200)

		synctest.Test(t, func(t *testing.T) {
			// The terminal is wider than the layout, so a line that is too
			// long shows as one instead of wrapping.
			vt := vttest.NewTerminal(t, 260, 40)
			out := pinned(vt).WithWidth(cols).WithMode(ModeInteractive).WithSignalReraise(false)

			area := NewArea().WithCenter(center).WithOutput(out).Start()
			// A paragraph is a Viewer that keeps to the width it gets.
			area.Update(text, NewParagraph(text))
			synctest.Sleep(screen.DefaultFrameInterval)
			synctest.Wait()

			for line := range strings.SplitSeq(vt.Screen(), "\n") {
				// The screen counts the lines it cuts from a tall area on a
				// line of its own, which knows no layout width.
				if strings.HasPrefix(line, "… ") && strings.HasSuffix(line, " more") {
					continue
				}

				// A wide character takes two cells even at one column.
				if w := (Canvas{}).Cells(line); w > max(cols, 2) {
					t.Errorf("a line of %d cells at %d columns: %q", w, cols, line)
				}
			}

			area.Stop()

			if !vt.Cursor().Visible {
				t.Errorf("cursor hidden after Stop")
			}

			noInputControls(t, vt.Output(), text)
		})
	})
}

// The marker line of an area taller than the terminal keeps to a pinned
// width, like the lines above it.
func TestAreaMoreAtPinnedWidth(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 40, 4)

		area := NewArea().WithOutput(out.WithWidth(6)).Start()
		defer area.Stop()

		area.Update("a1", "a2", "a3", "a4", "a5", "a6", "a7", "a8", "a9", "a10", "a11", "a12", "a13")
		synctest.Sleep(screen.DefaultFrameInterval)
		screenIs(t, vt, "while it runs", "a1\na2\n… 11\nmore")
	})
}
