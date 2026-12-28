package screen

import (
	"os"
	"syscall"
)

// statusControlCExit is the exit status of a process that Ctrl+C ended,
// STATUS_CONTROL_C_EXIT. Windows writes it as 0xC000013A; this is the same
// 32 bits as a signed number, which fits an int of any size.
const statusControlCExit = -1073741510

// endSignals are the signals that end a program: Ctrl+C and Ctrl+Break,
// which Go reports as an interrupt, and the closing of the console, a
// logoff or a shutdown, which it reports as SIGTERM.
var endSignals = []os.Signal{os.Interrupt, syscall.SIGTERM}

// Windows has no job control that stops and continues a process.
var suspendSignals, resumeSignals []os.Signal

func stopProcess() {}

// raiseSignal passes an interrupt on by ending the process, with the status
// that the default handler of the console uses after Ctrl+C and Ctrl+Break.
// Windows cannot signal a single process: GenerateConsoleCtrlEvent reaches
// every process on the console, the shell and the other commands of a
// pipeline included, so nothing is sent.
//
// SIGTERM stands for a closing console, a logoff or a shutdown. Windows ends
// the process itself after those, so there is nothing to pass on.
func raiseSignal(sig os.Signal) {
	if sig != os.Interrupt {
		return
	}

	Exit(statusControlCExit)
}
