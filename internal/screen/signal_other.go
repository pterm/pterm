//go:build !unix && !windows

package screen

import "os"

// The platform has no job control that stops and continues a process.
var suspendSignals, resumeSignals []os.Signal

func stopProcess() {}

// raiseSignal does nothing: the platform cannot signal the own process.
func raiseSignal(os.Signal) {}
