package screen

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/synctest"
)

// A write to the terminal that fails must not leave the cursor hidden once
// writes get through again.
func TestWriteFailure(t *testing.T) {
	errWrite := errors.New("write failed")

	tests := []struct {
		name string

		// fail is what the failing write does with the frame p on the
		// terminal v.
		fail    func(v *vt, p []byte) (int, error)
		wantErr error
	}{
		{
			name:    "error",
			fail:    func(*vt, []byte) (int, error) { return 0, errWrite },
			wantErr: errWrite,
		},
		{
			name: "half a frame and an error",
			fail: func(v *vt, p []byte) (int, error) {
				n, _ := v.Write(p[:len(p)/2])

				return n, errWrite
			},
			wantErr: errWrite,
		},
		{
			name:    "half a frame and no error",
			fail:    func(v *vt, p []byte) (int, error) { return v.Write(p[:len(p)/2]) },
			wantErr: io.ErrShortWrite,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name+"/during the live phase", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				v := newVT(40, 10)
				dest := &faulty{vt: v}
				w := NewWriter(dest, v.config())

				fmt.Fprintln(w, "head")

				r := w.Open(Options{})
				r.Set(Text("\x1b[1mspin"))
				synctest.Sleep(DefaultFrameInterval)

				dest.fail = func(p []byte) (int, error) { return tt.fail(v, p) }

				if _, err := fmt.Fprintln(w, "lost"); !errors.Is(err, tt.wantErr) {
					t.Errorf("Write whose frame failed: error = %v; want %v", err, tt.wantErr)
				}

				r.Set(Text("spin again"))
				synctest.Sleep(DefaultFrameInterval)
				r.Finish(Text("final"))

				if _, err := fmt.Fprintln(w, "after"); err != nil {
					t.Errorf("Write after the terminal recovered: error = %v; want <nil>", err)
				}

				if v.cursorHidden() {
					t.Error("cursor is hidden after the region closed; want visible")
				}

				if got := v.text(); !strings.HasPrefix(got, "head\n") || !strings.HasSuffix(got, "\nfinal\nafter") {
					t.Errorf("text after a failed frame = %q; want it to start with %q and end with %q", got, "head\n", "\nfinal\nafter")
				}

				if got := v.styled(t); strings.Contains(got, "‹bold›final") || strings.Contains(got, "‹bold›after") {
					t.Errorf("screen after a failed frame = %q; want no style on what followed it", got)
				}
			})
		})

		t.Run(tt.name+"/in the last frame", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				v := newVT(40, 10)
				dest := &faulty{vt: v}
				w := NewWriter(dest, v.config())

				fmt.Fprintln(w, "head")

				r := w.Open(Options{})
				r.Set(Text("spin"))
				synctest.Sleep(DefaultFrameInterval)

				dest.fail = func(p []byte) (int, error) { return tt.fail(v, p) }

				r.Finish(Text("final"))

				// The next write has the error of the frame to report, and
				// takes the repair with it.
				if _, err := fmt.Fprintln(w, "after"); !errors.Is(err, tt.wantErr) {
					t.Errorf("Write after the last frame failed: error = %v; want %v", err, tt.wantErr)
				}

				if v.cursorHidden() {
					t.Error("cursor is hidden after a write behind the failed frame; want visible")
				}

				if got := v.text(); !strings.HasPrefix(got, "head\n") || !strings.HasSuffix(got, "after") {
					t.Errorf("text after the last frame failed = %q; want it to start with %q and end with %q", got, "head\n", "after")
				}
			})
		})
	}
}

// Restore repairs the terminal too, also when it has nothing else to write.
func TestRestoreAfterWriteFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		dest := &faulty{vt: v}
		w := NewWriter(dest, v.config())

		r := w.Open(Options{})
		r.Set(Text("spin"))

		dest.failWith(errors.New("write failed"))
		r.Erase()

		if !v.cursorHidden() {
			t.Fatal("cursor is visible although the frame that shows it failed")
		}

		// Nothing is open any more, but a decorator keeps the screen known.
		pop := w.Push(Decorator{Prefix: "| "})
		defer pop()

		Restore()

		if v.cursorHidden() {
			t.Error("cursor is hidden after Restore; want visible")
		}
	})
}
