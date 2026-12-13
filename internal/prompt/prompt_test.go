package prompt

import (
	"context"
	"os"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/pterm/pterm/internal/input"
	"github.com/pterm/pterm/internal/layout"
	"github.com/pterm/pterm/internal/screen"
	"github.com/pterm/pterm/internal/vttest"
)

func TestMain(m *testing.M) {
	os.Exit(vttest.VerifyNoLeaks(m))
}

// escape is the Escape key as a script writes it when more keys follow.
const escape vttest.Keys = "\x1b[27u"

// field is a model of a prompt that collects typed text: enter submits,
// esc cancels, and every other key with text is typed.
type field struct {
	text string

	// drawn, when set, receives the first view.
	drawn chan struct{}
	once  sync.Once
}

func (f *field) Key(k input.Key) Step {
	switch k.Name {
	case "enter":
		return Submit
	case "esc":
		return Cancel
	}

	f.text += k.Text

	return Stay
}

func (f *field) View(screen.Size) screen.Content {
	if f.drawn != nil {
		f.once.Do(func() { close(f.drawn) })
	}

	return screen.Content{Mark: "? ", Text: "Name  " + f.text}
}

// final is the Final of the tests: one line that names the ending, and
// nothing for a closed input.
func final(f *field) func(e Ending) screen.Content {
	return func(e Ending) screen.Content {
		switch e {
		case Answered:
			return screen.Content{Mark: "✓ ", Text: "Name  " + f.text}
		case Canceled:
			return screen.Content{Mark: "▲ ", Text: "Name  canceled"}
		case Interrupted:
			return screen.Content{Mark: "▲ ", Text: "Name  interrupted"}
		case Done:
			return screen.Content{Mark: "▲ ", Text: "Name  done"}
		case TimedOut:
			return screen.Content{Mark: "▲ ", Text: "Name  timed out"}
		}

		return screen.Content{}
	}
}

// config returns the configuration of a prompt on vt.
func config(vt *vttest.Terminal, f *field) Config {
	ruler := layout.Ruler{}

	return Config{
		Writer: screen.NewWriter(vt, screen.Config{
			Live:  true,
			Size:  vt.Size,
			Rows:  ruler.Rows,
			Width: ruler.Width,
		}),
		Terminal: vt,
		Input:    input.NewSource(vt),
		Final:    final(f),
	}
}

func TestRunEndings(t *testing.T) {
	tests := []struct {
		name       string
		keys       []vttest.Keys
		close      bool
		want       Ending
		wantScreen string
	}{
		{"answered", []vttest.Keys{"a", "b", vttest.Enter}, false, Answered, "✓ Name  ab"},
		{"input closed behind the answer", []vttest.Keys{"a", "b", vttest.Enter}, true, Answered, "✓ Name  ab"},
		{"canceled", []vttest.Keys{"a", escape}, false, Canceled, "▲ Name  canceled"},
		{"ctrl+c", []vttest.Keys{"a", vttest.CtrlC}, false, Interrupted, "▲ Name  interrupted"},
		{"input closed", []vttest.Keys{"a"}, true, Closed, ""},
		{"input closed at once", nil, true, Closed, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				vt := vttest.NewTerminal(t, 40, 5)
				f := &field{}

				vt.Queue(tt.keys...)

				if tt.close {
					vt.CloseInput()
				}

				got := Run(context.Background(), config(vt, f), f)
				if got != tt.want {
					t.Errorf("Run after %q = %v; want %v", tt.keys, got, tt.want)
				}

				if got := strings.TrimRight(vt.Screen(), "\n"); got != tt.wantScreen {
					t.Errorf("screen after %q:\n%s\nwant:\n%s", tt.keys, got, tt.wantScreen)
				}

				if cur := vt.Cursor(); !cur.Visible {
					t.Errorf("cursor after %q is hidden", tt.keys)
				}
			})
		})
	}
}

func TestRunDraws(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		vt := vttest.NewTerminal(t, 40, 5)
		f := &field{}

		done := make(chan Ending)

		go func() { done <- Run(context.Background(), config(vt, f), f) }()

		synctest.Wait()

		if got := vt.Screen(); !strings.HasPrefix(got, "? Name") {
			t.Errorf("open prompt:\n%s\nwant ? Name", got)
		}

		vt.Send("h", "i")
		synctest.Sleep(screen.DefaultFrameInterval)

		if got := strings.TrimRight(vt.Screen(), "\n"); got != "? Name  hi" {
			t.Errorf("after typing:\n%s\nwant ? Name  hi", got)
		}

		vt.Send(vttest.Paste("a\rb"))

		if f.text != "hia\rb" {
			t.Errorf("text after a paste = %q; want %q", f.text, "hia\rb")
		}

		vt.Send(vttest.Enter)

		if got := <-done; got != Answered {
			t.Errorf("Run = %v; want %v", got, Answered)
		}

		out := vt.Output()
		on, off := strings.Index(out, pasteOn), strings.LastIndex(out, pasteOff)

		if on < 0 || off < on {
			t.Errorf("bracketed paste on at %d and off at %d; want on, then off", on, off)
		}
	})
}

func TestRunContext(t *testing.T) {
	tests := []struct {
		name       string
		ctx        func() (context.Context, context.CancelFunc)
		want       Ending
		wantScreen string
	}{
		{
			"deadline",
			func() (context.Context, context.CancelFunc) {
				return context.WithTimeout(context.Background(), time.Second)
			},
			TimedOut, "▲ Name  timed out",
		},
		{
			"canceled",
			func() (context.Context, context.CancelFunc) {
				ctx, cancel := context.WithCancel(context.Background())
				time.AfterFunc(time.Second, cancel)

				return ctx, cancel
			},
			Done, "▲ Name  done",
		},
		{
			"done before",
			func() (context.Context, context.CancelFunc) {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()

				return ctx, cancel
			},
			Done, "▲ Name  done",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				vt := vttest.NewTerminal(t, 40, 5)
				f := &field{}

				ctx, cancel := tt.ctx()
				defer cancel()

				if got := Run(ctx, config(vt, f), f); got != tt.want {
					t.Errorf("Run = %v; want %v", got, tt.want)
				}

				if got := strings.TrimRight(vt.Screen(), "\n"); got != tt.wantScreen {
					t.Errorf("screen:\n%s\nwant:\n%s", got, tt.wantScreen)
				}
			})
		})
	}
}

func TestRunResize(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		vt := vttest.NewTerminal(t, 40, 5)
		f := &field{}

		var sizes []screen.Size

		cfg := config(vt, f)
		m := &sized{field: f, sizes: &sizes}

		done := make(chan Ending)

		go func() { done <- Run(context.Background(), cfg, m) }()

		synctest.Wait()
		vt.Resize(20, 5)
		vt.Send("x")
		synctest.Sleep(screen.DefaultFrameInterval)
		vt.Send(vttest.Enter)
		<-done

		if len(sizes) < 2 || sizes[len(sizes)-1].Cols != 20 {
			t.Errorf("view sizes = %v; want the last one 20 columns wide", sizes)
		}
	})
}

// sized is a field that records the sizes its view was given.
type sized struct {
	*field

	sizes *[]screen.Size
}

func (s *sized) View(size screen.Size) screen.Content {
	*s.sizes = append(*s.sizes, size)

	return s.field.View(size)
}

func TestRunInterruptedFromOutside(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		vt := vttest.NewTerminal(t, 40, 5)
		f := &field{}

		r := newRun(config(vt, f), f)
		done := make(chan Ending)

		go func() { done <- r.loop(context.Background()) }()

		synctest.Wait()

		// What the screen calls for SIGINT and SIGTERM.
		r.interrupted()

		if got := <-done; got != Interrupted {
			t.Errorf("Run = %v; want %v", got, Interrupted)
		}

		if got := strings.TrimRight(vt.Screen(), "\n"); got != "▲ Name  interrupted" {
			t.Errorf("screen:\n%s\nwant ▲ Name  interrupted", got)
		}

		// The listener gave the terminal back before the final line.
		out := vt.Output()
		if off, line := strings.LastIndex(out, pasteOff), strings.LastIndex(out, "interrupted"); off < 0 || off > line {
			t.Errorf("bracketed paste off at %d, final line at %d; want paste off first", off, line)
		}
	})
}

func TestRunWithoutTerminal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		vt := vttest.NewTerminal(t, 40, 5)
		f := &field{}

		cfg := config(vt, f)
		cfg.Terminal = nil

		vt.Queue(vttest.Enter)

		if got := Run(context.Background(), cfg, f); got != Answered {
			t.Errorf("Run = %v; want %v", got, Answered)
		}

		if strings.Contains(vt.Output(), pasteOn) {
			t.Errorf("bracketed paste turned on without a terminal")
		}
	})
}

// checked is a field whose enter runs a check that waits until the test
// releases it, as a validator over the network does.
type checked struct {
	*field

	// checking is closed when the check starts, release ends it.
	checking, release chan struct{}

	// panics makes the check panic with its value when it ends.
	panics any
}

func newChecked() *checked {
	return &checked{field: &field{}, checking: make(chan struct{}), release: make(chan struct{})}
}

func (c *checked) Key(k input.Key) Step {
	if k.Name != "enter" {
		return c.field.Key(k)
	}

	close(c.checking)
	<-c.release

	if c.panics != nil {
		panic(c.panics)
	}

	return Submit
}

// signals replaces the way Run passes signals on with one that records
// them, for the rest of the test.
func signals(t *testing.T) *[]os.Signal {
	t.Helper()

	var (
		mu   sync.Mutex
		sent []os.Signal
	)

	old := interrupt
	interrupt = func(sig os.Signal) {
		mu.Lock()
		defer mu.Unlock()

		sent = append(sent, sig)
	}

	t.Cleanup(func() { interrupt = old })

	return &sent
}

func TestRunEndsWhileKeyRuns(t *testing.T) {
	tests := []struct {
		name        string
		end         func(r *run, vt *vttest.Terminal, cancel context.CancelFunc)
		want        Ending
		wantScreen  string
		wantSignals []os.Signal
	}{
		{
			"ctrl+c",
			func(_ *run, vt *vttest.Terminal, _ context.CancelFunc) { vt.Queue(vttest.CtrlC) },
			Interrupted, "▲ Name  interrupted", []os.Signal{os.Interrupt},
		},
		{
			"context",
			func(_ *run, _ *vttest.Terminal, cancel context.CancelFunc) { cancel() },
			Done, "▲ Name  done", nil,
		},
		{
			"SIGHUP",
			func(r *run, _ *vttest.Terminal, _ context.CancelFunc) { r.hungUp() },
			Interrupted, "▲ Name  interrupted", []os.Signal{syscall.SIGHUP},
		},
		{
			// The interrupt path of the screen must not wait for the check
			// either: it runs the callback and returns before the check.
			"SIGINT from outside",
			func(r *run, _ *vttest.Terminal, _ context.CancelFunc) { r.interrupted() },
			Interrupted, "▲ Name  interrupted", nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				sent := signals(t)

				vt := vttest.NewTerminal(t, 40, 5)
				m := newChecked()

				cfg := config(vt, m.field)
				cfg.Reraise = true

				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()

				r := newRun(cfg, m)
				done := make(chan Ending, 1)

				go func() { done <- r.loop(ctx) }()

				vt.Send("a", vttest.Enter)
				<-m.checking

				tt.end(r, vt, cancel)
				synctest.Wait()

				select {
				case got := <-done:
					if got != tt.want {
						t.Errorf("Run = %v; want %v", got, tt.want)
					}

				default:
					t.Fatalf("Run still waits for the check")
				}

				if got := strings.TrimRight(vt.Screen(), "\n"); got != tt.wantScreen {
					t.Errorf("screen:\n%s\nwant %s", got, tt.wantScreen)
				}

				if !slicesEqual(*sent, tt.wantSignals) {
					t.Errorf("signals passed on = %v; want %v", *sent, tt.wantSignals)
				}

				close(m.release)
				synctest.Wait()
			})
		})
	}
}

// script is a terminal whose keys go in order, as the keys of a test do.
type script struct{ *vttest.Terminal }

func (script) InOrder() bool { return true }

func TestRunCtrlCInOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sent := signals(t)

		vt := vttest.NewTerminal(t, 40, 5)
		m := newChecked()

		cfg := config(vt, m.field)
		cfg.Input = input.NewSource(script{vt})
		cfg.Reraise = true

		done := make(chan Ending, 1)

		go func() { done <- Run(context.Background(), cfg, m) }()

		vt.Send("a", vttest.Enter)
		<-m.checking

		// Ctrl+C after Enter belongs to the next prompt, however long the
		// check of Enter takes.
		vt.Queue(vttest.CtrlC)
		synctest.Wait()

		select {
		case got := <-done:
			t.Fatalf("Run = %v before the check returned; want it to wait", got)
		default:
		}

		close(m.release)

		if got := <-done; got != Answered {
			t.Fatalf("first Run = %v; want %v", got, Answered)
		}

		next := &field{}
		cfg.Final = final(next)

		if got := Run(context.Background(), cfg, next); got != Interrupted {
			t.Errorf("second Run = %v; want %v", got, Interrupted)
		}

		if !slicesEqual(*sent, []os.Signal{os.Interrupt}) {
			t.Errorf("signals passed on = %v; want [interrupt]", *sent)
		}
	})
}

// slicesEqual reports whether two lists of signals are the same.
func slicesEqual(a, b []os.Signal) bool {
	return slices.Equal(a, b)
}

func TestRunDrawsWhileKeyRuns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		vt := vttest.NewTerminal(t, 40, 5)
		m := newChecked()

		done := make(chan Ending, 1)

		go func() { done <- Run(context.Background(), config(vt, m.field), m) }()

		vt.Send("a", vttest.Enter)
		<-m.checking

		// A new size runs the view again, which must not wait for the
		// check: the frame shows what the prompt showed last.
		vt.Resize(30, 5)
		synctest.Sleep(screen.DefaultFrameInterval)

		if got := strings.TrimRight(vt.Screen(), "\n"); got != "? Name  a" {
			t.Errorf("screen while the check runs:\n%s\nwant ? Name  a", got)
		}

		close(m.release)

		if got := <-done; got != Answered {
			t.Errorf("Run = %v; want %v", got, Answered)
		}
	})
}

func TestRunGivesBackUnusedKeys(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		vt := vttest.NewTerminal(t, 40, 5)
		m := newChecked()
		cfg := config(vt, m.field)

		done := make(chan Ending, 1)

		go func() { done <- Run(context.Background(), cfg, m) }()

		vt.Send("a", vttest.Enter)
		<-m.checking

		// Typed while the check runs, for the next prompt.
		vt.Send("x", "y")
		close(m.release)

		if got := <-done; got != Answered {
			t.Fatalf("first Run = %v; want %v", got, Answered)
		}

		next := &field{}
		cfg.Final = final(next)

		vt.Queue(vttest.Enter)

		if got := Run(context.Background(), cfg, next); got != Answered || next.text != "xy" {
			t.Errorf("second Run = %v with text %q; want %v with xy", got, next.text, Answered)
		}
	})
}

func TestRunTakesTurns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		vt := vttest.NewTerminal(t, 40, 5)
		first := &field{}
		cfg := config(vt, first)

		done := make(chan Ending, 1)

		go func() { done <- Run(context.Background(), cfg, first) }()

		synctest.Wait()

		second := &secondField{field: &field{}}
		secondCfg := cfg
		secondCfg.Final = final(second.field)

		secondDone := make(chan Ending, 1)

		go func() { done2 := Run(context.Background(), secondCfg, second); secondDone <- done2 }()

		synctest.Wait()

		if got := strings.TrimRight(vt.Screen(), "\n"); got != "? Name" {
			t.Errorf("screen with a prompt waiting for its turn:\n%s\nwant only the first prompt", got)
		}

		vt.Send("a", vttest.Enter)

		if got := <-done; got != Answered {
			t.Errorf("first Run = %v; want %v", got, Answered)
		}

		if got := strings.TrimRight(vt.Screen(), "\n"); got != "✓ Name  a\n? Second" {
			t.Errorf("screen after the first answer:\n%s\nwant the second prompt under it", got)
		}

		vt.Send("b", vttest.Enter)

		if got := <-secondDone; got != Answered || second.text != "b" {
			t.Errorf("second Run = %v with %q; want %v with b", got, second.text, Answered)
		}
	})
}

// secondField is a field that asks a second question.
type secondField struct {
	*field
}

func (s *secondField) View(screen.Size) screen.Content {
	return screen.Content{Mark: "? ", Text: "Second" + s.text}
}

func TestRunWaitingForTurnEndsWithContext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		vt := vttest.NewTerminal(t, 40, 5)
		first := &field{}
		cfg := config(vt, first)

		done := make(chan Ending, 1)

		go func() { done <- Run(context.Background(), cfg, first) }()

		synctest.Wait()

		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()

		second := &field{}
		secondCfg := cfg
		secondCfg.Final = final(second)

		if got := Run(ctx, secondCfg, second); got != TimedOut {
			t.Errorf("waiting Run = %v; want %v", got, TimedOut)
		}

		vt.Send(vttest.Enter)
		<-done

		if got := strings.TrimRight(vt.Screen(), "\n"); got != "▲ Name  timed out\n✓ Name" {
			t.Errorf("screen:\n%s\nwant the line of the waiting prompt, then the first one", got)
		}
	})
}

func TestRunInterruptWaitsForTheFinalLine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		vt := vttest.NewTerminal(t, 40, 5)
		f := &field{}

		// The final line of the answer waits until the test releases it,
		// so the loop is the one that writes it.
		writing, release := make(chan struct{}), make(chan struct{})

		cfg := config(vt, f)
		cfg.Final = func(e Ending) screen.Content {
			if e == Answered {
				close(writing)
				<-release
			}

			return final(f)(e)
		}

		r := newRun(cfg, f)
		done := make(chan Ending, 1)

		go func() { done <- r.loop(context.Background()) }()

		vt.Send("a", vttest.Enter)
		<-writing

		returned := make(chan struct{})

		go func() {
			// What the screen calls for SIGINT and SIGTERM, which must not
			// return before the final line is out: the screen restores the
			// terminal next and would leave the open prompt.
			r.interrupted()
			close(returned)
		}()

		synctest.Wait()

		select {
		case <-returned:
			t.Fatalf("interrupted returned before the final line was written")
		default:
		}

		close(release)
		<-returned

		if got := strings.TrimRight(vt.Screen(), "\n"); got != "✓ Name  a" {
			t.Errorf("screen when interrupted returned:\n%s\nwant ✓ Name  a", got)
		}

		if got := <-done; got != Answered {
			t.Errorf("Run = %v; want %v", got, Answered)
		}
	})
}

func TestRunPassesSignalsOn(t *testing.T) {
	tests := []struct {
		name    string
		reraise bool
		hangup  bool
		ctrlC   bool
		want    []os.Signal
	}{
		{"SIGHUP after an answer", true, true, false, []os.Signal{syscall.SIGHUP}},
		{"ctrl+c", true, false, true, []os.Signal{os.Interrupt}},
		{"both", true, true, true, []os.Signal{syscall.SIGHUP, os.Interrupt}},
		{"without reraise", false, true, true, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				sent := signals(t)

				r := newRun(Config{Reraise: tt.reraise}, &field{})
				r.stop = func() {}

				// A key decided the ending first.
				r.decide(Answered)

				if tt.hangup {
					r.hungUp()
				}

				r.ctrlC = tt.ctrlC

				r.passOn()

				if r.ending != Answered {
					t.Errorf("ending after the signal = %v; want %v", r.ending, Answered)
				}

				if !slicesEqual(*sent, tt.want) {
					t.Errorf("signals passed on = %v; want %v", *sent, tt.want)
				}
			})
		})
	}
}

func TestRunModelPanics(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		vt := vttest.NewTerminal(t, 40, 5)
		m := newChecked()
		m.panics = "boom"
		close(m.release)

		cfg := config(vt, m.field)

		vt.Queue("a", vttest.Enter)

		func() {
			defer func() {
				if p := recover(); p != "boom" {
					t.Errorf("Run panicked with %v; want boom", p)
				}
			}()

			Run(context.Background(), cfg, m)
		}()

		if got := strings.TrimRight(vt.Screen(), "\n"); got != "? Name  a" {
			t.Errorf("screen after the panic:\n%s\nwant the last content", got)
		}

		if cur := vt.Cursor(); !cur.Visible {
			t.Errorf("cursor after the panic is hidden")
		}

		out := vt.Output()
		if on, off := strings.Index(out, pasteOn), strings.LastIndex(out, pasteOff); off < on {
			t.Errorf("bracketed paste still on after the panic")
		}

		// The next prompt gets the turn and its keys.
		next := &field{}
		cfg.Final = final(next)

		vt.Queue("b", vttest.Enter)

		if got := Run(context.Background(), cfg, next); got != Answered || next.text != "b" {
			t.Errorf("Run after the panic = %v with %q; want %v with b", got, next.text, Answered)
		}
	})
}

func TestRunWaitsForTheScreenToPassTheSignalOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRun(Config{Reraise: true}, &field{})

		handled := make(chan struct{})
		r.outside, r.handled = true, handled

		returned := make(chan struct{})

		go func() {
			r.passOn()
			close(returned)
		}()

		synctest.Wait()

		select {
		case <-returned:
			t.Fatal("Run returned before the screen passed SIGINT or SIGTERM on")
		default:
		}

		close(handled)
		<-returned
	})
}
