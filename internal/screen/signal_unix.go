//go:build unix

package screen

import (
	"os"
	"syscall"
	"time"
)

// endSignals are the signals whose default action ends a Go program and
// that a handler can catch: Ctrl+C, a request to terminate, the hangup of
// a closed terminal or a supervisor, and Ctrl+\, which ends the program
// with a dump of its goroutines.
var endSignals = []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT}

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

// raiseGrace is how long raiseSignal gives the kernel to deliver the
// signal. Linux delivers a signal that a thread sends its own process to
// that thread before kill returns; other systems may pick another thread.
const raiseGrace = 50 * time.Millisecond

// raiseSignal sends sig to the own process and returns after a grace in
// which the signal ends a process that has no handler for it.
func raiseSignal(sig os.Signal) {
	s, ok := sig.(syscall.Signal)
	if !ok {
		return
	}

	// Kill of the own process with a valid signal cannot fail.
	_ = syscall.Kill(syscall.Getpid(), s)

	time.Sleep(raiseGrace)
}
