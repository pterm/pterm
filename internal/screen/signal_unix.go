//go:build unix

package screen

import (
	"os"
	"syscall"
)

// raiseSignal sends sig to the own process.
func raiseSignal(sig os.Signal) {
	s, ok := sig.(syscall.Signal)
	if !ok {
		return
	}

	// Kill of the own process with a valid signal cannot fail.
	_ = syscall.Kill(syscall.Getpid(), s)
}
