//go:build unix

package screen

import (
	"os"
	"syscall"
)

// The signals of the job control of a shell: Ctrl+Z asks the process to
// stop, and fg or bg tells it that it runs again.
var (
	suspendSignals = []os.Signal{syscall.SIGTSTP}
	resumeSignals  = []os.Signal{syscall.SIGCONT}
)

// stopProcess stops the own process until somebody continues it.
func stopProcess() {
	// Kill of the own process with a valid signal cannot fail.
	_ = syscall.Kill(syscall.Getpid(), syscall.SIGSTOP)
}

// raiseSignal sends sig to the own process.
func raiseSignal(sig os.Signal) {
	s, ok := sig.(syscall.Signal)
	if !ok {
		return
	}

	// Kill of the own process with a valid signal cannot fail.
	_ = syscall.Kill(syscall.Getpid(), s)
}
