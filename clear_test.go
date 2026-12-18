package pterm

import (
	"bytes"
	"testing"
	"testing/synctest"
)

func TestClear(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 40, 6)

		out.Println(NewSection("Before"))
		out.Println("a line")
		out.Clear()

		screenIs(t, vt, "after Clear", "")

		if got := vt.Cursor(); got.X != 0 || got.Y != 0 {
			t.Errorf("cursor after Clear = %v; want 0,0", got)
		}

		// The top of the screen is the start of the output: the section
		// gets no blank line in front of it.
		out.Println(NewSection("After"))
		screenIs(t, vt, "after Clear and a section", "After")
	})
}

func TestClearWithSpinner(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 40, 6)

		out.Println("a line")
		out.Println("another line")

		s := NewSpinner("Brewing").WithOutput(out).Start()

		synctest.Wait()

		out.Clear()
		screenIs(t, vt, "after Clear with a spinner", "⠋ Brewing")

		s.Success("Brewed")
		screenIs(t, vt, "after the spinner ended", "✓ Brewed")
	})
}

func TestClearInFlow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := liveOutput(t, 40, 8)

		err := NewFlow("Brew").WithOutput(out).Run(func() error {
			Success.WithOutput(out).Println("Ground")
			out.Println(NewKeyValue([]Pair{{Key: "Cups", Value: 2}}))
			out.Clear()

			// The rail goes on at the top, with no bare piece of rail in
			// front of the next block.
			out.Println(NewKeyValue([]Pair{{Key: "Roast", Value: "Kenya AA"}}))

			return nil
		})
		if err != nil {
			t.Fatalf("Run = %v; want nil", err)
		}

		screenIs(t, vt, "after a flow with a clear", "│ Roast   Kenya AA\n│\n└ Brew done")
	})
}

func TestClearStatic(t *testing.T) {
	tests := []struct {
		name string
		out  func(buf *bytes.Buffer) *Output
	}{
		{name: "static", out: func(buf *bytes.Buffer) *Output { return pinned(buf) }},
		{name: "quiet", out: func(buf *bytes.Buffer) *Output { return pinned(buf).WithMode(ModeInteractive).WithQuiet(true) }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer

			out := tt.out(&buf)
			pinned(&buf).Println(NewSection("Before"))
			out.Clear()
			pinned(&buf).Println(NewSection("After"))

			// Nothing is erased, and the blank lines go on as before.
			if got, want := buf.String(), "Before\n\nAfter\n"; got != want {
				t.Errorf("output with Clear = %q; want %q", got, want)
			}
		})
	}
}
