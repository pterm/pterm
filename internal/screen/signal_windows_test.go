package screen

import (
	"os"
	"syscall"
	"testing"
)

// Passing an interrupt on means ending the own process, and nothing else on
// the console hears of it.
func TestRaiseEndsProcess(t *testing.T) {
	var codes []int

	old := exit
	exit = func(code int) { codes = append(codes, code) }

	t.Cleanup(func() { exit = old })

	raiseSignal(syscall.SIGTERM)

	if len(codes) != 0 {
		t.Errorf("exits after raiseSignal(SIGTERM) = %v; want none", codes)
	}

	raiseSignal(os.Interrupt)

	// ExitProcess takes the status as 32 bits without a sign.
	want := int64(0xC000013A) - 1<<32

	if len(codes) != 1 || int64(codes[0]) != want {
		t.Errorf("exits after raiseSignal(os.Interrupt) = %v; want [%d]", codes, want)
	}
}
