package screen

import (
	"bytes"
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

// A frame that fails may have been the one that hides the cursor. The next
// frame hides it again.
func TestFirstFrameFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		dest := &faulty{vt: v}
		w := NewWriter(dest, v.config())

		dest.failWith(errors.New("write failed"))

		r := w.Open(Options{})
		defer r.Erase()

		r.Set(Text("spin"))
		synctest.Sleep(DefaultFrameInterval)

		if !v.cursorHidden() {
			t.Error("cursor is visible above a region whose first frame failed; want hidden")
		}

		if got, want := v.text(), "\nspin"; got != want {
			t.Errorf("text after the first frame failed = %q; want %q", got, want)
		}
	})
}

// A frame that fails may have been the one that shows the cursor in a
// region. The cursor still shows when the region is gone.
func TestCursorFrameFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		dest := &faulty{vt: v}
		w := NewWriter(dest, v.config())

		r := w.Open(Options{})

		synctest.Sleep(DefaultFrameInterval)

		dest.failWith(errors.New("write failed"))
		r.Set(Content{Text: "> name", Cursor: &Cell{Col: 2}})

		if !v.cursorHidden() {
			t.Fatal("cursor is visible although the frame that shows it failed")
		}

		r.Erase()

		if v.cursorHidden() {
			t.Error("cursor is hidden after the region closed; want visible")
		}
	})
}

// A frame that the terminal took a part of may end inside a style or a
// hyperlink. Neither reaches what the next frame draws.
func TestFrameCutInsideStyle(t *testing.T) {
	const link = "\x1b]8;;http://example.com\x1b\\"

	tests := []struct {
		name    string
		content string
	}{
		{name: "style", content: "\x1b[4mspin"},
		{name: "hyperlink", content: link + "spin"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				v := newVT(40, 10)
				dest := &faulty{vt: v}
				w := NewWriter(dest, v.config())

				r := w.Open(Options{})
				defer r.Erase()

				synctest.Sleep(DefaultFrameInterval)

				// The terminal takes the frame up to the text, and not the
				// end of the style behind it.
				dest.fail = func(p []byte) (int, error) {
					n, _ := v.Write(p[:bytes.Index(p, []byte("spin"))+len("spin")])

					return n, io.ErrShortWrite
				}

				r.Set(Text(tt.content))
				synctest.Sleep(DefaultFrameInterval)
				r.Set(Text("plain"))
				synctest.Sleep(DefaultFrameInterval)

				if got := v.styled(t); !strings.HasSuffix(got, "\nplain") {
					t.Errorf("screen after a frame that was cut inside a %s = %q; want it to end with %q", tt.name, got, "\nplain")
				}
			})
		})
	}
}

// Outside of a live phase a write goes straight to the terminal, and what
// the terminal makes of it is what the caller gets.
func TestShortWrite(t *testing.T) {
	v := newVT(40, 10)
	dest := &faulty{vt: v}
	w := NewWriter(dest, v.config())

	dest.fail = func(p []byte) (int, error) { return v.Write(p[:3]) }

	if n, err := fmt.Fprintln(w, "abcdef"); n != 3 || !errors.Is(err, io.ErrShortWrite) {
		t.Errorf("Write to a terminal that takes three bytes = %d, %v; want 3, %v", n, err, io.ErrShortWrite)
	}
}

// Of two failures that no caller has been told about, the next Write
// reports the first, which is the cause. The one after it reports nothing.
func TestFirstErrorIsReported(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		dest := &faulty{vt: v}
		w := NewWriter(dest, v.config())

		first, second := errors.New("first failure"), errors.New("second failure")

		r := w.Open(Options{})
		defer r.Erase()

		synctest.Sleep(DefaultFrameInterval)

		dest.failWith(first)
		r.Set(Text("one"))
		synctest.Sleep(DefaultFrameInterval)

		dest.failWith(second)
		r.Set(Text("two"))
		synctest.Sleep(DefaultFrameInterval)

		if _, err := fmt.Fprintln(w, "log"); !errors.Is(err, first) {
			t.Errorf("Write after two failed frames: error = %v; want %v", err, first)
		}

		if _, err := fmt.Fprintln(w, "log"); err != nil {
			t.Errorf("Write after that: error = %v; want <nil>", err)
		}
	})
}

// The write that repairs the terminal after a failed frame does so once.
func TestRepairHappensOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVT(40, 10)
		dest := &faulty{vt: v}
		w := NewWriter(dest, v.config())

		r := w.Open(Options{})
		r.Set(Text("spin"))

		dest.failWith(errors.New("write failed"))
		r.Erase()

		fmt.Fprintln(w, "repaired")

		before := v.writeCount()

		fmt.Fprintln(w, "as it is")

		if got, want := string(bytes.Join(v.writes[before:], nil)), "as it is\n"; got != want {
			t.Errorf("bytes of the second write after a failed frame = %q; want %q", got, want)
		}
	})
}

// A static region that cannot print its final content has no caller to tell.
// The next Write reports the failure.
func TestStaticFinishFails(t *testing.T) {
	v := newVT(40, 10)
	dest := &faulty{vt: v}
	w := NewWriter(dest, Config{})

	wantErr := errors.New("write failed")

	r := w.Open(Options{})

	dest.failWith(wantErr)
	r.Finish(Text("final"))

	if _, err := fmt.Fprintln(w, "log"); !errors.Is(err, wantErr) {
		t.Errorf("Write after a static region failed to print: error = %v; want %v", err, wantErr)
	}
}
