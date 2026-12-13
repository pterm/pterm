package screen

import (
	"os"

	"golang.org/x/sys/windows"
)

// raiseSignal passes an interrupt on by sending Ctrl+C to the console
// again. Windows has no way to signal only the own process, so the other
// processes on the console see the key a second time.
//
// SIGTERM stands for a closing console, a logoff or a shutdown. Windows ends
// the process itself after those, so there is nothing to pass on.
func raiseSignal(sig os.Signal) {
	if sig != os.Interrupt {
		return
	}

	// Without a console there is no one to deliver the event to, and no
	// way to report that.
	_ = windows.GenerateConsoleCtrlEvent(windows.CTRL_C_EVENT, 0)
}
