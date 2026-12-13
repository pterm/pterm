package term

import (
	"os"
	"testing"

	"golang.org/x/sys/windows"
)

func TestDisableEchoOnConsole(t *testing.T) {
	// CONIN$ is the input of the console of the process, whatever its
	// standard input is connected to.
	in, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("the test process has no console: %v", err)
	}

	defer in.Close()

	mode := func() uint32 {
		t.Helper()

		var m uint32
		if err := windows.GetConsoleMode(windows.Handle(in.Fd()), &m); err != nil {
			t.Fatalf("GetConsoleMode = %v; want nil", err)
		}

		return m
	}

	before := mode()
	if before&windows.ENABLE_ECHO_INPUT == 0 || before&windows.ENABLE_LINE_INPUT == 0 {
		t.Skipf("the console is not in line mode with echo: mode %#x", before)
	}

	restore := DisableEcho(in)

	// Nothing but the echo changes: the console still edits lines and
	// still turns Ctrl+C into a signal.
	if got, want := mode(), before&^windows.ENABLE_ECHO_INPUT; got != want {
		t.Errorf("console mode after DisableEcho = %#x; want %#x", got, want)
	}

	restore()
	restore()

	if got := mode(); got != before {
		t.Errorf("console mode after restore = %#x; want %#x", got, before)
	}

	// With line mode off, as a key reader sets it, the echo is off already
	// and stays off.
	raw := before &^ (windows.ENABLE_ECHO_INPUT | windows.ENABLE_LINE_INPUT)
	if err := windows.SetConsoleMode(windows.Handle(in.Fd()), raw); err != nil {
		t.Fatalf("SetConsoleMode = %v; want nil", err)
	}

	defer windows.SetConsoleMode(windows.Handle(in.Fd()), before)

	restore = DisableEcho(in)

	if got := mode(); got != raw {
		t.Errorf("console mode after DisableEcho without line mode = %#x; want %#x", got, raw)
	}

	restore()

	if got := mode(); got != raw {
		t.Errorf("console mode after restore without line mode = %#x; want %#x", got, raw)
	}
}
