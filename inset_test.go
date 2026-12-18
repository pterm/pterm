package pterm

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/pterm/pterm/internal/vttest"
)

func TestInsetFrames(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := promptOutput(t, 50, 14)

		in := NewInset().WithWidth(30).WithOutput(out).Start()

		out.Println(NewSection("Kitchen"))
		Info.WithOutput(out).Println("A status line that is longer than the column")
		out.Println(NewTable([][]string{{"Roast", "Cups"}, {"Kenya AA", "2"}}).WithHeader(true))
		vt.Frame("static printers")

		s := NewSpinner("Brewing").WithOutput(out).Start()

		synctest.Wait()
		vt.Frame("spinner")
		s.Success("Brewed")

		answer := make(chan bool)

		go func() {
			ok, _ := NewConfirm("Another cup?").WithOutput(out).Show() // the input stays open
			answer <- ok
		}()

		synctest.Wait()
		vt.Frame("prompt")
		vt.Send("y")

		if ok := <-answer; !ok {
			t.Error("Confirm in the inset = false; want true")
		}

		vt.Frame("answered")

		in.Stop()
		out.Println("back at the left edge")
		vt.Frame("stopped")

		vt.CloseInput()

		vttest.Golden(t, "frames", vt.Frames())
	})
}

func TestInsetAlign(t *testing.T) {
	tests := []struct {
		name  string
		inset Inset
		want  string
	}{
		{name: "default", inset: NewInset(), want: pad(10) + "text"},
		{name: "center", inset: NewInset().WithWidth(10).WithAlign(AlignCenter), want: pad(45) + "text"},
		{name: "left", inset: NewInset().WithWidth(10).WithAlign(AlignLeft), want: "text"},
		{name: "right", inset: NewInset().WithWidth(10).WithAlign(AlignRight), want: pad(90) + "text"},
		{name: "invalid align", inset: NewInset().WithWidth(10).WithAlign(Alignment(7)), want: pad(45) + "text"},
		{name: "wider than the terminal", inset: NewInset().WithWidth(500), want: "text"},
		{name: "negative width", inset: NewInset().WithWidth(-4), want: pad(10) + "text"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := liveOutput(t, 100, 4)

				err := tt.inset.WithOutput(out).Run(func() error {
					out.Println("text")

					return nil
				})
				if err != nil {
					t.Errorf("Run = %v; want nil", err)
				}

				screenIs(t, vt, "after Run", tt.want)
			})
		})
	}
}

func TestInsetWidth(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 40, 8)

		in := NewInset().WithWidth(20).WithOutput(out).Start()
		defer in.Stop()

		if got, want := out.Width(), 20; got != want {
			t.Errorf("Width in a column of 20 = %d; want %d", got, want)
		}

		// A paragraph wraps at the column, and a line that is too long
		// wraps at its right edge.
		out.Println(NewParagraph("one two three four five six"))
		out.Println(strings.Repeat("x", 25))

		screenIs(t, vt, "in a column of 20", strings.Join([]string{
			"          one two three four",
			"          five six",
			"          xxxxxxxxxxxxxxxxxxxx",
			"          xxxxx",
		}, "\n"))
	})
}

func TestInsetResize(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 40, 6)

		in := NewInset().WithWidth(20).WithOutput(out).Start()
		defer in.Stop()

		out.Println("printed")

		s := NewSpinner("Brewing").WithOutput(out).Start()

		screenIs(t, vt, "before the resize", "          printed\n          ⠋ Brewing")

		// The spinner moves to the new middle; the printed line stays.
		vt.Resize(60, 6)
		synctest.Sleep(time.Second)

		if got := out.Width(); got != 20 {
			t.Errorf("Width after the resize = %d; want 20", got)
		}

		rows := strings.Split(vt.Screen(), "\n")
		if got := rows[len(rows)-1]; !strings.HasPrefix(got, pad(20)) || strings.HasPrefix(got, pad(21)) {
			t.Errorf("spinner after the resize = %q; want it to start in column 20", got)
		}

		if got, want := rows[0], "          printed"; got != want {
			t.Errorf("printed line after the resize = %q; want %q", got, want)
		}

		s.Stop()
	})
}

func TestInsetWithFlow(t *testing.T) {
	tests := []struct {
		name string
		show func(out *Output)
	}{
		{
			name: "flow in the inset",
			show: func(out *Output) {
				_ = NewInset().WithWidth(24).WithOutput(out).Run(func() error {
					return NewFlow("Brew").WithOutput(out).Run(func() error {
						Success.WithOutput(out).Println("Ground")
						out.Println(NewKeyValue([]Pair{{Key: "Cups", Value: 2}}))

						return nil
					})
				}) // nothing in it fails
			},
		},
		{
			name: "inset in the flow",
			show: func(out *Output) {
				_ = NewFlow("Brew").WithOutput(out).Run(func() error {
					return NewInset().WithWidth(24).WithOutput(out).Run(func() error {
						Success.WithOutput(out).Println("Ground")
						out.Println(NewKeyValue([]Pair{{Key: "Cups", Value: 2}}))

						return nil
					})
				}) // nothing in it fails
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := liveOutput(t, 40, 10)

				tt.show(out)
				synctest.Wait()

				vttest.Golden(t, "screen", vt.Screen())
			})
		})
	}
}

func TestInsetStatic(t *testing.T) {
	var buf bytes.Buffer

	out := pinned(&buf)

	errBrew := errors.New("pterm: no beans")

	err := NewInset().WithWidth(20).WithOutput(out).Run(func() error {
		if got, want := out.Width(), 80; got != want {
			t.Errorf("Width in an inset on a static output = %d; want %d", got, want)
		}

		out.Println("left edge")

		return errBrew
	})
	if !errors.Is(err, errBrew) {
		t.Errorf("Run = %v; want %v", err, errBrew)
	}

	if got, want := buf.String(), "left edge\n"; got != want {
		t.Errorf("static output = %q; want %q", got, want)
	}
}

func TestInsetQuiet(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 40, 4)

		in := NewInset().WithWidth(10).WithOutput(out.WithQuiet(true)).Start()
		out.Println("text")
		in.Stop()

		screenIs(t, vt, "with an inset on a quiet output", "text")
	})
}

func TestInsetStopAndZero(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 40, 4)

		in := NewInset().WithWidth(10).WithOutput(out).Start()
		in.Stop()
		in.Stop()

		var zero RunningInset
		zero.Stop()

		var none *RunningInset
		none.Stop()

		if err := (Inset{}).WithOutput(out).Run(nil); err != nil {
			t.Errorf("Run(nil) = %v; want nil", err)
		}

		out.Println("text")
		screenIs(t, vt, "after Stop", "text")
	})
}

func TestInsetPanic(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 40, 4)

		func() {
			defer func() { _ = recover() }() // the panic of fn below

			_ = NewInset().WithWidth(10).WithOutput(out).Run(func() error {
				panic("spilled")
			})
		}()

		out.Println("text")
		screenIs(t, vt, "after a panic in Run", "text")
	})
}

// pad returns n spaces.
func pad(n int) string {
	return strings.Repeat(" ", n)
}
