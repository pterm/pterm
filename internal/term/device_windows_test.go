package term

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"testing"

	"golang.org/x/sys/windows"
)

// newPipe creates the server end of a named pipe called name.
func newPipe(t *testing.T, name string) *os.File {
	t.Helper()

	path := `\\.\pipe\` + name

	h, err := windows.CreateNamedPipe(windows.StringToUTF16Ptr(path), windows.PIPE_ACCESS_DUPLEX,
		windows.PIPE_TYPE_BYTE, windows.PIPE_UNLIMITED_INSTANCES, 4096, 4096, 0, nil)
	if err != nil {
		t.Fatalf("CreateNamedPipe(%q) = %v; want nil", path, err)
	}

	f := os.NewFile(uintptr(h), path)

	t.Cleanup(func() {
		if err := f.Close(); err != nil {
			t.Errorf("closing %s: %v", path, err)
		}
	})

	return f
}

// msysPipeName returns a pipe name the way an MSYS2 pty spells it, with a
// random id so parallel runs do not collide.
func msysPipeName(direction string) string {
	return fmt.Sprintf("msys-%s-pty0-%s-master", randomID(), direction)
}

// randomID returns 16 random hex digits, the form of an MSYS2 pty id.
func randomID() string {
	var id [8]byte

	// crypto/rand.Read never returns an error; it ends the program instead.
	_, _ = rand.Read(id[:])

	return hex.EncodeToString(id[:])
}

func TestMSYSPtyIsTerminal(t *testing.T) {
	out := newPipe(t, msysPipeName("to"))
	in := newPipe(t, msysPipeName("from"))

	got := Detect(out, in, mapEnv(map[string]string{"LANG": "en_US.UTF-8"}))
	want := Capabilities{
		Terminal:      true,
		VT:            true,
		InputTerminal: true,
		Mode:          Interactive,
		ModeReason:    "output and input are terminals",
		Glyphs:        Unicode,
		GlyphsReason:  "default",
	}

	if got != want {
		t.Errorf("Detect(msys pty, msys pty, LANG=en_US.UTF-8) = %+v; want %+v", got, want)
	}
}

func TestOtherPipesAreNoTerminal(t *testing.T) {
	named := newPipe(t, "pterm-test-"+randomID())

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	defer r.Close()
	defer w.Close()

	tests := []struct {
		name string
		f    *os.File
	}{
		{"named pipe", named},
		{"anonymous pipe reader", r},
		{"anonymous pipe writer", w},
	}

	for _, tt := range tests {
		if IsTerminal(tt.f) {
			t.Errorf("IsTerminal(%s) = true; want false", tt.name)
		}

		if got := Detect(tt.f, tt.f, mapEnv(nil)); got.Terminal || got.VT || got.Mode != Static {
			t.Errorf("Detect(%s) = %+v; want a static non-terminal", tt.name, got)
		}
	}
}

func TestSameTerminalPty(t *testing.T) {
	name := msysPipeName("to")
	first := newPipe(t, name)
	second := newPipe(t, name)
	other := newPipe(t, msysPipeName("to"))
	plainName := "pterm-test-" + randomID()
	plain := newPipe(t, plainName)
	plainAgain := newPipe(t, plainName)

	tests := []struct {
		name string
		a, b *os.File
		want bool
	}{
		{"pty and itself", first, first, true},
		{"two handles of one pty", first, second, true},
		{"two ptys", first, other, false},
		{"pty and plain pipe", first, plain, false},
		{"two handles of a plain pipe", plain, plainAgain, false},
	}

	for _, tt := range tests {
		if got := SameTerminal(tt.a, tt.b); got != tt.want {
			t.Errorf("SameTerminal(%s) = %v; want %v", tt.name, got, tt.want)
		}
	}
}

// The test process may run without a console, as it does on most CI runners.
func TestConsole(t *testing.T) {
	path := windows.StringToUTF16Ptr("CONOUT$")

	h, err := windows.CreateFile(path, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Skipf("no console: %v", err)
	}

	f := os.NewFile(uintptr(h), "CONOUT$")
	defer f.Close()

	got := Detect(f, f, mapEnv(nil))
	if !got.Terminal {
		t.Errorf("Detect(CONOUT$).Terminal = false; want true")
	}

	if again := Detect(f, f, mapEnv(nil)); again.VT != got.VT {
		t.Errorf("Detect(CONOUT$).VT = %v, then %v; want the same answer", got.VT, again.VT)
	}

	// The console size only changes by hand, so this covers starting and
	// stopping the poll; TestPollSize covers what it reports.
	WatchSize(f, mapEnv(nil)).Stop()

	if !SameTerminal(f, f) {
		t.Errorf("SameTerminal(CONOUT$, CONOUT$) = false; want true")
	}

	if got.Size.Width <= 0 || got.Size.Height <= 0 {
		t.Errorf("Detect(CONOUT$).Size = %+v; want the console window size", got.Size)
	}
}
