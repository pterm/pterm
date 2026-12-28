package pterm

import (
	"errors"
	"strings"
	"testing"
	"testing/synctest"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/vttest"
)

func TestConfirmEndings(t *testing.T) {
	tests := []struct {
		name       string
		confirm    Confirm
		keys       []vttest.Keys
		want       bool
		wantErr    error
		wantScreen string
	}{
		{"y", NewConfirm("Deploy?"), []vttest.Keys{"y"}, true, nil, "✓ Deploy?  yes"},
		{"n", NewConfirm("Deploy?"), []vttest.Keys{"n"}, false, nil, "✓ Deploy?  no"},
		{"capital Y", NewConfirm("Deploy?"), []vttest.Keys{"Y"}, true, nil, "✓ Deploy?  yes"},
		{"enter takes the default", NewConfirm("Deploy?").WithDefault(true), []vttest.Keys{vttest.Enter}, true, nil, "✓ Deploy?  yes"},
		{"ctrl+d submits too", NewConfirm("Deploy?").WithDefault(false), []vttest.Keys{vttest.CtrlD}, false, nil, "✓ Deploy?  no"},
		{"enter without a default does nothing", NewConfirm("Deploy?"), []vttest.Keys{vttest.Enter, "n"}, false, nil, "✓ Deploy?  no"},
		{"other keys do nothing", NewConfirm("Deploy?"), []vttest.Keys{"x", vttest.Up, " ", "y"}, true, nil, "✓ Deploy?  yes"},
		{"escKey", NewConfirm("Deploy?").WithDefault(true), []vttest.Keys{escKey}, true, ErrCanceled, "▲ Deploy?  canceled"},
		{"ctrl+c", NewConfirm("Deploy?"), []vttest.Keys{vttest.CtrlC}, false, ErrInterrupted, "▲ Deploy?  canceled"},
		{"input closed", NewConfirm("Deploy?"), nil, false, ErrInputClosed, ""},
		{"own answers", NewConfirm("acme.toml exists").WithAnswers("overwrite", "keep"), []vttest.Keys{"k"}, false, nil, "✓ acme.toml exists  keep"},
		{"one own answer", NewConfirm("Q").WithAnswers("", "never"), []vttest.Keys{"y"}, true, nil, "✓ Q  yes"},
		{"enter required", NewConfirm("Drop the table?").WithEnterRequired(true), []vttest.Keys{"y", "n", vttest.Enter}, false, nil, "✓ Drop the table?  no"},
		{"enter required with a default", NewConfirm("Drop?").WithEnterRequired(true).WithDefault(true), []vttest.Keys{vttest.Enter}, true, nil, "✓ Drop?  yes"},
		{"own key map", NewConfirm("Q").WithKeyMap(NewKeyMap().WithBinding(ActionCancel, "q")), []vttest.Keys{escKey, "q"}, false, ErrCanceled, "▲ Q  canceled"},
		{"control characters in the question", NewConfirm("Q\x1b[2J?"), []vttest.Keys{"y"}, true, nil, "✓ Q?  yes"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				got := scripted(t, tt.keys, func(out *Output) {
					ok, err := tt.confirm.WithOutput(out).Show()
					if ok != tt.want || !errors.Is(err, tt.wantErr) {
						t.Errorf("Show after %q = %t, %v; want %t, %v", tt.keys, ok, err, tt.want, tt.wantErr)
					}
				})

				if got != tt.wantScreen {
					t.Errorf("screen after %q:\n%s\nwant:\n%s", tt.keys, got, tt.wantScreen)
				}
			})
		})
	}
}

func TestConfirmOpen(t *testing.T) {
	tests := []struct {
		name    string
		confirm Confirm
		keys    []vttest.Keys
		want    string
		wantCol int
	}{
		{"no default", NewConfirm("Deploy api to production?"), nil, "? Deploy api to production?  y/n", 29},
		{"default no", NewConfirm("Deploy api to production?").WithDefault(false), nil, "? Deploy api to production?  y/N", 29},
		{"default yes", NewConfirm("Deploy?").WithDefault(true), nil, "? Deploy?  Y/n", 11},
		{"own answers", NewConfirm("Q").WithAnswers("overwrite", "keep").WithDefault(false), nil, "? Q  o/K", 5},
		{"selected", NewConfirm("Drop?").WithEnterRequired(true), []vttest.Keys{"y"}, "? Drop?  yes", 12},
		{"long question", NewConfirm(strings.Repeat("long ", 20)), nil, "? long long long long long …  y/n", 30},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := promptOutput(t, 40, 5)

				go func() {
					_, _ = tt.confirm.WithOutput(out).Show() // ends with the input
				}()

				vt.Send(tt.keys...)

				if got := frame(vt); got != tt.want {
					t.Errorf("open prompt:\n%s\nwant:\n%s", got, tt.want)
				}

				if cur := vt.Cursor(); !cur.Visible || cur.X != tt.wantCol || cur.Y != 0 {
					t.Errorf("cursor = %v; want %d,0 visible", cur, tt.wantCol)
				}

				vt.CloseInput()
				synctest.Wait()
			})
		})
	}
}

func TestConfirmStyle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := promptOutput(t, 40, 5)
		out = out.WithColorLevel(color.LevelTrueColor)

		go func() {
			_, _ = NewConfirm("Deploy?").WithDefault(false).WithOutput(out).Show() // ends with the input
		}()

		frame(vt)

		if got, want := strings.Split(vt.StyledScreen(), "\n")[0], "‹fg=#9891f8 bold›?‹› ‹bold›Deploy?‹›  ‹fg=#93959a›y/N‹›"; got != want {
			t.Errorf("open prompt:\n%s\nwant:\n%s", got, want)
		}

		vt.Send("y")

		if got, want := strings.Split(vt.StyledScreen(), "\n")[0], "‹fg=#6edf87 bold›✓‹› Deploy?  ‹fg=#23cec5›yes‹›"; got != want {
			t.Errorf("answered:\n%s\nwant:\n%s", got, want)
		}

		vt.CloseInput()
	})
}

func TestConfirmIgnoresPaste(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := promptOutput(t, 40, 5)

		answer := make(chan bool)

		go func() {
			ok, _ := NewConfirm("Deploy?").WithOutput(out).Show()
			answer <- ok
		}()

		// Sent once the prompt is open, the paste keeps its markers.
		synctest.Wait()
		vt.Send(vttest.Paste("y"), vttest.Paste("yes\r"))

		if got := frame(vt); got != "? Deploy?  y/n" {
			t.Errorf("after pastes:\n%s\nwant the open prompt", got)
		}

		vt.Send("n")

		if ok := <-answer; ok {
			t.Errorf("answer after a pasted y and the key n = true; want false")
		}
	})
}

func TestConfirmStatic(t *testing.T) {
	var buf strings.Builder

	ok, err := NewConfirm("Deploy?").WithDefault(false).WithOutput(pinned(&buf)).Show()
	if ok || err != nil {
		t.Errorf("Show on a static output = %t, %v; want false, nil", ok, err)
	}

	if got, want := buf.String(), "✓ Deploy?  no  default\n"; got != want {
		t.Errorf("static output printed %q; want %q", got, want)
	}

	snapshot(t, "TestConfirmStatic", func(out *Output) {
		_, _ = NewConfirm("Deploy api to production?").WithDefault(true).WithOutput(out).Show() // the default is the answer
	})
}

func TestConfirmCleansCallerText(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := promptOutput(t, 80, 5)

		answered := make(chan struct{})

		go func() {
			defer close(answered)

			_, _ = NewConfirm("Q"+promptHostile).WithAnswers("y"+promptHostile, "n"+promptHostile).WithEnterRequired(true).WithOutput(out).Show() // the answer does not matter
		}()

		synctest.Wait()
		vt.Send("y")
		frame(vt)
		vt.Send(vttest.Enter)
		<-answered

		checkClean(t, "Confirm", vt.Output())

		var buf strings.Builder

		_, _ = NewConfirm("Q"+promptHostile).WithAnswers("y"+promptHostile, "n"+promptHostile).WithDefault(true).WithOutput(pinned(&buf)).Show() // the default answers
		checkClean(t, "static Confirm", buf.String())
	})
}
