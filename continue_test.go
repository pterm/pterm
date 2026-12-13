package pterm

import (
	"errors"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/pterm/pterm/internal/vttest"
)

func TestContinueEndings(t *testing.T) {
	tests := []struct {
		name       string
		pause      Continue
		keys       []vttest.Keys
		wantErr    error
		wantScreen string
	}{
		{"enter", NewContinue(), []vttest.Keys{vttest.Enter}, nil, ""},
		{"other keys wait", NewContinue(), []vttest.Keys{"x", vttest.Space, vttest.Enter}, nil, ""},
		{"esc", NewContinue(), []vttest.Keys{escKey}, ErrCanceled, "▲ Press enter to continue  canceled"},
		{"ctrl+c", NewContinue(), []vttest.Keys{vttest.CtrlC}, ErrInterrupted, "▲ Press enter to continue  canceled"},
		{"input closed", NewContinue(), []vttest.Keys{"x"}, ErrInputClosed, ""},
		{"any key", NewContinue().WithAnyKey(true), []vttest.Keys{"x"}, nil, ""},
		{"any key takes an arrow", NewContinue().WithAnyKey(true), []vttest.Keys{vttest.Down}, nil, ""},
		{"any key still cancels", NewContinue().WithAnyKey(true), []vttest.Keys{escKey}, ErrCanceled, "▲ Press any key to continue  canceled"},
		{"own text", NewContinue().WithText("Insert the second disk"), []vttest.Keys{escKey}, ErrCanceled, "▲ Insert the second disk  canceled"},
		{"own key map", NewContinue().WithKeyMap(NewKeyMap().WithBinding(ActionSubmit, "space")), []vttest.Keys{vttest.Enter, vttest.Space}, nil, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				got := scripted(t, tt.keys, func(out *Output) {
					if err := tt.pause.WithOutput(out).Show(); !errors.Is(err, tt.wantErr) {
						t.Errorf("Show after %q = %v; want %v", tt.keys, err, tt.wantErr)
					}
				})

				if got != tt.wantScreen {
					t.Errorf("screen after %q:\n%s\nwant:\n%s", tt.keys, got, tt.wantScreen)
				}
			})
		})
	}
}

func TestContinueOpen(t *testing.T) {
	tests := []struct {
		name  string
		pause Continue
		cols  int
		want  string
	}{
		{"default", NewContinue(), 40, "❯ Press enter to continue"},
		{"any key", NewContinue().WithAnyKey(true), 40, "❯ Press any key to continue"},
		{"own text", NewContinue().WithText("Insert the second disk\x1b[2J"), 40, "❯ Insert the second disk"},
		{"narrow", NewContinue(), 12, "❯ Press ent…"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := promptOutput(t, tt.cols, 5)

				go func() {
					_ = tt.pause.WithOutput(out).Show() // ends with the input
				}()

				if got := frame(vt); got != tt.want {
					t.Errorf("open pause:\n%s\nwant:\n%s", got, tt.want)
				}

				if vt.Cursor().Visible {
					t.Errorf("cursor of an open pause is visible")
				}

				vt.CloseInput()
				synctest.Wait()
			})
		})
	}
}

func TestContinueIgnoresPaste(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := promptOutput(t, 40, 5)

		done := make(chan error)

		go func() { done <- NewContinue().WithAnyKey(true).WithOutput(out).Show() }()

		synctest.Wait()
		vt.Send(vttest.Paste("x\r"))

		if got := frame(vt); got != "❯ Press any key to continue" {
			t.Errorf("after a paste:\n%s\nwant the open pause", got)
		}

		vt.Send("x")

		if err := <-done; err != nil {
			t.Errorf("Show = %v; want nil", err)
		}
	})
}

func TestContinueStatic(t *testing.T) {
	var buf strings.Builder

	if err := NewContinue().WithOutput(pinned(&buf)).Show(); err != nil || buf.Len() != 0 {
		t.Errorf("Show on a static output = %v, printed %q; want nil and nothing", err, buf.String())
	}
}

func TestContinueCleansCallerText(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := promptOutput(t, 80, 5)

		done := make(chan struct{})

		go func() {
			defer close(done)

			_ = NewContinue().WithText("Go on" + promptHostile).WithOutput(out).Show() // Esc cancels, which is fine here
		}()

		synctest.Wait()
		frame(vt)
		vt.Send(escKey)
		<-done

		checkClean(t, "Continue", vt.Output())
	})
}

func TestPromptCountsAsLive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := promptOutput(t, 40, 5)

		go func() {
			_ = NewContinue().WithOutput(out).Show() // ends with the input
		}()

		synctest.Wait()

		// The terminal is asked for nothing while a prompt owns the cursor.
		if got := out.target(streamOut).shared.live.Load(); got != 1 {
			t.Errorf("live printers while a prompt is open = %d; want 1", got)
		}

		vt.CloseInput()
		synctest.Wait()

		if got := out.target(streamOut).shared.live.Load(); got != 0 {
			t.Errorf("live printers after the prompt = %d; want 0", got)
		}
	})
}
