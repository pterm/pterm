//go:build !unix && !windows

package screen

import (
	"os"
	"syscall"
)

// endSignals are the signals that end a program.
var endSignals = []os.Signal{os.Interrupt, syscall.SIGTERM}

// The platform has no job control that stops and continues a process.
var suspendSignals, resumeSignals []os.Signal

func stopProcess() {}

// raiseSignal does nothing: the platform cannot signal the own process.
func raiseSignal(os.Signal) {}
