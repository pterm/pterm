package term

import (
	"bytes"
	"os"
	"testing"
)

// Input that is no terminal has no echo to turn off.
func TestDisableEchoWithoutTerminal(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	defer r.Close()
	defer w.Close()

	var closed *os.File

	// A pipe, a reader that is no file, a nil file, standard input, which a
	// test run does not connect to a terminal, and the null device.
	restores := []func(){
		DisableEcho(r),
		DisableEcho(&bytes.Buffer{}),
		DisableEcho(closed),
		DisableEcho(nil),
		DisableEcho(devNull(t)),
	}

	// Calling them is all there is to check: nothing must fail.
	for _, restore := range restores {
		restore()
		restore()
	}

	echoOff.Lock()
	defer echoOff.Unlock()

	if got := len(echoOff.holders); got != 0 {
		t.Errorf("files with the echo off after all restores = %d; want 0", got)
	}
}

// devNull opens the null device, which is a file and no terminal.
func devNull(t *testing.T) *os.File {
	t.Helper()

	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := f.Close(); err != nil {
			t.Errorf("closing %s: %v", os.DevNull, err)
		}
	})

	return f
}
