//go:build windows

package term

import (
	"os"

	"golang.org/x/sys/windows"
)

// setEcho turns the echo of the console behind f on or off and reports
// whether it changed anything.
func setEcho(f *os.File, on bool) (changed bool) {
	withFD(f, func(fd uintptr) {
		h := windows.Handle(fd)

		var mode uint32
		if windows.GetConsoleMode(h, &mode) != nil || (mode&windows.ENABLE_ECHO_INPUT != 0) == on {
			return
		}

		if on {
			// The console only echoes in line mode and refuses the echo
			// flag without it. A reader that switched line mode off since
			// reads keys, which it does not want echoed either.
			if mode&windows.ENABLE_LINE_INPUT == 0 {
				return
			}

			mode |= windows.ENABLE_ECHO_INPUT
		} else {
			mode &^= windows.ENABLE_ECHO_INPUT
		}

		changed = windows.SetConsoleMode(h, mode) == nil
	})

	return changed
}
