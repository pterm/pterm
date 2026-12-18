//go:build unix

package term

import (
	"bytes"
	"errors"
	"io"
	"os"
	"syscall"
	"testing"
	"time"
)

// newPTY returns the slave side of a new pseudo terminal sized width by
// height, and its master side to resize it.
func newPTY(t *testing.T, width, height uint16) (master, slave *os.File) {
	t.Helper()

	master, slave, err := openPTY()
	if err != nil {
		t.Skipf("no pseudo terminal: %v", err)
	}

	t.Cleanup(func() {
		if err := slave.Close(); err != nil {
			t.Errorf("closing the pty slave: %v", err)
		}

		if err := master.Close(); err != nil {
			t.Errorf("closing the pty master: %v", err)
		}
	})

	if err := setPTYSize(master, width, height); err != nil {
		t.Fatalf("setPTYSize(%d, %d) = %v; want nil", width, height, err)
	}

	return master, slave
}

func TestDetectPTY(t *testing.T) {
	_, slave := newPTY(t, 100, 30)

	got := Detect(slave, slave, mapEnv(nil))
	want := Capabilities{
		Terminal:      true,
		VT:            true,
		InputTerminal: true,
		Size:          Size{Width: 100, Height: 30},
		Mode:          Interactive,
		ModeReason:    "output and input are terminals",
		Glyphs:        Unicode,
		GlyphsReason:  "default",
	}

	if got != want {
		t.Errorf("Detect(pty, pty, {}) = %+v; want %+v", got, want)
	}
}

func TestDetectPTYWithPipedInput(t *testing.T) {
	_, slave := newPTY(t, 100, 30)

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	defer r.Close()
	defer w.Close()

	got := Detect(slave, r, mapEnv(nil))
	if !got.Terminal || got.InputTerminal || got.Mode != Static || got.ModeReason != "input is not a terminal" {
		t.Errorf("Detect(pty, pipe, {}) = %+v; want a static terminal with piped input", got)
	}
}

func TestDetectPipe(t *testing.T) {
	_, slave := newPTY(t, 100, 30)

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	defer r.Close()
	defer w.Close()

	env := map[string]string{"COLUMNS": "90"}

	got := Detect(w, slave, mapEnv(env))
	want := Capabilities{
		InputTerminal: true,
		Size:          Size{Width: 90},
		Mode:          Static,
		ModeReason:    "output is not a terminal",
		Glyphs:        Unicode,
		GlyphsReason:  "default",
	}

	if got != want {
		t.Errorf("Detect(pipe, pty, %v) = %+v; want %+v", env, got, want)
	}
}

func TestSizeOfPTY(t *testing.T) {
	master, slave := newPTY(t, 100, 30)

	tests := []struct {
		env  map[string]string
		want Size
	}{
		{nil, Size{100, 30}},
		{map[string]string{"PTERM_WIDTH": "50"}, Size{50, 30}},
		{map[string]string{"COLUMNS": "10", "LINES": "5"}, Size{100, 30}},
	}

	for _, tt := range tests {
		if got := SizeOf(slave, mapEnv(tt.env)); got != tt.want {
			t.Errorf("SizeOf(pty, %v) = %+v; want %+v", tt.env, got, tt.want)
		}
	}

	if err := setPTYSize(master, 132, 43); err != nil {
		t.Fatal(err)
	}

	if got, want := SizeOf(slave, mapEnv(nil)), (Size{132, 43}); got != want {
		t.Errorf("SizeOf(pty, {}) after resize = %+v; want %+v", got, want)
	}

	if got, want := SizeOf(&bytes.Buffer{}, mapEnv(nil)), (Size{}); got != want {
		t.Errorf("SizeOf(buffer, {}) = %+v; want %+v", got, want)
	}
}

func TestIsTerminalFiles(t *testing.T) {
	_, slave := newPTY(t, 80, 24)

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	defer r.Close()
	defer w.Close()

	tests := []struct {
		name string
		f    *os.File
		want bool
	}{
		{"pty", slave, true},
		{"pipe reader", r, false},
		{"pipe writer", w, false},
	}

	for _, tt := range tests {
		if got := IsTerminal(tt.f); got != tt.want {
			t.Errorf("IsTerminal(%s) = %v; want %v", tt.name, got, tt.want)
		}
	}
}

// Go keeps files it opens itself, such as a pipe or /dev/tty, in
// non-blocking mode so read deadlines work, and prompts rely on them. Fd would
// switch such a file to blocking mode, and a pending read would then wait past
// its deadline.
func TestDetectKeepsReadDeadlines(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	defer r.Close()
	defer w.Close()

	Detect(w, r, mapEnv(nil))

	// A blocking read ignores the deadline and waits for data, so the write
	// below only ends the read when the deadline did not.
	unblock := time.AfterFunc(10*time.Second, func() {
		// An error means the read already ended, which is all this is for.
		_, _ = w.Write([]byte{0})
	})
	defer unblock.Stop()

	if err := r.SetReadDeadline(time.Now().Add(10 * time.Millisecond)); err != nil {
		t.Fatalf("SetReadDeadline = %v; want nil", err)
	}

	if _, err := r.Read(make([]byte, 1)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("Read after Detect = %v; want %v", err, os.ErrDeadlineExceeded)
	}
}

func TestSameTerminal(t *testing.T) {
	_, slave := newPTY(t, 80, 24)
	_, other := newPTY(t, 80, 24)

	again, err := os.OpenFile(slave.Name(), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}

	defer again.Close()

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	defer r.Close()
	defer w.Close()

	tests := []struct {
		name string
		a, b io.Writer
		want bool
	}{
		{"pty and itself", slave, slave, true},
		{"pty opened twice", slave, again, true},
		{"two ptys", slave, other, false},
		{"pty and pipe", slave, w, false},
		{"pipe and itself", w, w, false},
		{"pty and buffer", slave, &bytes.Buffer{}, false},
		{"nil file and pty", (*os.File)(nil), slave, false},
	}

	for _, tt := range tests {
		if got := SameTerminal(tt.a, tt.b); got != tt.want {
			t.Errorf("SameTerminal(%s) = %v; want %v", tt.name, got, tt.want)
		}

		if got := SameTerminal(tt.b, tt.a); got != tt.want {
			t.Errorf("SameTerminal(%s, swapped) = %v; want %v", tt.name, got, tt.want)
		}
	}
}
